package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo/ui"
	"ios-location-mygo/locales"
)

func TestPostalQueryFormats(t *testing.T) {
	for _, tc := range []struct{ input, code, country string }{
		{"19121", "19121", ""},
		{" us 02108 ", "02108", "US"},
		{"19121-4321", "19121", "US"},
		{"ZIP Code: 02108", "02108", "US"},
		{"邮政编码：中国 １０００００", "100000", "CN"},
		{"100000，cn", "100000", "CN"},
		{"DE 10115", "10115", "DE"},
		{"8000 CH", "8000", "CH"},
		{"uk sw1a1aa", "SW1A 1AA", "GB"},
		{"SW1A 1AA", "SW1A 1AA", "GB"},
		{"k1a0b1", "K1A 0B1", "CA"},
		{"100-0001", "100-0001", "JP"},
		{"Philadelphia, PA 19121", "", ""},
		{"1234 Maud Street, Philadelphia 19121", "", ""},
		{"北京市西城区 100000", "", ""},
		{"35.65, 139.74", "", ""},
		{"51 12", "", ""},
		{"", "", ""},
	} {
		if got := parsePostalQuery(tc.input); got != (postalQuery{tc.code, tc.country}) {
			t.Errorf("%q parsed as %+v, want %q %q", tc.input, got, tc.code, tc.country)
		}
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
			q.Get("postalcode") != "19121" || q.Get("addressdetails") != "1" || r.UserAgent() != mapUserAgent {
			t.Errorf("unexpected lookup %s", r.URL)
		}
		fmt.Fprint(w, postal19121)
	}))
	defer proxy.Close()
	t.Setenv("IOS_LOCATION_NOMINATIM_URL", "http://geocoder.invalid")
	t.Setenv("IOS_LOCATION_PHOTON_URL", "")
	svc := NewSpooferService()
	svc.network.settings.Store(&proxySettings{Mode: proxyManual, Address: proxy.URL})
	q := make(pendingUpdates, 2)
	a := &nativeApp{svc: svc, win: q, wgsLat: 34, wgsLng: -118, zoom: 19}
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Width(296).Children(func() { a.buildSearchSection(c, makePalette(c.Theme())) })
	}, 820, 560)
	clickMapControl(t, tt, locales.SearchPlaceholder())
	tt.Type("19121")
	if a.searchOpen || hits.Load() != 0 {
		t.Fatal("typing must not send a search")
	}
	tt.Key(0, ui.KeyEnter)
	q.next(t)()
	tt.Frame()
	if a.searchErr != nil || hits.Load() != 1 || !tt.HasText(locales.PostalHint()) || !tt.HasText("19121 · La Spezia") ||
		!tt.HasText("IT") || !tt.HasText("US") || len(a.searchResults) != 2 || a.searchResults[0].Name != "19121 · 费城" ||
		a.searchResults[0].Sub != "North Philadelphia · 宾夕法尼亚 · 美国" || a.wgsLat != 34 || a.wgsLng != -118 {
		t.Fatalf("wrong ranking, labels or premature jump: results=%+v view=%v err=%v", a.searchResults, tt.Texts(), a.searchErr)
	}
	clickMapControl(t, tt, "19121 · 费城")
	if a.wgsLat != 39.97958 || a.wgsLng != -75.17267 || a.zoom != 13 || a.searchOpen || a.pendingToast != locales.PostalSelected("19121") || svc.GetState().Active {
		t.Fatalf("selection did not frame just the postal area: %v %v z%v", a.wgsLat, a.wgsLng, a.zoom)
	}
}

