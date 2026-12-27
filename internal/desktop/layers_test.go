package desktop

import (
	"errors"
	"image/color"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/yeshan333/ios-location-mygo/internal/keychain"
	"github.com/yeshan333/ios-location-mygo/internal/locales"
	"github.com/yeshan333/ios-location-mygo/internal/maps"
	"github.com/yeshan333/ios-location-mygo/internal/testutil"
)

func TestLayerPickerAndKeychain(t *testing.T) {
	t.Setenv("IOS_LOCATION_NOMINATIM_URL", "")
	t.Setenv("IOS_LOCATION_PHOTON_URL", "")
	store := &testutil.Keychain{}
	dir := t.TempDir()
	a := newTestApp(t, nil, maps.Options{Secrets: store})
	n := a.network
	saveProxy(t, n, maps.ProxySettings{Mode: maps.ProxyDirect})
	n.Load(dir)
	a.camera.Set(maps.Camera{Layer: maps.LayerGoogleMaps, Choice: maps.LayerAuto, Zoom: 18})
	tt := tester(t, a, func() { a.buildLayerBar(); a.buildProxyDialog() })
	click := func(label string) { t.Helper(); clickMapControl(t, tt, label) }
	click(locales.LayerSource())
	click(maps.LayerOSM.Label())
	if a.camera.Peek().Choice != maps.LayerOSM || a.layerMenuOpen.Peek() {
		t.Fatal("selecting an unkeyed layer failed")
	}
	click(locales.LayerSatellite())
	click(locales.LayerSource())
	click(maps.LayerUSGS.Label())
	if a.camera.Peek().Choice != maps.LayerUSGS || a.camera.Peek().Zoom != 16 {
		t.Fatal("wrong satellite layer or zoom")
	}
	click(locales.LayerSource())
	click(maps.LayerMapTilerSat.Label())
	if a.camera.Peek().Choice != maps.LayerUSGS || a.proxyDialog.Peek() == nil || a.proxyDialog.Peek().page.Peek() != 1 {
		t.Fatal("missing-key selection changed the source or failed to open setup")
	}
	const fakeKey = "test-only-not-a-real-key"
	// The heading and field share the same text. Target the actual secure input.
	for _, field := range tt.AccessAll() {
		if field.Name == locales.KeyTitle() && field.Password {
			b := field.Bounds
			tt.ClickAt(ui.Point{X: b.X + b.W/2, Y: b.Y + b.H/2})
			break
		}
	}
	tt.Type(fakeKey)
	if a.proxyDialog.Peek().keyInput.Peek() != fakeKey {
		t.Fatal("key entry did not reach the secure input")
	}
	var masked bool
	for _, field := range tt.AccessAll() {
		if field.Name == locales.KeyTitle() && field.Password {
			masked = true
		}
		if strings.Contains(field.Value, fakeKey) {
			t.Fatal("password value visible in accessibility tree")
		}
	}
	if !masked || tt.HasText(fakeKey) {
		t.Fatal("key input must be a password field")
	}
	store.DenyWrite = true
	click(locales.BtnSave())
	if !tt.HasText(locales.KeychainError()) || n.HasMapKey() || a.camera.Peek().Choice != maps.LayerUSGS {
		t.Fatalf("failed keychain write must leave settings untouched, selected=%v, saved=%t, view=%v", a.camera.Peek().Choice, n.HasMapKey(), tt.Texts())
	}
	store.DenyWrite = false
	click(locales.BtnSave())
	if !n.HasMapKey() || store.Entries[keychain.MapTiler] != fakeKey || a.camera.Peek().Choice != maps.LayerMapTilerSat || a.proxyDialog.Peek() != nil {
		t.Fatal("saving a key did not activate selected provider")
	}
	if _, err := os.Stat(filepath.Join(dir, "proxy.json")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("saving a key must not write proxy settings")
	}
	fresh := maps.NewNetwork(maps.Options{Secrets: store, Transport: mockSearchWithKey(t, fakeKey)})
	if err := fresh.LoadMapKey(); err != nil || !fresh.HasMapKey() {
		t.Fatal("key was not restored")
	}
	if results, err := fresh.SearchPlace(t.Context(), "Seattle"); err != nil || len(results) != 1 || results[0].Source != "MapTiler" {
		t.Fatalf("restored key was not used for MapTiler search: %v %v", results, err)
	}
	a.openProxySettings()
	tt.Frame()
	click("MapTiler")
	if a.proxyDialog.Peek().keyInput.Peek() != "" || !tt.HasText(locales.KeyStored()) {
		t.Fatal("stored key exposed or configured state missing")
	}
	click(locales.KeyRemove())
	if a.camera.Peek().Choice != maps.LayerAutoSat || n.HasMapKey() || len(store.Entries) != 0 {
		t.Fatal("removal should clear the key and keep satellite mode")
	}
}

