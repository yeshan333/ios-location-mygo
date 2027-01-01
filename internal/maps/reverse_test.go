package maps

import (
	"errors"
	"math"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/yeshan333/ios-location-mygo/internal/geo"
	"github.com/yeshan333/ios-location-mygo/internal/testutil"
)

const (
	tilerReverse  = `{"features":[{"place_type":["address"],"center":[-73.9729641,40.7638426],"text":"767 5th Avenue","address":"767","context":[{"id":"municipality.1","text":"New York"},{"id":"region.1","text":"New York"},{"id":"postal_code.1","text":"10153"},{"id":"country.1","text":"United States"}],"properties":{"country_code":"us"}}]}`
	photonReverse = `{"features":[{"geometry":{"type":"Point","coordinates":[-73.9729641,40.7638426]},"properties":{"name":"Apple Fifth Avenue","street":"5th Avenue","housenumber":"767","city":"New York","state":"New York","postcode":"10153","country":"United States","countrycode":"US"}}]}`
)

func TestReverseGeocodingFallback(t *testing.T) {
	t.Setenv("IOS_LOCATION_NOMINATIM_URL", "")
	t.Setenv("IOS_LOCATION_PHOTON_URL", "")
	for _, tc := range []struct {
		name  string
		tiler string
		want  string
		hosts []string
	}{
		{"configured key", tilerReverse, "MapTiler", []string{"nominatim.openstreetmap.org", "api.maptiler.com"}},
		{"no key", "", "Photon", []string{"nominatim.openstreetmap.org", "photon.komoot.io"}},
		{"unusable coordinates", `{"features":[{"place_type":["address"],"center":[null,40],"text":"Invalid","address":"9"}]}`, "Photon", []string{"nominatim.openstreetmap.org", "api.maptiler.com", "photon.komoot.io"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			n := NewNetwork(Options{})
			key := "example-only"
			if tc.tiler != "" {
				n.key.Store(&key)
			}
			var hosts []string
			n.client.Transport = testutil.Transport(func(r *http.Request) (*http.Response, error) {
				hosts = append(hosts, r.URL.Host)
				q := r.URL.Query()
				if r.URL.Host == "api.maptiler.com" {
					if r.URL.Path != "/geocoding/-73.972970,40.763830.json" || q.Get("key") != key || q.Get("types") != "address" || q.Get("limit") != "1" || q.Get("language") != "en" {
						t.Errorf("unexpected MapTiler reverse request %s", r.URL)
					}
					return testutil.Response(200, []byte(tc.tiler)), nil
				}
				if r.URL.Path != "/reverse" || q.Get("lat") != "40.763830" || q.Get("lon") != "-73.972970" || strings.Contains(r.URL.String(), key) {
					t.Errorf("unexpected reverse request %s", r.URL)
				}
				if r.URL.Host == "photon.komoot.io" {
					if q.Get("radius") != "0.1" || q.Get("limit") != "1" || q.Get("lang") != "en" {
						t.Errorf("unexpected Photon query %s", r.URL)
					}
					return testutil.Response(200, []byte(photonReverse)), nil
				}
				return testutil.Response(503, nil), nil
			})
			got, err := n.Reverse(t.Context(), geo.Point{Lat: 40.763830, Lng: -73.972970})
			if err != nil || !slices.Equal(hosts, tc.hosts) || got.Source != tc.want || !got.HasNumber || got.Meters != 1 || got.Full() != "767 5th Avenue\nNew York, NY 10153\nUnited States" {
				t.Fatalf("unexpected result %+v via %v, %v", got, hosts, err)
			}
		})
	}
}

func TestPhotonBuildingNameOnSecondLine(t *testing.T) {
	n := NewNetwork(Options{Transport: testutil.Transport(func(r *http.Request) (*http.Response, error) {
		return testutil.Response(200, []byte(`{"features":[{"geometry":{"type":"Point","coordinates":[0,51]},"properties":{"osm_key":"building","name":"Tower A","housenumber":"12","street":"Main Street"}}]}`)), nil
	})})
	got, err := n.reverseGeoJSON(t.Context(), geo.Point{Lat: 51}, "https://local.invalid/reverse", "Photon")
	if err != nil || len(got) != 1 || got[0].Full() != "12 Main Street\nTower A" {
		t.Fatalf("unexpected Photon address %+v, %v", got, err)
	}
}

