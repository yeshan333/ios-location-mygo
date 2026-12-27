package desktop

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/yeshan333/ios-location-mygo/internal/locales"
	"github.com/yeshan333/ios-location-mygo/internal/maps"
)

func TestProxyDialogSaveAndRetry(t *testing.T) {
	var direct, proxied atomic.Int32
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		direct.Add(1)
		<-r.Context().Done() // an actual stalled search, until the client times out
	}))
	defer origin.Close()
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proxied.Add(1)
		if r.URL.Query().Get("q") != "Tokyo" || r.URL.Host != origin.Listener.Addr().String() {
			t.Errorf("unexpected retried query: %s", r.URL)
		}
		fmt.Fprint(w, `[{"display_name":"Tokyo Tower, Japan","lat":"35.66","lon":"139.75"}]`)
	}))
	defer proxy.Close()
	t.Setenv("IOS_LOCATION_NOMINATIM_URL", origin.URL)
	q := make(pendingUpdates, 4)
	a := newTestApp(t, q, maps.Options{Timeout: time.Second})
	a.searchQuery.Set("Tokyo")
	tt := searchTester(t, a)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatalf("click %q: %v (visible: %v)", label, err, tt.Texts())
		}
	}
	a.runSearch(a.searchQuery.Peek())
	q.next(t)()
	tt.Frame()
	if !errors.Is(a.search.Peek().err, context.DeadlineExceeded) || !tt.HasText(locales.SearchTimeout()) ||
		!tt.HasText(locales.SearchRetry()) || tt.HasText(origin.URL) || tt.HasText("deadline exceeded") {
		t.Fatalf("expected actionable search failure, got %v", tt.Texts())
	}
	click(locales.ProxyTitle())
	q.next(t)()
	tt.Frame()
	click(locales.ProxyManual())
	click(locales.ProxyAddress())
	tt.Type("bad:0")
	click(locales.ProxySaveRetry())
	if !tt.HasText(locales.ProxyInvalid()) || a.network.Settings().Mode != maps.ProxyAuto {
		t.Fatalf("invalid draft accepted or missing validation: %v", tt.Texts())
	}
	click(locales.ProxyAddress())
	tt.Command("selectAll")
	tt.Type(proxy.URL)
	click(locales.ProxySaveRetry())
	q.next(t)()
	tt.Frame()
	if !tt.HasText("Tokyo Tower") || a.proxyDialog.Peek() != nil || direct.Load() != 1 || proxied.Load() != 1 {
		t.Fatalf("failed to reissue through saved proxy: %v, direct=%d proxy=%d", tt.Texts(), direct.Load(), proxied.Load())
	}
}

func TestDismissProxyDialogCancelsPendingCheck(t *testing.T) {
	started := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-r.Context().Done()
	}))
	defer server.Close()
	t.Setenv("IOS_LOCATION_NOMINATIM_URL", server.URL)
	q := make(pendingUpdates, 2)
	a := newTestApp(t, q, maps.Options{})
	a.openProxySettings()
	q.next(t)()
	tt := tester(t, a, a.buildProxyDialog)
	for _, label := range []string{locales.ProxyDirect(), locales.ProxyCheck()} {
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("the connection check never reached the server")
	}
	tt.Key(0, ui.KeyEscape)
	q.next(t)()
	tt.Frame()
	if a.proxyDialog.Peek() != nil || a.network.Settings().Mode != maps.ProxyAuto || tt.HasText(locales.ProxyChecking()) {
		t.Fatal("dismissed dialog remained visible or applied the unsaved direct setting")
	}
}

func TestReplacedSearchCannotOverwriteCurrentSelection(t *testing.T) {
	q := make(pendingUpdates, 2)
	a := newTestApp(t, q, maps.Options{})
	a.runSearch("1, 2")
	first := q.next(t)
	a.runSearch("3, 4")
	q.next(t)()
	first() // Completion of the old search arrived after the new one.
	if a.camera.Peek().Lat != 3 || a.camera.Peek().Lng != 4 || a.search.Peek() != nil {
		t.Fatalf("stale callback changed the selection: %v, %v", a.camera.Peek().Lat, a.camera.Peek().Lng)
	}
	a.runSearch("5, 6")
	late := q.next(t)
	a.clearSearch()
	late()
	if a.camera.Peek().Lat != 3 || a.camera.Peek().Lng != 4 || a.search.Peek() != nil {
		t.Fatal("dismissed search moved the map")
	}
}