func TestMapViewShowsActualProviderAndPreservesTarget(t *testing.T) {
	updates := make(pendingUpdates, 64)
	blank := testutil.Tile(t, color.RGBA{252, 249, 242, 255}, false)
	good := testutil.Tile(t, color.RGBA{180, 221, 204, 255}, true)
	tr := testutil.Transport(func(r *http.Request) (*http.Response, error) {
		if strings.HasSuffix(r.URL.Host, "autonavi.com") {
			return testutil.Response(200, blank), nil
		}
		if !strings.HasSuffix(r.URL.Host, "google.com") {
			t.Errorf("unexpected fallback host %v", r.URL.Host)
		}
		return testutil.Response(200, good), nil
	})
	a := newTestApp(t, updates, maps.Options{Transport: tr})
	a.camera.Set(maps.Camera{Choice: maps.LayerAutoNavi, Lat: 39.98, Lng: -75.18, Zoom: 15})
	a.collapsed.Set(true)
	a.tiles = maps.NewTileManager(a.network, "", a.invalidate)
	defer a.tiles.Close()
	tt := tester(t, a, a.view)
	deadline := time.After(4 * time.Second)
	for a.camera.Peek().Layer != maps.LayerGoogleMaps || !a.tiles.CenterReady(a.camera.Peek(), googleLang()) {
		select {
		case fn := <-updates:
			fn()
			tt.Frame()
		case <-deadline:
			t.Fatalf("no fallback map: %v", tt.Texts())
		}
	}
	tt.Frame()
	if a.camera.Peek().Unavailable || a.camera.Peek().Layer != maps.LayerGoogleMaps || a.camera.Peek().Choice != maps.LayerAutoNavi || !tt.HasText(locales.LayerFallback(maps.LayerGoogleMaps.Label())) || !tt.HasText(maps.LayerGoogleMaps.Attribution()) || tt.HasText(maps.LayerAutoNavi.Attribution()) {
		t.Fatalf("UI doesn't describe the displayed map: %v", tt.Texts())
	}
	if a.camera.Peek().Lat != 39.98 || a.camera.Peek().Lng != -75.18 || a.camera.Peek().Zoom != 15 || a.svc.GetState().Active {
		t.Fatal("map switch changed target or device")
	}
}

func TestBackupCheckboxPersists(t *testing.T) {
	t.Setenv("IOS_LOCATION_NOMINATIM_URL", "")
	dir := t.TempDir()
	a := newTestApp(t, nil, maps.Options{})
	a.network.Load(dir)
	saveProxy(t, a.network, maps.ProxySettings{Mode: maps.ProxyDirect})
	a.openProxySettings()
	tt := tester(t, a, a.buildProxyDialog)
	clickMapControl(t, tt, locales.SearchFallback())
	clickMapControl(t, tt, locales.BtnSave())
	fresh := maps.NewNetwork(maps.Options{})
	fresh.Load(dir)
	if got := fresh.Settings(); !got.SingleSearch || got.Mode != maps.ProxyDirect {
		t.Fatalf("saved preferences %+v", got)
	}
}

