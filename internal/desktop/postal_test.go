package desktop

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/yeshan333/ios-location-mygo/internal/locales"
	"github.com/yeshan333/ios-location-mygo/internal/maps"
	"github.com/yeshan333/ios-location-mygo/internal/testutil"
)

func TestApartmentSearchRanksNearbyBuildingBeforeTruncation(t *testing.T) {
	t.Setenv("IOS_LOCATION_NOMINATIM_URL", "")
	t.Setenv("IOS_LOCATION_PHOTON_URL", "")
	const query = "Willow Apartment"
	tr := testutil.Transport(func(r *http.Request) (*http.Response, error) {
		args := r.URL.Query()
		if args.Get("q") != query || args.Has("lat") || args.Has("lon") || args.Has("viewbox") {
			t.Errorf("unexpected search parameters: %v", args)
		}
		if r.URL.Host == "nominatim.openstreetmap.org" {
			return testutil.Response(200, []byte(`[{"display_name":"The Lakes Apartment Homes, Willow, Tulsa","lat":"36","lon":"-95"}]`)), nil
		}
		if r.URL.Host != "photon.komoot.io" || args.Get("limit") != "16" {
			t.Errorf("expected a larger set of Photon candidates: %v", r.URL)
		}
		var candidates []string
		for i := 0; i < 6; i++ {
			candidates = append(candidates, fmt.Sprintf(`{"geometry":{"type":"Point","coordinates":[-97,%d]},"properties":{"name":"Willow Apartments","housenumber":"1","street":"Main Street","city":"City %d"}}`, 30+i, i))
		}
		candidates = append(candidates, `{"geometry":{"type":"Point","coordinates":[-0.1000645,51.5000313]},"properties":{"name":"Willow Apartments, East Wing","housenumber":"1","street":"Example Way","city":"London","postcode":"E1 0ZZ"}}`)
		return testutil.Response(200, []byte(`{"features":[`+strings.Join(candidates, ",")+`]}`)), nil
	})
	updates := make(pendingUpdates, 2)
	a := newTestApp(t, updates, maps.Options{Transport: tr})
	a.camera.Set(maps.Camera{Lat: 51.51, Lng: -0.10, Zoom: 13})
	tt := searchTester(t, a)
	clickMapControl(t, tt, locales.SearchPlaceholder())
	tt.Type(query)
	tt.Key(0, ui.KeyEnter)
	updates.next(t)()
	tt.Frame()
	st := a.search.Peek()
	if st.err != nil || len(st.results) != 6 || st.results[0].Name != "Willow Apartments, East Wing" ||
		!tt.HasText("Photon") || !tt.HasText("E1 0ZZ") || tt.HasText(locales.PostalHint()) || a.camera.Peek().Lat != 51.51 {
		t.Fatalf("unexpected results: %+v, screen: %v", st, tt.Texts())
	}
	clickMapControl(t, tt, st.results[0].Name)
	if cam := a.camera.Peek(); cam.Lat != 51.5000313 || cam.Lng != -0.1000645 || cam.Zoom != 15 || a.svc.GetState().Active {
		t.Fatalf("wrong building selection: %+v", cam)
	}
}

const postal19121 = `[
	{"display_name":"19121, La Spezia, Liguria, Italy","type":"postcode","address":{"postcode":"19121","country_code":"it"},"lat":"44.106","lon":"9.837"},
	{"display_name":"19121, North Philadelphia, 费城;費城, 宾夕法尼亚, 美国","type":"postcode","address":{"city":"费城;費城","postcode":"19121","country_code":"us"},"lat":"39.97958","lon":"-75.17267"},
	{"display_name":"1912, Philadelphia","type":"postcode","address":{"postcode":"1912","country_code":"us"},"lat":"41","lon":"-76"},
	{"display_name":"Cafe, Philadelphia, 19121","type":"cafe","address":{"postcode":"19121","country_code":"us"},"lat":"41","lon":"-76"}
]`

