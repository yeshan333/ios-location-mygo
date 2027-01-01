package maps

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yeshan333/ios-location-mygo/internal/testutil"
)

const photonSample = `{"features":[
	{"geometry":{"type":"Point","coordinates":[null,50]},"properties":{"name":"bad null"}},
	{"geometry":{"type":"Point","coordinates":[11,95]},"properties":{"name":"bad bounds"}},
	{"geometry":{"type":"Point","coordinates":[-75.183,39.981]},"properties":{"name":"Clifford Street","street":"Clifford Street","city":"Philadelphia","state":"Pennsylvania"}}
]}`

func TestSearchProviderOrderAndDecoding(t *testing.T) {
	for _, tc := range []struct {
		name           string
		hasKey         bool
		primary        string
		mapTilerStatus int
		wantHosts      []string
		want           SearchResult
	}{
		{"primary hit", true, `[{"display_name":"Street, City","lat":"41","lon":"-75"}]`, 0, []string{"nominatim.openstreetmap.org"}, SearchResult{Name: "Street", Sub: "City", Source: "Nominatim", Latitude: 41, Longitude: -75}},
		{"no key", false, `[]`, 0, []string{"nominatim.openstreetmap.org", "photon.komoot.io"}, SearchResult{Name: "Clifford Street", Sub: "Philadelphia, Pennsylvania", Source: "Photon", Latitude: 39.981, Longitude: -75.183}},
		{"MapTiler center", true, `[]`, 200, []string{"nominatim.openstreetmap.org", "api.maptiler.com"}, SearchResult{Name: "Clifford St", Sub: "Philadelphia, USA", Source: "MapTiler", Latitude: 39.983, Longitude: -75.187}},
		{"invalid primary and rejected key", true, `null`, 403, []string{"nominatim.openstreetmap.org", "api.maptiler.com", "photon.komoot.io"}, SearchResult{Name: "Clifford Street", Sub: "Philadelphia, Pennsylvania", Source: "Photon", Latitude: 39.981, Longitude: -75.183}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("IOS_LOCATION_NOMINATIM_URL", "")
			t.Setenv("IOS_LOCATION_PHOTON_URL", "")
			n := NewNetwork(Options{})
			const q = "A+B / 费城 & New #1"
			key := "sample-key-only"
			if tc.hasKey {
				n.key.Store(&key)
			}
			var hosts []string
			n.client.Transport = testutil.Transport(func(r *http.Request) (*http.Response, error) {
				hosts = append(hosts, r.URL.Host)
				args := r.URL.Query()
				if args.Get("limit") != "6" || r.UserAgent() != UserAgent("") {
					t.Errorf("request missing limit or app identity: %s", r.URL)
				}
				if r.URL.Host == "api.maptiler.com" {
					if args.Get("key") != key || args.Get("language") != "zh" || r.URL.Path != "/geocoding/"+q+".json" || !strings.Contains(r.URL.EscapedPath(), "%2F") || args.Get("autocomplete") != "false" {
						t.Errorf("bad MapTiler request %s", r.URL)
					}
					return testutil.Response(tc.mapTilerStatus, []byte(`{"features":[{"geometry":{"type":"Polygon","coordinates":[[[0,0],[1,1]]]},"center":[-75.187,39.983],"place_name":"Clifford St, Philadelphia, USA"}]}`)), nil
				}
				if args.Get("q") != q || strings.Contains(r.URL.String(), key) {
					t.Errorf("bad forwarded search: %s", r.URL)
				}
				if r.URL.Host == "photon.komoot.io" {
					return testutil.Response(200, []byte(photonSample)), nil
				}
				return testutil.Response(200, []byte(tc.primary)), nil
			})
			got, err := n.search(t.Context(), q, "zh-Hans", Camera{})
			if err != nil || !slices.Equal(hosts, tc.wantHosts) || len(got) != 1 || got[0] != tc.want {
				t.Fatalf("got %+v, err %v via %v", got, err, hosts)
			}
		})
	}
}

func TestSearchTimeoutFallbackHonorsManualProxy(t *testing.T) {
	var attempts atomic.Int32
	blocked := make(chan struct{})
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts.Add(1)
		switch r.URL.Host {
		case "private.invalid":
			<-r.Context().Done()
			close(blocked)
		case "backup.invalid":
			if r.URL.Path != "/api/" || r.URL.Query().Get("q") != "Clifford St" {
				t.Errorf("wrong fallback request: %s", r.URL)
			}
			w.Write([]byte(photonSample))
		default:
			t.Errorf("unexpected route %v", r.URL)
		}
	}))
	defer proxy.Close()
	t.Setenv("IOS_LOCATION_NOMINATIM_URL", "http://private.invalid")
	t.Setenv("IOS_LOCATION_PHOTON_URL", "http://backup.invalid")
	n := NewNetwork(Options{})
	n.client.Timeout = time.Second
	n.settings.Store(&ProxySettings{Mode: ProxyManual, Address: proxy.URL})
	results, err := n.search(t.Context(), "Clifford St", "en", Camera{})
	if err != nil || len(results) != 1 || results[0].Source != "Photon" || attempts.Load() != 2 {
		t.Fatalf("timed out primary: %+v %v (%d requests)", results, err, attempts.Load())
	}
	select {
	case <-blocked:
	case <-time.After(3 * time.Second):
		t.Fatal("primary still running")
	}
}

