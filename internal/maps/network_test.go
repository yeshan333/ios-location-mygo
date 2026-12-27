package maps

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestManualProxyValidation(t *testing.T) {
	for input, want := range map[string]string{
		" 127.0.0.1:7890 ":        "http://127.0.0.1:7890",
		"https://localhost:8443/": "https://localhost:8443",
		"socks5://[::1]:1080":     "socks5://[::1]:1080",
		"socks5h://proxy:1080":    "socks5h://proxy:1080",
	} {
		got, err := (ProxySettings{Mode: ProxyManual, Address: input}).normalized()
		if err != nil || got.Address != want {
			t.Errorf("%q normalized to %q, %v; want %q", input, got.Address, err, want)
		}
	}
	for _, input := range []string{
		"", ":1234", "localhost", "localhost:0", "localhost:65536", "localhost:port",
		"http://host:8080/path", "host:80?key=value", "host:80#fragment",
		"ftp://localhost:21", "http://user:password@localhost:3128", "http://bad host:123",
	} {
		_, err := (ProxySettings{Mode: ProxyManual, Address: input}).normalized()
		if !errors.Is(err, ErrInvalidProxy) {
			t.Errorf("unexpected validation result for %q: %v", input, err)
		}
	}
}

func TestSearchUsesSavedProxyAndSwitchesToDirect(t *testing.T) {
	var originHits, proxyHits atomic.Int32
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		originHits.Add(1)
		fmt.Fprint(w, "[]")
	}))
	defer origin.Close()
	t.Setenv("IOS_LOCATION_NOMINATIM_URL", origin.URL)
	t.Setenv("MYGO_LOCALE", "zh-Hans")
	const query = "洛杉矶 & A+B"
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proxyHits.Add(1)
		q := r.URL.Query()
		if !r.URL.IsAbs() || r.URL.Host != origin.Listener.Addr().String() ||
			r.URL.Path != "/search" || q.Get("q") != query || q.Get("limit") != "6" ||
			q.Get("accept-language") != "zh-CN,en" || !strings.Contains(r.UserAgent(), "iOS-Location-MyGo/") {
			t.Errorf("unexpected proxy request: %v, %s", r.URL, r.UserAgent())
		}
		fmt.Fprint(w, `[{"display_name":"Los Angeles, California, USA","lat":"34.05","lon":"-118.24"}]`)
	}))
	defer proxy.Close()

	dir := t.TempDir()
	first := NewNetwork(Options{})
	first.Load(dir)
	if first.settings.Load().Mode != ProxyAuto {
		t.Fatal("a new installation must follow the system proxy")
	}
	if err := first.SaveProxy(ProxySettings{Mode: ProxyManual, Address: proxy.URL}); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(dir, "proxy.json"))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("unexpected private settings file: %v, %v", info, err)
	}

	svc := NewNetwork(Options{})
	client := svc.client // Tile workers also keep this pointer across saves.
	svc.Load(dir)
	results, err := svc.SearchPlace(t.Context(), "  "+query+" ")
	if err != nil || len(results) != 1 || results[0].Name != "Los Angeles" ||
		results[0].Sub != "California, USA" || results[0].Latitude != 34.05 || results[0].Longitude != -118.24 {
		t.Fatalf("search through restored proxy: %+v, %v", results, err)
	}
	if proxyHits.Load() != 1 || originHits.Load() != 0 {
		t.Fatalf("proxy hits %d, direct hits %d", proxyHits.Load(), originHits.Load())
	}
	if err := svc.SaveProxy(ProxySettings{Mode: ProxyDirect}); err != nil {
		t.Fatal(err)
	}
	resp, err := client.Get(origin.URL + "/tile")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if proxyHits.Load() != 1 || originHits.Load() != 1 {
		t.Fatal("existing client kept using the previous proxy")
	}
}

func TestSearchHTTPSUsesConnectAndNeverFallsBack(t *testing.T) {
	var direct, tunnels atomic.Int32
	origin := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		direct.Add(1)
		fmt.Fprint(w, "[]")
	}))
	defer origin.Close()
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodConnect || r.Host != origin.Listener.Addr().String() {
			t.Errorf("unexpected tunnel request %s %q", r.Method, r.Host)
		}
		tunnels.Add(1)
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer proxy.Close()
	t.Setenv("IOS_LOCATION_NOMINATIM_URL", origin.URL)
	svc := NewNetwork(Options{})
	svc.Load(t.TempDir())
	svc.client.Transport.(*http.Transport).TLSClientConfig = origin.Client().Transport.(*http.Transport).TLSClientConfig.Clone()
	if err := svc.SaveProxy(ProxySettings{Mode: ProxyManual, Address: proxy.URL}); err != nil {
		t.Fatal(err)
	}
	_, err := svc.SearchPlace(t.Context(), "private-search-term")
	if err == nil || tunnels.Load() != 1 || direct.Load() != 0 {
		t.Fatalf("failed proxy: err=%v tunnels=%d direct=%d", err, tunnels.Load(), direct.Load())
	}
	if text := ErrorText(err); strings.Contains(text, "private-search-term") || strings.Contains(text, origin.URL) {
		t.Fatalf("query URL leaked to UI: %q", text)
	}
}