func TestPostalSearchThroughProxyAndMapSelection(t *testing.T) {
	var hits atomic.Int32
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		q := r.URL.Query()
		if r.URL.Host != "geocoder.invalid" || r.URL.Path != "/search" || q.Has("q") || q.Has("countrycodes") ||
			q.Get("postalcode") != "19121" || q.Get("addressdetails") != "1" || r.UserAgent() != maps.UserAgent("") {
			t.Errorf("unexpected lookup %s", r.URL)
		}
		fmt.Fprint(w, postal19121)
	}))
	defer proxy.Close()
	t.Setenv("IOS_LOCATION_NOMINATIM_URL", "http://geocoder.invalid")
	t.Setenv("IOS_LOCATION_PHOTON_URL", "")
	q := make(pendingUpdates, 2)
	a := newTestApp(t, q, maps.Options{})
	saveProxy(t, a.network, maps.ProxySettings{Mode: maps.ProxyManual, Address: proxy.URL})
	a.camera.Set(maps.Camera{Lat: 34, Lng: -118, Zoom: 19})
	tt := searchTester(t, a)
	clickMapControl(t, tt, locales.SearchPlaceholder())
	tt.Type("19121")
	if a.search.Peek() != nil || hits.Load() != 0 {
		t.Fatal("typing must not send a search")
	}
	tt.Key(0, ui.KeyEnter)
	q.next(t)()
	tt.Frame()
	if a.search.Peek().err != nil || hits.Load() != 1 || !tt.HasText(locales.PostalHint()) || !tt.HasText("19121 · La Spezia") ||
		!tt.HasText("IT") || !tt.HasText("US") || len(a.search.Peek().results) != 2 || a.search.Peek().results[0].Name != "19121 · 费城" ||
		a.search.Peek().results[0].Sub != "North Philadelphia · 宾夕法尼亚 · 美国" || a.camera.Peek().Lat != 34 || a.camera.Peek().Lng != -118 {
		t.Fatalf("wrong ranking, labels or premature jump: results=%+v view=%v err=%v", a.search.Peek().results, tt.Texts(), a.search.Peek().err)
	}
	clickMapControl(t, tt, "19121 · 费城")
	if a.camera.Peek().Lat != 39.97958 || a.camera.Peek().Lng != -75.17267 || a.camera.Peek().Zoom != 13 || a.search.Peek() != nil || !tt.HasExactText(locales.PostalSelected("19121")) || a.svc.GetState().Active {
		t.Fatalf("selection did not frame just the postal area: %v %v z%v", a.camera.Peek().Lat, a.camera.Peek().Lng, a.camera.Peek().Zoom)
	}
}

func TestPostalSearchRespectsOptOutAndDoesNotGuess(t *testing.T) {
	t.Setenv("IOS_LOCATION_NOMINATIM_URL", "")
	t.Setenv("IOS_LOCATION_PHOTON_URL", "")
	var calls atomic.Int32
	tr := testutil.Transport(func(r *http.Request) (*http.Response, error) {
		calls.Add(1)
		if r.URL.Host != "nominatim.openstreetmap.org" || r.URL.Query().Get("countrycodes") != "cn" || r.URL.Query().Get("postalcode") != "100000" {
			t.Errorf("unexpected query to %s", r.URL.Host)
		}
		return testutil.Response(200, []byte(`[{"type":"postcode","address":{"country_code":"kz","postcode":"100000"},"lat":"49.73","lon":"72.67"}]`)), nil
	})
	updates := make(pendingUpdates, 2)
	a := newTestApp(t, updates, maps.Options{Transport: tr})
	if err := a.network.SaveMapKey("dummy-key", false); err != nil {
		t.Fatal(err)
	}
	saveProxy(t, a.network, maps.ProxySettings{Mode: maps.ProxyDirect, SingleSearch: true})
	a.camera.Set(maps.Camera{Lat: 40, Lng: 116})
	a.searchQuery.Set("CN 100000")
	a.runSearch(a.searchQuery.Peek())
	updates.next(t)()
	tt := searchTester(t, a)
	if calls.Load() != 1 || a.search.Peek().err != nil || len(a.search.Peek().results) != 0 || !tt.HasText(locales.PostalEmpty()) || a.camera.Peek().Lat != 40 || a.camera.Peek().Lng != 116 {
		t.Fatalf("unmatched country must produce an empty postal result without forwarding: %+v %v", a.search.Peek().results, tt.Texts())
	}
}
