package main

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

type mapTransport func(*http.Request) (*http.Response, error)

func (f mapTransport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func mapResponse(code int, body []byte) *http.Response {
	return &http.Response{StatusCode: code, Header: make(http.Header), Body: io.NopCloser(bytes.NewReader(body))}
}

func testTile(t *testing.T, fill color.RGBA, detail bool) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 256, 256))
	draw.Draw(img, img.Bounds(), image.NewUniform(fill), image.Point{}, draw.Src)
	if detail {
		img.SetRGBA(112, 70, color.RGBA{40, 50, 60, 255})
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestRegionSelectionAndFallbackOrder(t *testing.T) {
	for _, tc := range []struct {
		name     string
		lat, lng float64
		choice   MapLayer
		withKey  bool
		want     []MapLayer
	}{
		{"Beijing", 39.91, 116.40, LayerAuto, false, []MapLayer{LayerAutoNavi, LayerGoogleMaps, LayerEsriStreets, LayerOSM}},
		{"Hainan", 20.02, 110.35, LayerAutoSat, true, []MapLayer{LayerAutoNaviSat, LayerGoogleSat, LayerMapTilerSat, LayerAutoNavi, LayerGoogleMaps, LayerMapTiler, LayerEsriStreets, LayerOSM}},
		{"Philadelphia", 39.98, -75.18, LayerAutoSat, true, []MapLayer{LayerGoogleSat, LayerUSGS, LayerMapTilerSat, LayerGoogleMaps, LayerMapTiler, LayerEsriStreets, LayerOSM}},
		{"manual", 39.98, -75.18, LayerOSM, false, []MapLayer{LayerOSM, LayerGoogleMaps, LayerEsriStreets}},
		{"Seoul", 37.57, 126.98, LayerAuto, false, []MapLayer{LayerGoogleMaps, LayerEsriStreets, LayerOSM}},
		{"Toronto", 43.65, -79.38, LayerUSGS, false, []MapLayer{LayerGoogleSat, LayerGoogleMaps, LayerEsriStreets, LayerOSM}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.choice.candidates(tc.lat, tc.lng, tc.withKey); !slices.Equal(got, tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
	for _, location := range [][2]float64{{37.57, 126.98}, {13.75, 100.5}, {25.03, 121.56}, {22.28, 114.16}} {
		lat, lng := wgsToGCJ(location[0], location[1])
		if lat != location[0] || lng != location[1] {
			t.Fatalf("GCJ shifted unsupported location %v", location)
		}
	}
}

func TestViewportProjectionsAndBounds(t *testing.T) {
	const lat, lng = 39.90872, 116.39748
	wgs := viewport(LayerOSM, "zh-CN", lat, lng, 17, 820, 560)
	amap := viewport(LayerAutoNavi, "zh-CN", lat, lng, 17, 820, 560)
	if wgs.center.x == amap.center.x || wgs.center.lang != "" || amap.center.lang != "" {
		t.Fatalf("misprojected %v %v", wgs, amap)
	}
	for _, l := range []MapLayer{LayerMapTiler, LayerMapTilerSat, LayerEsriStreets} {
		v := viewport(l, "en", lat, lng, 17, 820, 560)
		if v.left != wgs.left || v.top != wgs.top {
			t.Fatalf("%v unexpectedly shifted", l)
		}
	}
	// Exactly 2x2 tiles. No outer rows may be prefetched.
	v := viewport(LayerOSM, "en", 0, 0, 4, 512, 512)
	if v.minX != 7 || v.maxX != 8 || v.minY != 7 || v.maxY != 8 {
		t.Fatalf("extra tiles requested: %+v", v)
	}
	v = viewport(LayerUSGS, "en", 39.9831671, -75.1865928, 18, 820, 560)
	if v.pitch != 1024 || v.center.z != 16 || v.center.x != 19080 || v.center.y != 24814 {
		t.Fatalf("bad USGS overzoom: %+v", v)
	}
	v = viewport(LayerOSM, "en", 85.05112878, 180, 4, 820, 560)
	if v.minY != 0 || v.center.x != 0 || v.key(-1, 0).x != 15 || !v.contains(v.key(-1, 0)) || !v.contains(v.center) || v.contains(v.key(4, 0)) {
		t.Fatalf("bad world wrapping: %+v", v)
	}
}

func TestPanReleasesBusyWorkersAndDiscardsStaleQueue(t *testing.T) {
	n := newMapNetwork()
	started := make(chan struct{}, tileWorkers)
	stopped := make(chan struct{}, tileWorkers)
	good := testTile(t, color.RGBA{80, 125, 131, 255}, true)
	n.client.Transport = mapTransport(func(r *http.Request) (*http.Response, error) {
		if strings.Contains(r.URL.Path, "x=4096&") {
			return mapResponse(200, good), nil
		}
		started <- struct{}{}
		<-r.Context().Done()
		stopped <- struct{}{}
		return nil, r.Context().Err()
	})
	ready := make(chan struct{}, 1)
	tm := newTileManager(n, "", func() { ready <- struct{}{} })
	defer tm.Close()
	a := &nativeApp{svc: &SpooferService{network: n}, tiles: tm, wgsLng: -75, zoom: 13}
	a.resolveLayer(820, 560)
	v := viewport(a.layer, a.googleLang(), 0, a.wgsLng, a.zoom, 820, 560)
	for y := v.minY; y <= v.maxY; y++ {
		for x := v.minX; x <= v.maxX; x++ {
			tm.tile(v.key(x, y), true)
		}
	}
	wait := func(event <-chan struct{}) {
		t.Helper()
		select {
		case <-event:
		case <-time.After(2 * time.Second):
			t.Fatal("a worker was not started, released or reassigned")
		}
	}
	for range tileWorkers {
		wait(started)
	}
	tm.mu.Lock()
	queued := len(tm.queue)
	tm.mu.Unlock()
	if queued == 0 {
		t.Fatal("test did not saturate the worker pool")
	}
	a.wgsLng, a.dragging = 0, true
	a.resolveLayer(820, 560)
	next := viewport(a.layer, a.googleLang(), 0, 0, a.zoom, 820, 560).center
	tm.tile(next, true)
	for range tileWorkers {
		wait(stopped)
	}
	wait(ready)
	tm.mu.Lock()
	defer tm.mu.Unlock()
	if len(started) != 0 || len(tm.inflight) != 0 || len(tm.queue) != 0 || tm.cache[next] == nil || len(tm.failed) != 0 {
		t.Fatal("new view was blocked, old jobs ran, or cancellation was counted as an outage")
	}
}

func TestMapTilerTilesStayInMemoryUntilKeyChange(t *testing.T) {
	n := newMapNetwork()
	key := "test-map-token"
	n.key.Store(&key)
	good := testTile(t, color.RGBA{80, 125, 131, 255}, true)
	n.client.Transport = mapTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "api.maptiler.com" || r.URL.Query().Get("key") != key {
			t.Error("key not attached to MapTiler request")
		}
		return mapResponse(200, good), nil
	})
	ready := make(chan struct{}, 1)
	root := t.TempDir()
	tm := newTileManager(n, root, func() { ready <- struct{}{} })
	defer tm.Close()
	a := &nativeApp{svc: &SpooferService{network: n}, tiles: tm, choice: LayerMapTiler, zoom: 14}
	a.resolveLayer(820, 560)
	k := viewport(LayerMapTiler, "en", 0, 0, 14, 820, 560).center
	tm.tile(k, true)
	select {
	case <-ready:
	case <-time.After(2 * time.Second):
		t.Fatal("no MapTiler response")
	}
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != 0 || tm.tile(k, false) == nil {
		t.Fatal("expected a memory-only MapTiler tile")
	}
	tm.reset(false)
	if tm.tile(k, false) == nil {
		t.Fatal("network retry should keep valid imagery")
	}
	n.key.Store(nil)
	tm.reset(true)
	if tm.tile(k, false) != nil {
		t.Fatal("removed key retained its imagery")
	}
}

func TestProviderTileURLs(t *testing.T) {
	n := newMapNetwork()
	n.osmURL = "https://tile.openstreetmap.org"
	k := tileKey{layer: LayerMapTiler, z: 16, x: 19080, y: 24814}
	if got := n.tileURL(k); got != "" {
		t.Fatal("missing key should not issue a request")
	}
	key := "example-test-key"
	n.key.Store(&key)
	for l, want := range map[MapLayer]string{
		LayerOSM:         "https://tile.openstreetmap.org/16/19080/24814.png",
		LayerUSGS:        "https://basemap.nationalmap.gov/arcgis/rest/services/USGSImageryOnly/MapServer/tile/16/24814/19080",
		LayerMapTiler:    "https://api.maptiler.com/maps/streets-v4/256/16/19080/24814.png?key=example-test-key",
		LayerMapTilerSat: "https://api.maptiler.com/tiles/satellite-v2/16/19080/24814.jpg?key=example-test-key",
	} {
		k.layer = l
		if got := n.tileURL(k); got != want {
			t.Errorf("got %s, want %s", got, want)
		}
	}
}

func TestTileValidationDistinguishesCoverageFromWaterAndLabels(t *testing.T) {
	land := color.RGBA{252, 249, 242, 255}
	for _, tc := range []struct {
		name string
		k    tileKey
		data []byte
		want error
	}{
		{"empty land", tileKey{layer: LayerAutoNavi}, testTile(t, land, false), errNoCoverage},
		{"land with detail", tileKey{layer: LayerAutoNavi}, testTile(t, land, true), nil},
		{"water", tileKey{layer: LayerGoogleMaps}, testTile(t, color.RGBA{164, 208, 230, 255}, false), nil},
		{"blank overlay", tileKey{layer: LayerAutoNaviSat, overlay: true}, testTile(t, color.RGBA{}, false), nil},
		{"transparent base", tileKey{layer: LayerEsriStreets}, testTile(t, color.RGBA{}, false), errNoCoverage},
		{"error html", tileKey{layer: LayerGoogleMaps}, []byte("<html>error</html>"), errInvalidTile},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bm, err := decodeTile(tc.k, tc.data)
			if !errors.Is(err, tc.want) || (bm == nil) != (tc.want != nil) {
				t.Fatalf("bitmap=%v err=%v", bm != nil, err)
			}
		})
	}
}