func TestPostalBackupsFilterCountryAndFeatureType(t *testing.T) {
	for _, useTiler := range []bool{false, true} {
		t.Run(fmt.Sprintf("valid MapTiler=%t", useTiler), func(t *testing.T) {
			t.Setenv("IOS_LOCATION_NOMINATIM_URL", "")
			t.Setenv("IOS_LOCATION_PHOTON_URL", "")
			n := newMapNetwork()
			key := "dummy-postal-token"
			n.key.Store(&key)
			var hosts []string
			n.client.Transport = mapTransport(func(r *http.Request) (*http.Response, error) {
				hosts = append(hosts, r.URL.Host)
				q := r.URL.Query()
				if strings.Contains(r.URL.String(), "4321") || q.Has("q") {
					t.Error("ZIP+4 extension or unstructured query reached provider")
				}
				switch r.URL.Host {
				case "nominatim.openstreetmap.org":
					if q.Get("postalcode") != "02108" || q.Get("countrycodes") != "us" {
						t.Errorf("primary query %v", q)
					}
					return mapResponse(200, []byte(`[{"type":"postcode","address":{"postcode":"02108","country_code":"de"},"display_name":"02108, Germany","lat":"51","lon":"13"}]`)), nil
				case "api.maptiler.com":
					if r.URL.Path != "/geocoding/02108.json" || q.Get("country") != "us" || q.Get("types") != "postal_code" || q.Get("key") != key {
						t.Error("missing MapTiler country, postal type, code or key")
					}
					kind := "address"
					if useTiler {
						kind = "postal_code"
					}
					return mapResponse(200, []byte(fmt.Sprintf(`{"features":[{"place_type":["%s"],"text":"02108","place_name":"02108, Boston, Massachusetts","center":[-71.06,42.36],"properties":{"country_code":"us"}}]}`, kind))), nil
				case "photon.komoot.io":
					if r.URL.Path != "/structured" || q.Get("postcode") != "02108" || q.Get("countrycode") != "US" || q.Has("key") {
						t.Errorf("wrong Photon request %s", r.URL)
					}
					return mapResponse(200, []byte(`{"features":[
						{"geometry":{"type":"Point","coordinates":[3,4]},"properties":{"name":"shop","postcode":"02108","osm_value":"bakery","countrycode":"US"}},
						{"geometry":{"type":"Point","coordinates":[5,6]},"properties":{"name":"02109","osm_value":"postcode","countrycode":"US"}},
						{"geometry":{"type":"Point","coordinates":[-71.06,42.36]},"properties":{"name":"02108","osm_value":"postcode","type":"other","city":"Boston","state":"Massachusetts","countrycode":"US"}}
					]}`)), nil
				}
				t.Fatal("unexpected provider")
				return nil, nil
			})
			got, err := n.search(t.Context(), "02108-4321", "en")
			wantHosts := []string{"nominatim.openstreetmap.org", "api.maptiler.com"}
			source := "MapTiler"
			if !useTiler {
				wantHosts = append(wantHosts, "photon.komoot.io")
				source = "Photon"
			}
			want := SearchResult{Name: "02108 · Boston", PostalCode: "02108", CountryCode: "US", Source: source, Sub: "Massachusetts", Latitude: 42.36, Longitude: -71.06}
			if err != nil || len(got) != 1 || got[0] != want || !slices.Equal(hosts, wantHosts) {
				t.Fatalf("wrong result or provider order: %+v %v %v", got, err, hosts)
			}
		})
	}
}

func TestPostalSearchRespectsOptOutAndDoesNotGuess(t *testing.T) {
	t.Setenv("IOS_LOCATION_NOMINATIM_URL", "")
	t.Setenv("IOS_LOCATION_PHOTON_URL", "")
	svc := NewSpooferService()
	n := svc.network
	key := "dummy-key"
	n.key.Store(&key)
	n.settings.Store(&proxySettings{Mode: proxyDirect, SingleSearch: true})
	var calls atomic.Int32
	n.client.Transport = mapTransport(func(r *http.Request) (*http.Response, error) {
		calls.Add(1)
		if r.URL.Host != "nominatim.openstreetmap.org" || r.URL.Query().Get("countrycodes") != "cn" || r.URL.Query().Get("postalcode") != "100000" {
			t.Errorf("unexpected query to %s", r.URL.Host)
		}
		return mapResponse(200, []byte(`[{"type":"postcode","address":{"country_code":"kz","postcode":"100000"},"lat":"49.73","lon":"72.67"}]`)), nil
	})
	updates := make(pendingUpdates, 2)
	a := &nativeApp{svc: svc, win: updates, wgsLat: 40, wgsLng: 116, searchQuery: "CN 100000"}
	a.runSearch(a.searchQuery)
	updates.next(t)()
	tt := ui.NewTester(func(c *ui.Context) { a.buildSearchSection(c, makePalette(c.Theme())) }, 820, 560)
	if calls.Load() != 1 || a.searchErr != nil || len(a.searchResults) != 0 || !tt.HasText(locales.PostalEmpty()) || a.wgsLat != 40 || a.wgsLng != 116 {
		t.Fatalf("unmatched country must produce an empty postal result without forwarding: %+v %v", a.searchResults, tt.Texts())
	}
}

func TestStreetAddressWithPostalCodeKeepsFullQuery(t *testing.T) {
	t.Setenv("IOS_LOCATION_NOMINATIM_URL", "https://geocoder.invalid")
	t.Setenv("IOS_LOCATION_PHOTON_URL", "")
	svc := NewSpooferService()
	const query = "123 Main St, Philadelphia, PA 19121"
	svc.network.client.Transport = mapTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Query().Get("q") != query || r.URL.Query().Has("postalcode") || r.URL.Host != "geocoder.invalid" {
			t.Errorf("full address changed: %s", r.URL)
		}
		return mapResponse(200, []byte(`[{"display_name":"123 Main St, Philadelphia, PA, 19121","lat":"39.98","lon":"-75.18"}]`)), nil
	})
	got, err := svc.SearchPlace(t.Context(), query)
	if err != nil || len(got) != 1 || got[0].PostalCode != "" || got[0].Name != "123 Main St" {
		t.Fatalf("address mistaken for postal area: %v, %v", got, err)
	}
}
