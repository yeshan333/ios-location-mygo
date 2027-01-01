package maps

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/yeshan333/ios-location-mygo/internal/testutil"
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

func TestPostalBackupsFilterCountryAndFeatureType(t *testing.T) {
	for _, useTiler := range []bool{false, true} {
		t.Run(fmt.Sprintf("valid MapTiler=%t", useTiler), func(t *testing.T) {
			t.Setenv("IOS_LOCATION_NOMINATIM_URL", "")
			t.Setenv("IOS_LOCATION_PHOTON_URL", "")
			n := NewNetwork(Options{})
			key := "dummy-postal-token"
			n.key.Store(&key)
			var hosts []string
			n.client.Transport = testutil.Transport(func(r *http.Request) (*http.Response, error) {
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
					return testutil.Response(200, []byte(`[{"type":"postcode","address":{"postcode":"02108","country_code":"de"},"display_name":"02108, Germany","lat":"51","lon":"13"}]`)), nil
				case "api.maptiler.com":
					if r.URL.Path != "/geocoding/02108.json" || q.Get("country") != "us" || q.Get("types") != "postal_code" || q.Get("key") != key {
						t.Error("missing MapTiler country, postal type, code or key")
					}
					kind := "address"
					if useTiler {
						kind = "postal_code"
					}
					return testutil.Response(200, []byte(fmt.Sprintf(`{"features":[{"place_type":["%s"],"text":"02108","place_name":"02108, Boston, Massachusetts","center":[-71.06,42.36],"properties":{"country_code":"us"}}]}`, kind))), nil
				case "photon.komoot.io":
					if r.URL.Path != "/structured" || q.Get("postcode") != "02108" || q.Get("countrycode") != "US" || q.Has("key") {
						t.Errorf("wrong Photon request %s", r.URL)
					}
					return testutil.Response(200, []byte(`{"features":[
						{"geometry":{"type":"Point","coordinates":[3,4]},"properties":{"name":"shop","postcode":"02108","osm_value":"bakery","countrycode":"US"}},
						{"geometry":{"type":"Point","coordinates":[5,6]},"properties":{"name":"02109","osm_value":"postcode","countrycode":"US"}},
						{"geometry":{"type":"Point","coordinates":[-71.06,42.36]},"properties":{"name":"02108","osm_value":"postcode","type":"other","city":"Boston","state":"Massachusetts","countrycode":"US"}}
					]}`)), nil
				}
				t.Fatal("unexpected provider")
				return nil, nil
			})
			got, err := n.search(t.Context(), "02108-4321", "en", Camera{})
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

func TestStreetAddressWithPostalCodeKeepsFullQuery(t *testing.T) {
	t.Setenv("IOS_LOCATION_NOMINATIM_URL", "https://geocoder.invalid")
	t.Setenv("IOS_LOCATION_PHOTON_URL", "")
	svc := NewNetwork(Options{})
	const query = "123 Main St, Philadelphia, PA 19121"
	svc.client.Transport = testutil.Transport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Query().Get("q") != query || r.URL.Query().Has("postalcode") || r.URL.Host != "geocoder.invalid" {
			t.Errorf("full address changed: %s", r.URL)
		}
		return testutil.Response(200, []byte(`[{"display_name":"123 Main St, Philadelphia, PA, 19121","lat":"39.98","lon":"-75.18"}]`)), nil
	})
	got, err := svc.SearchPlace(t.Context(), query)
	if err != nil || len(got) != 1 || got[0].PostalCode != "" || got[0].Name != "123 Main St" {
		t.Fatalf("address mistaken for postal area: %v, %v", got, err)
	}
}