func TestProxyTileCacheRejectsBadDataAndReusesGoodData(t *testing.T) {
	bad := testTile(t, color.RGBA{252, 249, 242, 255}, false)
	good := testTile(t, color.RGBA{252, 249, 242, 255}, true)
	var hits atomic.Int32
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Host != "maps.invalid" || r.URL.Path != "/12/14/16.png" || !strings.HasPrefix(r.UserAgent(), "iOS-Location-MyGo/") {
			t.Errorf("unexpected OSM request %s %s", r.URL, r.UserAgent())
		}
		if hits.Add(1) == 1 {
			io.WriteString(w, "invalid cached response")
			return
		}
		w.Write(good)
	}))
	defer proxy.Close()
	n := newMapNetwork()
	n.osmURL = "http://maps.invalid"
	n.settings.Store(&proxySettings{Mode: proxyManual, Address: proxy.URL})
	root := t.TempDir()
	k := tileKey{layer: LayerAutoNavi, z: 12, x: 14, y: 16}
	writeTile(k.diskPath(root), bad)
	if _, err := n.loadTile(t.Context(), root, k); !errors.Is(err, errNoCoverage) {
		t.Fatalf("stale placeholder accepted: %v", err)
	}
	if _, err := os.Stat(k.diskPath(root)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("stale placeholder retained")
	}
	k.layer = LayerOSM
	if _, err := n.loadTile(t.Context(), root, k); !errors.Is(err, errInvalidTile) {
		t.Fatalf("bad response accepted: %v", err)
	}
	for range 2 {
		if bm, err := n.loadTile(t.Context(), root, k); err != nil || bm == nil {
			t.Fatalf("expected valid bitmap, got %v", err)
		}
	}
	if hits.Load() != 2 {
		t.Fatalf("corrupt tile reused or valid tile not cached: %d requests", hits.Load())
	}
}