func TestCheckProxyUsesDraftAndDoesNotSubmitQuery(t *testing.T) {
	var hits atomic.Int32
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.URL.String() != "http://search.invalid/status?format=json" {
			t.Errorf("unexpected diagnostic request: %v", r.URL)
		}
		fmt.Fprint(w, `{"status":0}`)
	}))
	defer proxy.Close()
	t.Setenv("IOS_LOCATION_NOMINATIM_URL", "http://search.invalid")
	n := NewNetwork(Options{})
	n.Load(t.TempDir())
	draft := ProxySettings{Mode: ProxyManual, Address: proxy.URL}
	if route, err := n.InspectProxy(t.Context(), draft, false); err != nil || route != proxy.URL || hits.Load() != 0 {
		t.Fatalf("preview sent a request or showed the wrong route: %s, %v, hits=%d", route, err, hits.Load())
	}
	if route, err := n.InspectProxy(t.Context(), draft, true); err != nil || route != proxy.URL {
		t.Fatalf("wrong route or failed check: %s, %v", route, err)
	}
	if _, err := os.Stat(n.path); !errors.Is(err, os.ErrNotExist) || n.settings.Load().Mode != ProxyAuto || hits.Load() != 1 {
		t.Fatalf("checking a draft should use it once without applying it: %v, %+v, hits=%d", err, n.settings.Load(), hits.Load())
	}
}

func TestProxySettingsFailClosedAndSaveIsAtomic(t *testing.T) {
	n := NewNetwork(Options{})
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "proxy.json"), []byte(`{"mode":"manual","address":""}`), 0o600); err != nil {
		t.Fatal(err)
	}
	n.Load(dir)
	req, _ := http.NewRequest(http.MethodGet, "https://search.invalid", nil)
	resolve := n.client.Transport.(*http.Transport).Proxy
	if _, err := resolve(req); !errors.Is(err, ErrInvalidProxy) {
		t.Fatalf("invalid saved proxy must not send a direct request: %v", err)
	}
	valid := ProxySettings{Mode: ProxyManual, Address: "socks5://127.0.0.1:1080"}
	if err := n.SaveProxy(valid); err != nil {
		t.Fatal(err)
	}
	if err := n.SaveProxy(ProxySettings{Mode: ProxyManual, Address: "http://user:password@localhost:123"}); !errors.Is(err, ErrInvalidProxy) {
		t.Fatalf("credentials were not rejected: %v", err)
	}
	reloaded := NewNetwork(Options{})
	reloaded.Load(dir)
	if *reloaded.settings.Load() != valid {
		t.Fatalf("rejected edit changed persisted settings: %+v", reloaded.settings.Load())
	}
	n.path = filepath.Join(dir, "missing", "proxy.json")
	if err := n.SaveProxy(ProxySettings{Mode: ProxyDirect}); !errors.Is(err, errProxySave) {
		t.Fatalf("expected write failure, got %v", err)
	}
	if u, err := resolve(req); err != nil || u.String() != valid.Address {
		t.Fatalf("failed save changed active route: %v, %v", u, err)
	}
}

func TestSearchErrorsAndOfflineCoordinates(t *testing.T) {
	for _, tc := range []struct {
		name string
		code int
		body string
		want error
	}{
		{"throttled", 429, "<html>slow down</html>", serviceStatus(429)},
		{"service down", 503, "[]", serviceStatus(503)},
		{"broken JSON", 200, "[", errBadResponse},
		{"null", 200, "null", errBadResponse},
		{"bad coordinates", 200, `[{"lat":"NaN","lon":"0"}]`, errBadResponse},
		{"no matches", 200, "[]", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var hits atomic.Int32
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				hits.Add(1)
				w.WriteHeader(tc.code)
				fmt.Fprint(w, tc.body)
			}))
			defer s.Close()
			t.Setenv("IOS_LOCATION_NOMINATIM_URL", s.URL)
			results, err := NewNetwork(Options{}).SearchPlace(t.Context(), "sample")
			if !errors.Is(err, tc.want) || len(results) != 0 || hits.Load() != 1 {
				t.Fatalf("got results=%v, err=%v, hits=%d", results, err, hits.Load())
			}
		})
	}
	svc := NewNetwork(Options{})
	svc.settings.Store(&ProxySettings{})
	coords, err := svc.SearchPlace(t.Context(), "35.65, 139.74")
	if err != nil || len(coords) != 1 || !coords[0].Direct || coords[0].Latitude != 35.65 || coords[0].Longitude != 139.74 {
		t.Fatalf("coordinates should work offline: %+v, %v", coords, err)
	}
}

func TestSearchCancellationStopsRequest(t *testing.T) {
	started := make(chan struct{})
	stopped := make(chan struct{})
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-r.Context().Done()
		close(stopped)
	}))
	defer origin.Close()
	t.Setenv("IOS_LOCATION_NOMINATIM_URL", origin.URL)
	svc := NewNetwork(Options{})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := svc.SearchPlace(ctx, "sample")
		done <- err
	}()
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("request did not reach test server")
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("search returned %v after cancellation", err)
	}
	select {
	case <-stopped:
	case <-time.After(3 * time.Second):
		t.Fatal("request continued after cancellation")
	}
}
