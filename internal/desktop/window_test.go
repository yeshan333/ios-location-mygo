package desktop

import (
	"image/color"
	"math"
	"net/http"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/yeshan333/ios-location-mygo/internal/device"
	"github.com/yeshan333/ios-location-mygo/internal/geo"
	"github.com/yeshan333/ios-location-mygo/internal/locales"
	"github.com/yeshan333/ios-location-mygo/internal/maps"
	"github.com/yeshan333/ios-location-mygo/internal/testutil"
)

func mapTester(t *testing.T) (*nativeApp, *ui.Tester) {
	t.Helper()
	tile := testutil.Tile(t, color.RGBA{R: 180, G: 221, B: 204, A: 255}, true)
	tr := testutil.Transport(func(*http.Request) (*http.Response, error) { return testutil.Response(200, tile), nil })
	a := newTestApp(t, nil, maps.Options{Transport: tr})
	a.tiles = maps.NewTileManager(a.network, "", nil)
	t.Cleanup(a.tiles.Close)
	a.camera.Set(maps.Camera{Lat: 40, Lng: -75, Zoom: 13, Layer: maps.LayerGoogleMaps})
	return a, tester(t, a, a.view)
}

func TestMapGesturesKeepPointerAnchorAndRespectOverlays(t *testing.T) {
	a, tt := mapTester(t)
	start := a.camera.Peek()
	tt.Scroll(ui.Point{X: 150, Y: 220}, 0, -100)
	if a.camera.Peek() != start {
		t.Fatal("scrolling the inspector changed the map")
	}
	from, to := ui.Point{X: 500, Y: 230}, ui.Point{X: 572, Y: 266}
	tt.Drag(from, to)
	cam := a.camera.Peek()
	x, y := geo.WorldPixels(start.Lat, start.Lng, start.Zoom)
	check := func(wantX, wantY float64) {
		t.Helper()
		cam := a.camera.Peek()
		gotX, gotY := geo.WorldPixels(cam.Lat, cam.Lng, cam.Zoom)
		if cam.Dragging || math.Abs(gotX-wantX) > 0.001 || math.Abs(gotY-wantY) > 0.001 {
			t.Fatalf("got camera %+v at %.3f, %.3f, want %.3f, %.3f", cam, gotX, gotY, wantX, wantY)
		}
	}
	check(x-72, y-36)
	if cam.Zoom != start.Zoom {
		t.Fatalf("drag changed zoom to %f", cam.Zoom)
	}
	// A click recenters its world point, a drag pans in the opposite direction.
	tt.ClickAt(ui.Point{X: 482, Y: 316})
	check(x, y)
	tt.Resize(1180, 780)
	anchor := ui.Point{X: 690, Y: 330}
	tt.SendScroll(anchor, ui.ScrollEvent{DY: -100})
	if z := a.camera.Peek().Zoom; z != 14 {
		t.Fatalf("wheel zoom = %v", z)
	}
	check(2*x+100, 2*y-60)
	tt.Pinch(anchor, 0.5)
	if z := a.camera.Peek().Zoom; z != 13 {
		t.Fatalf("pinch zoom = %v", z)
	}
	check(x, y)
	tt.Scroll(anchor, 0, 100)
	if z := a.camera.Peek().Zoom; z != 12.5 {
		t.Fatalf("precise trackpad zoom = %v", z)
	}
}

func TestWindowShortcutsAndLocaleRemount(t *testing.T) {
	a, tt := mapTester(t)
	tt.SetLocale("en")
	tt.Key(ui.Cmd, ui.KeyBackslash)
	if !a.collapsed.Peek() || a.searchInput != nil || !tt.HasExactText(locales.ExpandLabel()) {
		t.Fatal("panel did not collapse", tt.Texts())
	}
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	tt.Type("19121")
	if a.collapsed.Peek() || !tt.Focused(locales.SearchPlaceholder()) || a.searchQuery.Peek() != "19121" {
		t.Fatal("search did not receive keyboard focus after expanding", tt.Texts())
	}
	before := locales.AddressLookup()
	tt.SetLocale("zh-Hans")
	if locales.AddressLookup() == before || !tt.HasExactText(locales.AddressLookup()) || tt.HasExactText(before) || a.searchQuery.Peek() != "19121" {
		t.Fatal("language change lost draft or left stale text", tt.Texts())
	}
	clickMapControl(t, tt, locales.BillingOpen())
	tt.Key(ui.Cmd, ui.KeyBackslash)
	if a.collapsed.Peek() || a.addressDialog.Peek() == nil {
		t.Fatal("window shortcut affected the panel behind a modal")
	}
	tt.Key(0, ui.KeyEscape)
	if a.addressDialog.Peek() != nil {
		t.Fatal("dialog did not dismiss")
	}
}

