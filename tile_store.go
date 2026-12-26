package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"image"
	"image/draw"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	_ "golang.org/x/image/webp"
)

var (
	errNoCoverage  = errors.New("no imagery at this location")
	errInvalidTile = errors.New("invalid map image")
)

const maxTileBytes = 2 << 20

// AutoNavi's "no satellite imagery" tile has both a logo and text, even
// though the response is HTTP 200. Match pixels, independent of PNG metadata.
// Don't treat uniform water, snow or a transparent label overlay as an outage.
func decodeTile(k tileKey, data []byte) (*ui.Bitmap, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width != cfg.Height || (cfg.Width != 256 && cfg.Width != 512) {
		return nil, errInvalidTile
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, errInvalidTile
	}
	if !k.overlay {
		rgb := image.NewRGBA(img.Bounds())
		draw.Draw(rgb, rgb.Bounds(), img, image.Point{}, draw.Src)
		p := rgb.Pix
		if (p[3] == 0 || (p[0] == 255 && p[1] == 255 && p[2] == 255) ||
			(k.layer == LayerAutoNavi && p[0] == 252 && p[1] == 249 && p[2] == 242)) &&
			bytes.Equal(p[4:], p[:len(p)-4]) {
			return nil, errNoCoverage
		}
		if k.layer == LayerAutoNaviSat && fmt.Sprintf("%x", sha256.Sum256(p)) == "cea59bd91f749b33e5bf6ef772183d5dd9f31af149bec58477ccb93531597614" {
			return nil, errNoCoverage
		}
		img = rgb
	}
	return ui.NewBitmap(img), nil
}

func readTile(r io.Reader) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, maxTileBytes+1))
	if err != nil {
		return nil, err
	}
	if len(b) == 0 || len(b) > maxTileBytes {
		return nil, errInvalidTile
	}
	return b, nil
}

func readCachedTile(path string, k tileKey) (*ui.Bitmap, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	// A fixed seven-day cache also covers OSM's minimum for clients without
	// an HTTP cache. MapTiler stays in memory only.
	if info, err := f.Stat(); err != nil || time.Since(info.ModTime()) > 7*24*time.Hour {
		return nil, os.ErrNotExist
	}
	data, err := readTile(f)
	if err != nil {
		return nil, err
	}
	return decodeTile(k, data)
}

func writeTile(path string, data []byte) {
	dir := filepath.Dir(path)
	if os.MkdirAll(dir, 0o755) != nil {
		return
	}
	f, err := os.CreateTemp(dir, ".tile-*")
	if err != nil {
		return
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if closeErr := f.Close(); err == nil && closeErr == nil {
		_ = os.Rename(f.Name(), path)
	}
}

func (n *mapNetwork) loadTile(ctx context.Context, root string, k tileKey) (*ui.Bitmap, error) {
	var path string
	if root != "" && !k.layer.needsKey() {
		if k.layer == LayerOSM && n.osmURL != "https://tile.openstreetmap.org" {
			root = filepath.Join(root, fmt.Sprintf("custom-%x", sha256.Sum256([]byte(n.osmURL))))
		}
		path = k.diskPath(root)
		bm, err := readCachedTile(path, k)
		if err == nil {
			return bm, nil
		}
		if errors.Is(err, errNoCoverage) || errors.Is(err, errInvalidTile) {
			_ = os.Remove(path)
			if errors.Is(err, errNoCoverage) {
				return nil, err
			}
		}
	}

	endpoint := n.tileURL(k)
	if endpoint == "" {
		return nil, errInvalidKey
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, errInvalidTile
	}
	req.Header.Set("User-Agent", mapUserAgent)
	resp, err := n.client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		// The request URL can contain a MapTiler key.
		return nil, errors.New("tile connection failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, serviceStatus(resp.StatusCode)
	}
	data, err := readTile(resp.Body)
	if err != nil {
		return nil, err
	}
	bm, err := decodeTile(k, data)
	if err != nil {
		return nil, err
	}
	if path != "" && ctx.Err() == nil && !strings.Contains(strings.ToLower(resp.Header.Get("Cache-Control")), "no-store") {
		writeTile(path, data)
	}
	return bm, nil
}