func TestReverseIncompleteResultsAndLocalFormat(t *testing.T) {
	t.Setenv("IOS_LOCATION_NOMINATIM_URL", "")
	t.Setenv("IOS_LOCATION_PHOTON_URL", "")
	for _, tc := range []struct {
		name                 string
		point                geo.Point
		language, body, full string
		numbered             bool
	}{
		{"street without a building", geo.Point{Lat: 39.952583, Lng: -75.165222}, "en", testutil.RoadOnly, "North 15th Street\nPhiladelphia, PA 19110\nUnited States", false},
		{"named building", geo.Point{Lat: 51, Lng: 0}, "en", `{"lat":"51","lon":"0","category":"building","name":"Tower A","address":{"house_number":"12","road":"Main Street"}}`, "12 Main Street\nTower A", true},
		{"shop name is not a building", geo.Point{Lat: 51, Lng: 0}, "en", `{"lat":"51","lon":"0","category":"shop","name":"Bakery","address":{"house_number":"12","road":"Main Street"}}`, "12 Main Street", true},
		{"duplicate building label", geo.Point{Lat: 51, Lng: 0}, "en", `{"lat":"51","lon":"0","address":{"building":" 12 MAIN  STREET ","house_number":"12","road":"Main Street"}}`, "12 Main Street", true},
		{"village without a road", geo.Point{Lat: 48.4, Lng: 2.1}, "en", `{"lat":"48.4","lon":"2.1","address":{"house_number":"12","village":"Sample","postcode":"01234","country":"France","country_code":"fr"}}`, "Sample 01234\nFrance", false},
		{"China WGS coordinates", geo.Point{Lat: 39.91, Lng: 116.4}, "zh", `{"lat":"39.91","lon":"116.4","address":{"house_number":"10号","road":"示例路","city":"北京市","postcode":"100000","country":"中国","country_code":"cn"}}`, "中国 北京市\n示例路10号\n100000", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			n := NewNetwork(Options{})
			n.client.Transport = testutil.Transport(func(r *http.Request) (*http.Response, error) {
				q := r.URL.Query()
				if r.URL.Host != "nominatim.openstreetmap.org" || q.Get("accept-language") != tc.language {
					t.Errorf("address parts should come from one result: %s", r.URL)
				}
				if tc.language == "zh" && (q.Get("lat") != "39.910000" || q.Get("lon") != "116.400000") {
					t.Error("map display offset applied to WGS position")
				}
				return testutil.Response(200, []byte(tc.body)), nil
			})
			got, err := n.Reverse(t.Context(), tc.point)
			if err != nil || got.Full() != tc.full || got.HasNumber != tc.numbered || got.Source != "Nominatim" {
				t.Fatalf("unexpected address %+v, %v", got, err)
			}
		})
	}
}

func TestReversePrivacyAndInvalidData(t *testing.T) {
	t.Setenv("IOS_LOCATION_PHOTON_URL", "")
	for _, tc := range []struct {
		name, primary, body string
		status              int
		want                error
	}{
		{"custom geocoder", "https://local.invalid", "", 503, serviceStatus(503)},
		{"opt out", "", "", 404, ErrNoAddress},
		{"no nearby object", "", `{"error":"Unable to geocode"}`, 200, ErrNoAddress},
		{"missing coordinates", "", `{"address":{"road":"Main Street"}}`, 200, errBadResponse},
		{"invalid coordinates", "", `{"lat":"NaN","lon":"1","address":{"road":"Main Street"}}`, 200, errBadResponse},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("IOS_LOCATION_NOMINATIM_URL", tc.primary)
			n := NewNetwork(Options{})
			key := "unused-backup"
			n.key.Store(&key)
			n.settings.Store(&ProxySettings{Mode: ProxyDirect, SingleSearch: tc.primary == ""})
			calls := 0
			n.client.Transport = testutil.Transport(func(r *http.Request) (*http.Response, error) {
				calls++
				if !strings.HasPrefix(r.URL.String(), n.baseURL+"/reverse?") || r.URL.Query().Has("key") {
					t.Errorf("disclosed query outside selected service %s", r.URL)
				}
				return testutil.Response(tc.status, []byte(tc.body)), nil
			})
			if _, err := n.Reverse(t.Context(), geo.Point{Lat: math.Inf(1), Lng: 0}); !errors.Is(err, errBadResponse) || calls != 0 {
				t.Fatal("invalid input made a request")
			}
			got, err := n.Reverse(t.Context(), geo.Point{Lat: 35, Lng: -118})
			if !errors.Is(err, tc.want) || got != (Address{}) || calls != 1 {
				t.Fatalf("unexpected result %+v or %d calls: %v", got, calls, err)
			}
		})
	}
}