func TestApartmentWithUKPostcode(t *testing.T) {
	t.Setenv("IOS_LOCATION_NOMINATIM_URL", "")
	t.Setenv("IOS_LOCATION_PHOTON_URL", "")
	n := NewNetwork(Options{})
	key := "test-key"
	n.key.Store(&key)
	const query = "Willow Apartments, London e10zz"
	var hosts []string
	n.client.Transport = testutil.Transport(func(r *http.Request) (*http.Response, error) {
		hosts = append(hosts, r.URL.Host)
		switch r.URL.Host {
		case "nominatim.openstreetmap.org":
			if r.URL.Query().Get("q") != query || r.URL.Query().Has("postalcode") {
				t.Errorf("lost building name: %v", r.URL)
			}
			return testutil.Response(200, []byte(`[
				{"display_name":"Willow Apartments, South Willow, London, W8 4TR","class":"highway","address":{"postcode":"W8 4TR"},"lat":"51.50","lon":"-0.18"},
				{"display_name":"Willow Apartments, Austin","lat":"30","lon":"-97"}
			]`)), nil
		case "api.maptiler.com":
			return testutil.Response(200, []byte(`{"features":[{"center":[-0.18,51.5],"place_name":"Willow Apartments, London W8 4PY"}]}`)), nil
		case "photon.komoot.io":
			if r.URL.Query().Get("q") != query || r.URL.Path != "/api/" {
				t.Errorf("wrong fallback query: %v", r.URL)
			}
			return testutil.Response(200, []byte(`{"features":[
				{"geometry":{"type":"Point","coordinates":[-0.18,51.5]},"properties":{"name":"Willow Apartments","postcode":"W8 4PY"}},
				{"geometry":{"type":"Point","coordinates":[-0.1000645,51.5000313]},"properties":{"name":"Willow Apartments, East Wing","housenumber":"1","street":"Example Way","city":"London","postcode":"E1 0ZZ"}}
			]}`)), nil
		}
		t.Fatalf("unexpected host %s", r.URL.Host)
		return nil, nil
	})
	got, err := n.SearchPlace(t.Context(), query)
	if err != nil || !slices.Equal(hosts, []string{"nominatim.openstreetmap.org", "api.maptiler.com", "photon.komoot.io"}) ||
		len(got) != 1 || got[0].Source != "Photon" || got[0].PostalCode != "" || got[0].Name != "Willow Apartments, East Wing" ||
		!strings.Contains(got[0].Sub, "1 Example Way") || !strings.Contains(got[0].Sub, "E1 0ZZ") {
		t.Fatalf("got %+v, err %v via %v", got, err, hosts)
	}
}

func TestApartmentFallbackKeepsPrimaryWhenNeeded(t *testing.T) {
	for _, tc := range []struct {
		name, display string
		optOut        bool
		wantCalls     int
	}{
		{"unavailable backup", "The Lakes Apartment Homes, Willow, Tulsa", false, 2},
		{"disabled backup", "The Lakes Apartment Homes, Willow, Tulsa", true, 1},
		{"matching building", "Willow Apartments, East Wing, London", false, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("IOS_LOCATION_NOMINATIM_URL", "")
			t.Setenv("IOS_LOCATION_PHOTON_URL", "")
			n := NewNetwork(Options{})
			n.settings.Store(&ProxySettings{Mode: ProxyAuto, SingleSearch: tc.optOut})
			calls := 0
			n.client.Transport = testutil.Transport(func(r *http.Request) (*http.Response, error) {
				calls++
				if r.URL.Host == "photon.komoot.io" {
					return testutil.Response(503, nil), nil
				}
				return testutil.Response(200, []byte(`[{"display_name":"`+tc.display+`","lat":"51","lon":"0"}]`)), nil
			})
			got, err := n.SearchPlace(t.Context(), "Willow Apartment")
			if err != nil || len(got) != 1 || got[0].Source != "Nominatim" || calls != tc.wantCalls ||
				PartialMatch("Willow Apartment", got) != strings.HasPrefix(tc.display, "The Lakes") {
				t.Fatalf("got %+v, err %v after %d calls", got, err, calls)
			}
		})
	}
}

