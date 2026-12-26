package main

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
	"ios-location-mygo/locales"
)

// Keep the window's real ordering: the worker posts, the UI goroutine applies.
type pendingUpdates chan func()

func (q pendingUpdates) Update(fn func()) { q <- fn }

func (q pendingUpdates) next(t *testing.T) func() {
	t.Helper()
	select {
	case fn := <-q:
		return fn
	case <-time.After(5 * time.Second):
		t.Fatal("no window update")
		return nil
	}
}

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
	a := &nativeApp{svc: NewSpooferService(), win: q, searchQuery: "Tokyo"}
	a.svc.network.load(t.TempDir())
	a.svc.network.client.Timeout = time.Second
	tt := ui.NewTester(func(c *ui.Context) {
		pal := makePalette(c.Theme())
		ui.Column(c).Width(296).Children(func() { a.buildSearchSection(c, pal) })
		a.buildProxyDialog(c, pal)
	}, 820, 560)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatalf("click %q: %v (visible: %v)", label, err, tt.Texts())
		}
	}
	a.runSearch(a.searchQuery)
	q.next(t)()
	tt.Frame()
	if !errors.Is(a.searchErr, context.DeadlineExceeded) || !tt.HasText(locales.SearchTimeout()) ||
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
	if !tt.HasText(locales.ProxyInvalid()) || a.svc.network.settings.Load().Mode != proxyAuto {
		t.Fatalf("invalid draft accepted or missing validation: %v", tt.Texts())
	}
	click(locales.ProxyAddress())
	tt.Command("selectAll")
	tt.Type(proxy.URL)
	click(locales.ProxySaveRetry())
	q.next(t)()
	tt.Frame()
	if !tt.HasText("Tokyo Tower") || a.proxyDialog != nil || direct.Load() != 1 || proxied.Load() != 1 {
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
	a := &nativeApp{svc: NewSpooferService(), win: q}
	a.svc.network.load(t.TempDir())
	a.openProxySettings()
	q.next(t)()
	tt := ui.NewTester(func(c *ui.Context) {
		a.buildProxyDialog(c, makePalette(c.Theme()))
	}, 820, 560)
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
	if a.proxyDialog != nil || a.svc.network.settings.Load().Mode != proxyAuto || tt.HasText(locales.ProxyChecking()) {
		t.Fatal("dismissed dialog remained visible or applied the unsaved direct setting")
	}
}

func TestReplacedSearchCannotOverwriteCurrentSelection(t *testing.T) {
	q := make(pendingUpdates, 2)
	a := &nativeApp{svc: NewSpooferService(), win: q, layer: LayerGoogleMaps}
	a.runSearch("1, 2")
	first := q.next(t)
	a.runSearch("3, 4")
	q.next(t)()
	first() // Completion of the old search arrived after the new one.
	if a.wgsLat != 3 || a.wgsLng != 4 || a.searchOpen || a.searchCancel != nil {
		t.Fatalf("stale callback changed the selection: %v, %v", a.wgsLat, a.wgsLng)
	}
	a.runSearch("5, 6")
	late := q.next(t)
	a.clearSearch()
	late()
	if a.wgsLat != 3 || a.wgsLng != 4 || a.searchOpen {
		t.Fatal("dismissed search moved the map")
	}
}