func TestPartialStreetMatchesRequireSelection(t *testing.T) {
	place := maps.SearchResult{Source: "Photon", Name: "Magic Gardens", Sub: "South Street, Philadelphia", Latitude: 39.94, Longitude: -75.15}
	a := newTestApp(t, nil, maps.Options{})
	show := func(query string) {
		a.searchQuery.Set(query)
		a.search.Set(&searchState{query: query, results: []maps.SearchResult{place}})
	}
	show("Philadelphia Maud Street")
	tt := searchTester(t, a)
	if !tt.HasText(locales.SearchPartial()) || !tt.HasText(place.Source) || a.camera.Peek().Lat != 0 || a.camera.Peek().Lng != 0 {
		t.Fatalf("missing warning/source or unexpected jump: %v", tt.Texts())
	}
	show("SOUTH St., Philadelphia")
	tt.Frame()
	if tt.HasText(locales.SearchPartial()) {
		t.Fatal("street in the address was missed")
	}
	clickMapControl(t, tt, place.Name)
	if a.camera.Peek().Lat != place.Latitude || a.camera.Peek().Lng != place.Longitude || a.search.Peek() != nil || tt.HasText(place.Source) {
		t.Fatal("choosing a result should jump and dismiss results and attribution")
	}
}

func TestOfflineMapStopsRequestsAndRetryRecovers(t *testing.T) {
	t.Setenv("IOS_LOCATION_OSM_URL", "")
	good := testutil.Tile(t, color.RGBA{180, 221, 204, 255}, true)
	var online atomic.Bool
	var attempts atomic.Int32
	tr := testutil.Transport(func(r *http.Request) (*http.Response, error) {
		if online.Load() {
			return testutil.Response(200, good), nil
		}
		attempts.Add(1)
		switch {
		case strings.HasSuffix(r.URL.Host, ".google.com"):
			return testutil.Response(503, nil), nil
		case r.URL.Host == "server.arcgisonline.com":
			return testutil.Response(403, nil), nil
		case r.URL.Host == "tile.openstreetmap.org":
			return testutil.Response(429, nil), nil
		}
		t.Errorf("unexpected provider %s", r.URL.Host)
		return testutil.Response(500, nil), nil
	})
	updates := make(pendingUpdates, 64)
	a := newTestApp(t, updates, maps.Options{Transport: tr})
	a.camera.Set(maps.Camera{Lat: 39.98, Lng: -75.18, Zoom: 15})
	a.collapsed.Set(true)
	a.tiles = maps.NewTileManager(a.network, "", a.invalidate)
	defer a.tiles.Close()
	tt := tester(t, a, a.view)
	for range 3 {
		updates.next(t)()
		tt.Frame()
	}
	for range 4 {
		tt.Frame()
	}
	if attempts.Load() != 3 || !a.camera.Peek().Unavailable || !tt.HasText(locales.LayerUnavailable()) {
		t.Fatalf("expected a visible outage after 3 requests, got %d: %v", attempts.Load(), tt.Texts())
	}
	online.Store(true)
	clickMapControl(t, tt, locales.LayerRetry())
	updates.next(t)()
	tt.Frame()
	if !a.tiles.CenterReady(a.camera.Peek(), googleLang()) || a.camera.Peek().Layer != maps.LayerGoogleMaps || a.camera.Peek().Unavailable || tt.HasText(locales.LayerUnavailable()) {
		t.Fatalf("retry did not restore the preferred map: %v", tt.Texts())
	}
}

func mockSearchWithKey(t *testing.T, want string) http.RoundTripper {
	return testutil.Transport(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Host {
		case "nominatim.openstreetmap.org":
			return testutil.Response(200, []byte("[]")), nil
		case "api.maptiler.com":
			if r.URL.Query().Get("key") != want {
				t.Error("restored key does not match submitted key")
			}
			return testutil.Response(200, []byte(`{"features":[{"text":"Seattle","place_name":"Seattle, WA","center":[-122.3,47.6],"properties":{}}]}`)), nil
		default:
			t.Errorf("unexpected provider %v", r.URL.Host)
			return testutil.Response(500, nil), nil
		}
	})
}
