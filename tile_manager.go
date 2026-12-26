package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
)

const (
	maxMemTiles = 420
	tileWorkers = 6
)

type TileManager struct {
	mu       sync.Mutex
	cond     *sync.Cond
	cache    map[tileKey]*ui.Bitmap
	order    []tileKey
	inflight map[tileKey]context.CancelFunc // nil while queued
	queue    []tileKey
	failed   map[tileKey]time.Time
	blocked  map[MapLayer]time.Time
	layer    MapLayer
	diskRoot string
	onReady  func()
	closed   bool
}

func NewTileManager(n *mapNetwork, onReady func()) *TileManager {
	root := ""
	if dir, err := os.UserCacheDir(); err == nil {
		root = filepath.Join(dir, "iOS Location", "tiles")
	}
	return newTileManager(n, root, onReady)
}

func newTileManager(n *mapNetwork, root string, onReady func()) *TileManager {
	tm := &TileManager{
		cache:    make(map[tileKey]*ui.Bitmap, maxMemTiles),
		inflight: make(map[tileKey]context.CancelFunc),
		failed:   make(map[tileKey]time.Time),
		blocked:  make(map[MapLayer]time.Time),
		diskRoot: root, onReady: onReady,
	}
	tm.cond = sync.NewCond(&tm.mu)
	for range tileWorkers {
		go tm.worker(n)
	}
	return tm
}

func (tm *TileManager) Close() {
	tm.mu.Lock()
	defer tm.mu.Unlock()
	tm.closed = true
	tm.cancelLocked()
	tm.cond.Broadcast()
}

func (tm *TileManager) cancelLocked() {
	for _, cancel := range tm.inflight {
		if cancel != nil {
			cancel()
		}
	}
	clear(tm.inflight)
	tm.queue = tm.queue[:0]
}

// Free the workers immediately when a pan, zoom or language change makes
// their tiles irrelevant. Keep overlapping tiles, including at the dateline.
func (tm *TileManager) focusLocked(v tileViewport) {
	tm.layer = v.center.layer
	for k, cancel := range tm.inflight {
		if !v.contains(k) {
			if cancel != nil {
				cancel()
			}
			delete(tm.inflight, k)
		}
	}
	tm.queue = slices.DeleteFunc(tm.queue, func(k tileKey) bool {
		_, keep := tm.inflight[k]
		return !keep
	})
}

// Drop negative results when the route or credential changes. In-flight
// downloads from the previous configuration cannot fill the new cache.
func (tm *TileManager) reset(keyChanged bool) {
	tm.mu.Lock()
	defer tm.mu.Unlock()
	tm.cancelLocked()
	clear(tm.failed)
	clear(tm.blocked)
	if keyChanged {
		kept := tm.order[:0]
		for _, k := range tm.order {
			if k.layer.needsKey() {
				delete(tm.cache, k)
			} else {
				kept = append(kept, k)
			}
		}
		tm.order = kept
	}
}

func (tm *TileManager) worker(n *mapNetwork) {
	for {
		tm.mu.Lock()
		for len(tm.queue) == 0 && !tm.closed {
			tm.cond.Wait()
		}
		if tm.closed {
			tm.mu.Unlock()
			return
		}
		last := len(tm.queue) - 1
		k := tm.queue[last]
		tm.queue = tm.queue[:last]
		if time.Now().Before(tm.blocked[k.layer]) {
			delete(tm.inflight, k)
			tm.mu.Unlock()
			continue
		}
		ctx, cancel := context.WithCancel(context.Background())
		tm.inflight[k] = cancel
		tm.mu.Unlock()
		bm, err := n.loadTile(ctx, tm.diskRoot, k)
		tm.mu.Lock()
		if ctx.Err() != nil {
			cancel()
			tm.mu.Unlock()
			continue
		}
		cancel()
		delete(tm.inflight, k)
		if err != nil {
			tm.failLocked(k, err)
		} else {
			delete(tm.failed, k)
			tm.cache[k] = bm
			tm.order = append(tm.order, k)
			if len(tm.order) > maxMemTiles {
				delete(tm.cache, tm.order[0])
				tm.order = tm.order[1:]
			}
		}
		tm.mu.Unlock()
		// Failed loads must trigger a new layer decision, too.
		if tm.onReady != nil {
			tm.onReady()
		}
	}
}

func (tm *TileManager) failLocked(k tileKey, err error) {
	if len(tm.failed) >= maxMemTiles {
		// Evict the earliest retry, not the whole failure history.
		var oldest tileKey
		for key, until := range tm.failed {
			if oldest.layer == LayerAuto || until.Before(tm.failed[oldest]) {
				oldest = key
			}
		}
		delete(tm.failed, oldest)
	}
	delay := 30 * time.Second
	if errors.Is(err, errNoCoverage) {
		delay = time.Hour
	}
	if !k.overlay {
		var status serviceStatus
		if errors.As(err, &status) && (status == http.StatusUnauthorized || status == http.StatusForbidden || status == http.StatusTooManyRequests || status >= 500) {
			delay = time.Minute
			tm.blocked[k.layer] = time.Now().Add(delay)
		}
	}
	tm.failed[k] = time.Now().Add(delay)
}

func (tm *TileManager) failedLocked(k tileKey, now time.Time) bool {
	return tm.cache[k] == nil && (now.Before(tm.blocked[k.layer]) || now.Before(tm.failed[k]))
}

// Request only visible tiles. A cached bitmap is still drawable while a
// different provider is cooling down, or the current layer is offline.
func (tm *TileManager) tile(k tileKey, request bool) *ui.Bitmap {
	tm.mu.Lock()
	defer tm.mu.Unlock()
	if bm := tm.cache[k]; bm != nil {
		return bm
	}
	_, pending := tm.inflight[k]
	if request && !tm.closed && k.layer == tm.layer && !pending && !tm.failedLocked(k, time.Now()) {
		tm.inflight[k] = nil
		if len(tm.queue) >= 160 {
			delete(tm.inflight, tm.queue[0])
			tm.queue = tm.queue[1:]
		}
		tm.queue = append(tm.queue, k)
		tm.cond.Signal()
	}
	return nil
}
