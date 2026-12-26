package main

import (
	"errors"
	"math"
	"net/http"
	"slices"
	"strings"
	"testing"
)

const (
	roadOnly      = `{"lat":"39.95258","lon":"-75.16521","address":{"road":"North 15th Street","city":"Philadelphia","state":"Pennsylvania","postcode":"19110","country":"United States","country_code":"us"}}`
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
			n := newMapNetwork()
			key := "example-only"
			if tc.tiler != "" {
				n.key.Store(&key)
			}
			var hosts []string
			n.client.Transport = mapTransport(func(r *http.Request) (*http.Response, error) {
				hosts = append(hosts, r.URL.Host)
				q := r.URL.Query()
				if r.URL.Host == "api.maptiler.com" {
					if r.URL.Path != "/geocoding/-73.972970,40.763830.json" || q.Get("key") != key || q.Get("types") != "address" || q.Get("limit") != "1" || q.Get("language") != "en" {
						t.Errorf("unexpected MapTiler reverse request %s", r.URL)
					}
					return mapResponse(200, []byte(tc.tiler)), nil
				}
				if r.URL.Path != "/reverse" || q.Get("lat") != "40.763830" || q.Get("lon") != "-73.972970" || strings.Contains(r.URL.String(), key) {
					t.Errorf("unexpected reverse request %s", r.URL)
				}
				if r.URL.Host == "photon.komoot.io" {
					if q.Get("radius") != "0.1" || q.Get("limit") != "1" || q.Get("lang") != "en" {
						t.Errorf("unexpected Photon query %s", r.URL)
					}
					return mapResponse(200, []byte(photonReverse)), nil
				}
				return mapResponse(503, nil), nil
			})
			got, err := n.reverse(t.Context(), addressPoint{40.763830, -73.972970})
			if err != nil || !slices.Equal(hosts, tc.hosts) || got.source != tc.want || !got.hasNumber || got.meters != 1 || got.full() != "767 5th Avenue\nNew York, NY 10153\nUnited States" {
				t.Fatalf("unexpected result %+v via %v, %v", got, hosts, err)
			}
		})
	}
}

func TestReverseIncompleteResultsAndLocalFormat(t *testing.T) {
	t.Setenv("IOS_LOCATION_NOMINATIM_URL", "")
	t.Setenv("IOS_LOCATION_PHOTON_URL", "")
	for _, tc := range []struct {
		name                 string
		point                addressPoint
		language, body, full string
		numbered             bool
	}{
		{"street without a building", addressPoint{39.952583, -75.165222}, "en", roadOnly, "North 15th Street\nPhiladelphia, PA 19110\nUnited States", false},
		{"village without a road", addressPoint{48.4, 2.1}, "en", `{"lat":"48.4","lon":"2.1","address":{"house_number":"12","village":"Sample","postcode":"01234","country":"France","country_code":"fr"}}`, "Sample 01234\nFrance", false},
		{"China WGS coordinates", addressPoint{39.91, 116.4}, "zh", `{"lat":"39.91","lon":"116.4","address":{"house_number":"10号","road":"示例路","city":"北京市","postcode":"100000","country":"中国","country_code":"cn"}}`, "中国 北京市\n示例路10号\n100000", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			n := newMapNetwork()
			n.client.Transport = mapTransport(func(r *http.Request) (*http.Response, error) {
				q := r.URL.Query()
				if r.URL.Host != "nominatim.openstreetmap.org" || q.Get("accept-language") != tc.language {
					t.Errorf("address parts should come from one result: %s", r.URL)
				}
				if tc.language == "zh" && (q.Get("lat") != "39.910000" || q.Get("lon") != "116.400000") {
					t.Error("map display offset applied to WGS position")
				}
				return mapResponse(200, []byte(tc.body)), nil
			})
			got, err := n.reverse(t.Context(), tc.point)
			if err != nil || got.full() != tc.full || got.hasNumber != tc.numbered || got.source != "Nominatim" {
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
		{"opt out", "", "", 404, errNoAddress},
		{"no nearby object", "", `{"error":"Unable to geocode"}`, 200, errNoAddress},
		{"missing coordinates", "", `{"address":{"road":"Main Street"}}`, 200, errBadResponse},
		{"invalid coordinates", "", `{"lat":"NaN","lon":"1","address":{"road":"Main Street"}}`, 200, errBadResponse},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("IOS_LOCATION_NOMINATIM_URL", tc.primary)
			n := newMapNetwork()
			key := "unused-backup"
			n.key.Store(&key)
			n.settings.Store(&proxySettings{Mode: proxyDirect, SingleSearch: tc.primary == ""})
			calls := 0
			n.client.Transport = mapTransport(func(r *http.Request) (*http.Response, error) {
				calls++
				if !strings.HasPrefix(r.URL.String(), n.baseURL+"/reverse?") || r.URL.Query().Has("key") {
					t.Errorf("disclosed query outside selected service %s", r.URL)
				}
				return mapResponse(tc.status, []byte(tc.body)), nil
			})
			if _, err := n.reverse(t.Context(), addressPoint{math.Inf(1), 0}); !errors.Is(err, errBadResponse) || calls != 0 {
				t.Fatal("invalid input made a request")
			}
			got, err := n.reverse(t.Context(), addressPoint{35, -118})
			if !errors.Is(err, tc.want) || got != (mapAddress{}) || calls != 1 {
				t.Fatalf("unexpected result %+v or %d calls: %v", got, calls, err)
			}
		})
	}
}