func TestClosedWindowDoesNotDeliverUpdatesToReopenedWindow(t *testing.T) {
	first := make(pendingUpdates, 2)
	a := newTestApp(t, first, maps.Options{})
	a.runSearch("1, 2")
	lateSearch := first.next(t)
	a.post(func() { a.setDevices([]device.Device{{UDID: "old"}}) })
	lateScan := first.next(t)
	a.addressCache = &cachedAddress{}
	a.layerMenuOpen.Set(true)
	a.detachWindow(first)
	second := make(pendingUpdates, 1)
	a.attachWindow(second)
	a.runSearch("3, 4")
	second.next(t)()
	a.setDevices([]device.Device{{UDID: "new"}})
	a.detachWindow(first) // late native close notification
	lateScan()
	lateSearch()
	cam := a.camera.Peek()
	if a.win != second || a.selectedUDID.Peek() != "new" || cam.Lat != 3 || cam.Lng != 4 || a.addressCache != nil || a.layerMenuOpen.Peek() {
		t.Fatalf("stale window event survived reopening, camera=%+v device=%q", cam, a.selectedUDID.Peek())
	}
}

func TestDeviceSelectionTracksLiveScanAndStatus(t *testing.T) {
	a, tt := mapTester(t)
	one := device.Device{UDID: "one", Name: "Test One", Transport: "usb", OSVersion: "27"}
	two := device.Device{UDID: "two", Name: "Test Two", Transport: "wifi", OSVersion: "26"}
	a.setDevices([]device.Device{one, two})
	tt.Frame()
	clickMapControl(t, tt, deviceLabel(one))
	clickMapControl(t, tt, deviceLabel(two))
	if a.selectedUDID.Peek() != two.UDID || !tt.HasExactText("Wi-Fi") {
		t.Fatalf("menu did not select Wi-Fi device: %v", tt.Texts())
	}
	a.setDevices([]device.Device{one, two})
	a.state.Set(device.State{Active: true, Method: "devicectl", Label: "Testing", Latitude: 48, Longitude: 2, Logs: []string{"changed"}})
	tt.Frame()
	if a.selectedUDID.Peek() != two.UDID || !tt.HasExactText(locales.StatusLockedPrefix("Testing")) || !tt.HasExactText(locales.MethodXcode()) {
		t.Fatalf("live status or selection did not update: %v", tt.Texts())
	}
	clickMapControl(t, tt, locales.LogsTitle())
	if !tt.HasExactText("changed") {
		t.Fatal("new log entry missing", tt.Texts())
	}
	a.setDevices([]device.Device{one})
	tt.Frame()
	if a.selectedUDID.Peek() != one.UDID || !tt.HasExactText("USB") {
		t.Fatalf("did not fall back to remaining device: %v", tt.Texts())
	}
	a.setDevices(nil)
	tt.Frame()
	if a.selectedUDID.Peek() != "" || !tt.HasExactText(locales.Offline()) {
		t.Fatalf("stale device after disconnect: %v", tt.Texts())
	}
}

func TestFavoritesSurvivePanelRemountAndDoNotTeleportOnEdit(t *testing.T) {
	a, tt := mapTester(t)
	tt.Resize(1180, 780)
	clickMapControl(t, tt, locales.CityTokyo())
	selected := a.camera.Peek()
	if selected.Lat != 35.6585805 || selected.Lng != 139.7454329 {
		t.Fatalf("preset failed: %+v", selected)
	}
	clickMapControl(t, tt, locales.BtnAddFav())
	tt.Type("Test Tower")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	saved, err := a.favorites.List()
	if err != nil || len(saved) != 1 || saved[0].Name != "Test Tower" || saved[0].Latitude != selected.Lat || saved[0].Longitude != selected.Lng {
		t.Fatalf("unexpected stored places: %+v %v", saved, err)
	}
	clickMapControl(t, tt, locales.CollapsePanel())
	clickMapControl(t, tt, locales.ExpandLabel())
	a.jumpToWGS(35, 10, 13)
	tt.Frame()
	clickMapControl(t, tt, "Test Tower")
	if cam := a.camera.Peek(); cam.Lat != selected.Lat || cam.Lng != selected.Lng || cam.Zoom != 15 {
		t.Fatal("favorite did not recenter", cam)
	}
	a.jumpToWGS(35, 10, 13)
	tt.Frame()
	clickMapControl(t, tt, locales.DeleteFavorite("Test Tower"))
	after, err := a.favorites.List()
	if err != nil || len(after) != 0 || !tt.HasExactText(locales.FavEmpty()) || a.camera.Peek().Lng != 10 || a.svc.GetState().Active {
		t.Fatalf("delete changed the map, device or wrong favorite: %v %v", after, err)
	}
}