func TestWholeViewportFailsOverAndRetryRecovers(t *testing.T) {
	n := newMapNetwork()
	blank := testTile(t, color.RGBA{252, 249, 242, 255}, false)
	good := testTile(t, color.RGBA{81, 132, 158, 255}, true)
	var hits atomic.Int32
	n.client.Transport = mapTransport(func(req *http.Request) (*http.Response, error) {
		switch hits.Add(1) {
		case 1:
			if !strings.HasSuffix(req.URL.Host, ".autonavi.com") {
				t.Errorf("wrong primary: %v", req.URL)
			}
			return mapResponse(200, blank), nil
		case 2:
			if !strings.HasSuffix(req.URL.Host, ".google.com") {
				t.Errorf("wrong secondary: %v", req.URL)
			}
			return mapResponse(503, nil), nil
		case 3:
			if req.URL.Host != "server.arcgisonline.com" {
				t.Errorf("expected Esri: %v", req.URL)
			}
		case 4:
			if !strings.HasSuffix(req.URL.Host, ".autonavi.com") {
				t.Errorf("retry skipped primary: %v", req.URL)
			}
		default:
			t.Errorf("unexpected request %v", req.URL)
		}
		return mapResponse(200, good), nil
	})
	updated := make(chan struct{}, 6)
	tm := newTileManager(n, t.TempDir(), func() { updated <- struct{}{} })
	defer tm.Close()
	a := &nativeApp{svc: &SpooferService{network: n}, tiles: tm, choice: LayerAutoNavi, wgsLat: 39.98, wgsLng: -75.18, zoom: 15}
	request := func(want MapLayer) tileKey {
		t.Helper()
		a.resolveLayer(820, 560)
		if a.layer != want || a.mapUnavailable || a.mapFallback != (want != a.choice) {
			t.Fatalf("wrong effective layer %v (want %v), fallback=%v unavailable=%v", a.layer, want, a.mapFallback, a.mapUnavailable)
		}
		k := viewport(a.layer, a.googleLang(), a.wgsLat, a.wgsLng, a.zoom, 820, 560).center
		tm.tile(k, true)
		select {
		case <-updated:
		case <-time.After(3 * time.Second):
			t.Fatal("no completion")
		}
		return k
	}
	bad := request(LayerAutoNavi)
	if _, err := os.Stat(bad.diskPath(tm.diskRoot)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("blank tile written to disk")
	}
	request(LayerGoogleMaps)
	selected := request(LayerEsriStreets)
	for range 10 {
		a.resolveLayer(820, 560)
		if a.layer != LayerEsriStreets || tm.tile(selected, true) == nil {
			t.Fatal("fallback did not stick")
		}
	}
	tm.reset(false)
	if tm.tile(request(LayerAutoNavi), false) == nil || hits.Load() != 4 || a.wgsLat != 39.98 || a.wgsLng != -75.18 || a.zoom != 15 {
		t.Fatal("retry failed or moved underlying coordinates")
	}
}