func TestApartmentNamesakesOutsideMapArea(t *testing.T) {
	t.Setenv("IOS_LOCATION_NOMINATIM_URL", "")
	t.Setenv("IOS_LOCATION_PHOTON_URL", "")
	for _, tc := range []struct {
		query, source string
		zoom          float64
	}{
		{"Willow Apartments", "Photon", 13},
		{"Willow Apartments, Austin", "Nominatim", 13},
		{"Willow Apartments", "Nominatim", 4},
	} {
		n := NewNetwork(Options{})
		n.client.Transport = testutil.Transport(func(r *http.Request) (*http.Response, error) {
			if r.URL.Host == "nominatim.openstreetmap.org" {
				return testutil.Response(200, []byte(`[
					{"display_name":"Willow Apartments, Austin","lat":"30","lon":"-97"},
					{"display_name":"Willow Apartments, London","class":"highway","lat":"51.504","lon":"-0.18"}
				]`)), nil
			}
			if tc.source != "Photon" || r.URL.Host != "photon.komoot.io" {
				t.Errorf("unexpected fallback for %+v: %s", tc, r.URL)
			}
			return testutil.Response(200, []byte(`{"features":[{"geometry":{"type":"Point","coordinates":[-0.10,51.50]},"properties":{"name":"Willow Apartments, East Wing","city":"London","postcode":"E1 0ZZ"}}]}`)), nil
		})
		got, err := n.SearchPlaceNear(t.Context(), tc.query, Camera{Lat: 51.51, Lng: -0.10, Zoom: tc.zoom})
		if err != nil || len(got) != 1 || got[0].Source != tc.source || got[0].road {
			t.Fatalf("%+v: got %+v, err %v", tc, got, err)
		}
	}
}

func TestBackupSearchPrivacyAndCancellation(t *testing.T) {
	for _, scenario := range []string{"private geocoder", "opt out", "cancel", "invalid proxy", "coordinates"} {
		t.Run(scenario, func(t *testing.T) {
			t.Setenv("IOS_LOCATION_PHOTON_URL", "")
			t.Setenv("IOS_LOCATION_NOMINATIM_URL", "")
			if scenario == "private geocoder" {
				t.Setenv("IOS_LOCATION_NOMINATIM_URL", "https://private.invalid")
			}
			s := NewNetwork(Options{})
			n := s
			n.Load(t.TempDir())
			key := "mock-test-key"
			n.key.Store(&key)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			hits := 0
			n.client.Transport = testutil.Transport(func(r *http.Request) (*http.Response, error) {
				hits++
				if !strings.HasPrefix(r.URL.String(), n.baseURL+"/search?") {
					t.Errorf("unexpected fallback %s", r.URL)
				}
				if scenario == "cancel" {
					cancel()
					return nil, context.Canceled
				}
				return testutil.Response(200, []byte("[]")), nil
			})
			q := "place"
			var wantErr error
			wantHits := 1
			switch scenario {
			case "opt out":
				if err := n.SaveProxy(ProxySettings{Mode: ProxyAuto, SingleSearch: true}); err != nil {
					t.Fatal(err)
				}
				reloaded := NewNetwork(Options{})
				reloaded.Load(filepath.Dir(n.path))
				if !reloaded.settings.Load().SingleSearch {
					t.Fatal("opt-out lost on restart")
				}
				data, err := os.ReadFile(n.path)
				if err != nil || strings.Contains(string(data), key) {
					t.Fatal("settings failed or exposed key")
				}
			case "cancel":
				wantErr = context.Canceled
			case "invalid proxy":
				n.settings.Store(&ProxySettings{})
				wantHits = 0
				wantErr = ErrInvalidProxy
			case "coordinates":
				q = "35.7, 139.1"
				wantHits = 0
			}
			results, err := s.SearchPlace(ctx, q)
			if !errors.Is(err, wantErr) || hits != wantHits || (scenario == "coordinates" && (len(results) != 1 || !results[0].Direct)) {
				t.Fatalf("got %+v err %v hits %d", results, err, hits)
			}
		})
	}
}

func TestMapTilerRequestsDoNotExposeKeyOnFailure(t *testing.T) {
	n := NewNetwork(Options{})
	key := "dummy-redaction-key"
	n.key.Store(&key)
	n.client.Transport = testutil.Transport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "api.maptiler.com" || r.URL.Query().Get("key") != key {
			t.Error("missing test key")
		}
		return nil, errors.New("offline")
	})
	_, lookupErr := n.searchGeoJSON(t.Context(), mapTilerAPI+"/geocoding/test.json?key="+key, "MapTiler", postalQuery{})
	_, tileErr := n.loadTile(t.Context(), t.TempDir(), tileKey{layer: LayerMapTiler, z: 5, x: 10, y: 10})
	for _, err := range []error{lookupErr, tileErr} {
		if err == nil || strings.Contains(err.Error(), key) || strings.Contains(ErrorText(err), key) {
			t.Fatal("raw URL escaped network layer")
		}
	}
}
