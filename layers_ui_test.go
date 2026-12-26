package main

import (
	"errors"
	"image/color"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"ios-location-mygo/locales"
)

type testKeychain struct {
	entries map[string]string
	denied  bool
}

func (s *testKeychain) Get(account string) ([]byte, error) {
	v, ok := s.entries[account]
	if !ok {
		return nil, mygo.ErrSecretNotFound
	}
	return []byte(v), nil
}
func (s *testKeychain) Set(account string, data []byte) error {
	if s.denied {
		return errors.New("denied")
	}
	s.entries[account] = string(data)
	return nil
}
func (s *testKeychain) Delete(account string) error {
	if s.denied {
		return errors.New("denied")
	}
	delete(s.entries, account)
	return nil
}

func clickMapControl(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatalf("click %q: %v, visible %v", label, err, tt.Texts())
	}
	tt.Frame()
}

func TestLayerPickerAndKeychain(t *testing.T) {
	store := &testKeychain{entries: map[string]string{}}
	svc := NewSpooferService()
	n := svc.network
	n.secrets = store
	n.settings.Store(&proxySettings{Mode: proxyDirect})
	n.load(t.TempDir())
	a := &nativeApp{svc: svc, layer: LayerGoogleMaps, choice: LayerAuto, zoom: 18}
	tt := ui.NewTester(func(c *ui.Context) {
		pal := makePalette(c.Theme())
		a.buildLayerBar(c, pal)
		a.buildProxyDialog(c, pal)
	}, 820, 560)
	click := func(label string) { t.Helper(); clickMapControl(t, tt, label) }
	click(locales.LayerSource())
	click(LayerOSM.label())
	if a.choice != LayerOSM || a.layerMenuOpen {
		t.Fatal("selecting an unkeyed layer failed")
	}
	click(locales.LayerSatellite())
	click(locales.LayerSource())
	click(LayerUSGS.label())
	if a.choice != LayerUSGS || a.zoom != 16 {
		t.Fatal("wrong satellite layer or zoom")
	}
	click(locales.LayerSource())
	click(LayerMapTilerSat.label())
	if a.choice != LayerUSGS || a.proxyDialog == nil || a.proxyDialog.page != 1 {
		t.Fatal("missing-key selection changed the source or failed to open setup")
	}
	const fakeKey = "test-only-not-a-real-key"
	// The heading and field share the same text. Target the actual secure input.
	for _, field := range tt.AccessAll() {
		if field.Name == locales.KeyTitle() && field.Password {
			b := field.Bounds
			tt.ClickAt(b.X+b.W/2, b.Y+b.H/2)
			break
		}
	}
	tt.Type(fakeKey)
	if a.proxyDialog.keyInput != fakeKey {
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
	store.denied = true
	click(locales.BtnSave())
	if !tt.HasText(locales.KeychainError()) || n.mapTilerKey() != "" || a.choice != LayerUSGS {
		t.Fatalf("failed keychain write must leave settings untouched, selected=%v, saved=%t, view=%v", a.choice, n.mapTilerKey() != "", tt.Texts())
	}
	store.denied = false
	click(locales.BtnSave())
	if n.mapTilerKey() != fakeKey || a.choice != LayerMapTilerSat || a.proxyDialog != nil {
		t.Fatal("saving a key did not activate selected provider")
	}
	if _, err := os.Stat(n.path); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("saving a key must not write proxy settings")
	}
	fresh := newMapNetwork()
	fresh.secrets = store
	if err := fresh.loadMapKey(); err != nil || fresh.mapTilerKey() != fakeKey {
		t.Fatal("key was not restored")
	}
	a.openProxySettings()
	tt.Frame()
	click("MapTiler")
	if a.proxyDialog.keyInput != "" || !tt.HasText(locales.KeyStored()) {
		t.Fatal("stored key exposed or configured state missing")
	}
	click(locales.KeyRemove())
	if a.choice != LayerAutoSat || n.mapTilerKey() != "" || len(store.entries) != 0 {
		t.Fatal("removal should clear the key and keep satellite mode")
	}
}

func TestMapViewShowsActualProviderAndPreservesTarget(t *testing.T) {
	svc := NewSpooferService()
	ready := make(chan struct{}, 64)
	blank := testTile(t, color.RGBA{252, 249, 242, 255}, false)
	good := testTile(t, color.RGBA{180, 221, 204, 255}, true)
	svc.network.client.Transport = mapTransport(func(r *http.Request) (*http.Response, error) {
		if strings.HasSuffix(r.URL.Host, "autonavi.com") {
			return mapResponse(200, blank), nil
		}
		if !strings.HasSuffix(r.URL.Host, "google.com") {
			t.Errorf("unexpected fallback host %v", r.URL.Host)
		}
		return mapResponse(200, good), nil
	})
	a := &nativeApp{svc: svc, choice: LayerAutoNavi, wgsLat: 39.98, wgsLng: -75.18, zoom: 15, collapsed: true}
	a.tiles = newTileManager(svc.network, "", func() { ready <- struct{}{} })
	defer a.tiles.Close()
	tt := ui.NewTester(a.view, 820, 560)
	deadline := time.After(4 * time.Second)
	k := viewport(LayerGoogleMaps, a.googleLang(), a.wgsLat, a.wgsLng, 15, 820, 560).center
	for a.tiles.tile(k, false) == nil {
		select {
		case <-ready:
			tt.Frame()
		case <-deadline:
			t.Fatalf("no fallback map: %v", tt.Texts())
		}
	}
	tt.Frame()
	if a.mapUnavailable || a.layer != LayerGoogleMaps || a.choice != LayerAutoNavi || !tt.HasText(locales.LayerFallback(LayerGoogleMaps.label())) || !tt.HasText(LayerGoogleMaps.attribution()) || tt.HasText(LayerAutoNavi.attribution()) {
		t.Fatalf("UI doesn't describe the displayed map: %v", tt.Texts())
	}
	if a.wgsLat != 39.98 || a.wgsLng != -75.18 || a.zoom != 15 || svc.GetState().Active {
		t.Fatal("map switch changed target or device")
	}
}