func TestSwitchCancelsStaleProviderAndDoesNotBlockNewLayer(t *testing.T) {
	n := newMapNetwork()
	started, stopped := make(chan struct{}), make(chan struct{})
	good := testTile(t, color.RGBA{80, 125, 131, 255}, true)
	n.client.Transport = mapTransport(func(r *http.Request) (*http.Response, error) {
		if strings.HasSuffix(r.URL.Host, "google.com") {
			close(started)
			<-r.Context().Done()
			close(stopped)
			return nil, context.Canceled
		}
		return mapResponse(200, good), nil
	})
	updated := make(chan struct{}, 2)
	tm := newTileManager(n, "", func() { updated <- struct{}{} })
	defer tm.Close()
	a := &nativeApp{svc: &SpooferService{network: n}, tiles: tm, zoom: 13}
	a.resolveLayer(820, 560)
	old := viewport(a.layer, "en", 0, 0, 13, 820, 560).center
	tm.tile(old, true)
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("no initial request")
	}
	a.chooseLayer(LayerOSM)
	a.resolveLayer(820, 560)
	next := viewport(a.layer, "en", 0, 0, 13, 820, 560).center
	tm.tile(next, true)
	for _, event := range []chan struct{}{stopped, updated} {
		select {
		case <-event:
		case <-time.After(3 * time.Second):
			t.Fatal("stale load still running or new map did not finish")
		}
	}
	if tm.tile(next, false) == nil || tm.tile(old, false) != nil {
		t.Fatal("stale completion interfered with new layer")
	}
}

func TestMissingOverlayAndEdgeDoNotDisplaceWorkingCenter(t *testing.T) {
	v := viewport(LayerAutoNaviSat, "en", 39.9, 116.4, 14, 820, 560)
	tm := &TileManager{cache: map[tileKey]*ui.Bitmap{}, failed: map[tileKey]time.Time{}, blocked: map[MapLayer]time.Time{}}
	k := v.center
	k.overlay = true
	tm.failLocked(k, serviceStatus(503))
	tm.failLocked(v.key(v.minX, v.minY), errNoCoverage)
	if !tm.availableLocked(v, time.Now()) {
		t.Fatal("minor edge/overlay error forced a provider switch")
	}
	for y := v.minY; y <= v.maxY; y++ {
		for x := v.minX; x <= v.maxX; x++ {
			k := v.key(x, y)
			if k != v.center {
				tm.failLocked(k, errNoCoverage)
			}
		}
	}
	if tm.availableLocked(v, time.Now()) {
		t.Fatal("missing majority still treated as a usable layer")
	}
}