func TestBackupCheckboxPersists(t *testing.T) {
	t.Setenv("IOS_LOCATION_NOMINATIM_URL", "")
	svc := NewSpooferService()
	svc.network.settings.Store(&proxySettings{Mode: proxyDirect})
	dir := t.TempDir()
	svc.network.load(dir)
	a := &nativeApp{svc: svc}
	a.openProxySettings()
	tt := ui.NewTester(func(c *ui.Context) { a.buildProxyDialog(c, makePalette(c.Theme())) }, 820, 560)
	clickMapControl(t, tt, locales.SearchFallback())
	clickMapControl(t, tt, locales.BtnSave())
	fresh := newMapNetwork()
	fresh.load(dir)
	if got := fresh.settings.Load(); !got.SingleSearch || got.Mode != proxyDirect {
		t.Fatalf("saved preferences %+v", got)
	}
}

func TestPartialStreetMatchesRequireSelection(t *testing.T) {
	place := SearchResult{Source: "Photon", Name: "Magic Gardens", Sub: "South Street, Philadelphia", Latitude: 39.94, Longitude: -75.15}
	a := &nativeApp{searchQuery: "Philadelphia Maud Street", searchOpen: true, searchResults: []SearchResult{place}}
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Width(296).Children(func() { a.buildSearchSection(c, makePalette(c.Theme())) })
	}, 820, 560)
	if !tt.HasText(locales.SearchPartial()) || !tt.HasText(place.Source) || a.wgsLat != 0 || a.wgsLng != 0 {
		t.Fatalf("missing warning/source or unexpected jump: %v", tt.Texts())
	}
	a.searchQuery = "SOUTH St., Philadelphia"
	tt.Frame()
	if tt.HasText(locales.SearchPartial()) {
		t.Fatal("street in the address was missed")
	}
	clickMapControl(t, tt, place.Name)
	if a.wgsLat != place.Latitude || a.wgsLng != place.Longitude || a.searchOpen || tt.HasText(place.Source) {
		t.Fatal("choosing a result should jump and dismiss results and attribution")
	}
}

func TestOfflineMapStopsRequestsAndRetryRecovers(t *testing.T) {
	t.Setenv("IOS_LOCATION_OSM_URL", "")
	svc := NewSpooferService()
	good := testTile(t, color.RGBA{180, 221, 204, 255}, true)
	var online atomic.Bool
	var attempts atomic.Int32
	svc.network.client.Transport = mapTransport(func(r *http.Request) (*http.Response, error) {
		if online.Load() {
			return mapResponse(200, good), nil
		}
		attempts.Add(1)
		switch {
		case strings.HasSuffix(r.URL.Host, ".google.com"):
			return mapResponse(503, nil), nil
		case r.URL.Host == "server.arcgisonline.com":
			return mapResponse(403, nil), nil
		case r.URL.Host == "tile.openstreetmap.org":
			return mapResponse(429, nil), nil
		}
		t.Errorf("unexpected provider %s", r.URL.Host)
		return mapResponse(500, nil), nil
	})
	updates := make(pendingUpdates, 64)
	a := &nativeApp{svc: svc, win: updates, wgsLat: 39.98, wgsLng: -75.18, zoom: 15, collapsed: true}
	a.tiles = newTileManager(svc.network, "", a.invalidate)
	defer a.tiles.Close()
	tt := ui.NewTester(a.view, 820, 560)
	for range 3 {
		updates.next(t)()
		tt.Frame()
	}
	for range 4 {
		tt.Frame()
	}
	if attempts.Load() != 3 || !a.mapUnavailable || !tt.HasText(locales.LayerUnavailable()) {
		t.Fatalf("expected a visible outage after 3 requests, got %d: %v", attempts.Load(), tt.Texts())
	}
	online.Store(true)
	clickMapControl(t, tt, locales.LayerRetry())
	updates.next(t)()
	tt.Frame()
	center := viewport(LayerGoogleMaps, a.googleLang(), a.wgsLat, a.wgsLng, a.zoom, 820, 560).center
	if a.tiles.tile(center, false) == nil || a.layer != LayerGoogleMaps || a.mapUnavailable || tt.HasText(locales.LayerUnavailable()) {
		t.Fatalf("retry did not restore the preferred map: %v", tt.Texts())
	}
}
