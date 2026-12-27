package desktop

import (
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/yeshan333/ios-location-mygo/internal/device"
	"github.com/yeshan333/ios-location-mygo/internal/favorites"
	"github.com/yeshan333/ios-location-mygo/internal/maps"
	"github.com/yeshan333/ios-location-mygo/internal/testutil"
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

func clickMapControl(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatalf("click %q: %v, visible %v", label, err, tt.Texts())
	}
	tt.Frame()
}

func newTestApp(t *testing.T, q pendingUpdates, opts maps.Options) *nativeApp {
	t.Helper()
	if opts.Secrets == nil {
		opts.Secrets = &testutil.Keychain{}
	}
	a := newNativeApp(device.New(), opts)
	dir := t.TempDir()
	a.network.Load(dir)
	a.favorites = favorites.New(dir)
	if q != nil {
		a.attachWindow(q)
	}
	a.camera.Set(maps.Camera{Layer: maps.LayerGoogleMaps, Zoom: 13})
	return a
}

func saveProxy(t *testing.T, n *maps.Network, p maps.ProxySettings) {
	t.Helper()
	if err := n.SaveProxy(p); err != nil {
		t.Fatal(err)
	}
}

// Fail if a migrated view reads a signal once without tracking changes,
// writes while rendering, or creates an effect with no dependencies.
func tester(t *testing.T, a *nativeApp, view func()) *ui.Tester {
	t.Helper()
	tt := ui.NewTester(func() { a.ctx = ui.Current(); view() }, 820, 560)
	t.Cleanup(func() {
		defer tt.Close()
		if reads := tt.Untracked(); len(reads) != 0 {
			t.Errorf("untracked signal reads: %v", reads)
		}
		if writes := tt.OwnedWrites(); len(writes) != 0 {
			t.Errorf("writes during render: %v", writes)
		}
		if effects := tt.StaticEffects(); len(effects) != 0 {
			t.Errorf("effects with no dependencies: %v", effects)
		}
	})
	return tt
}

func searchTester(t *testing.T, a *nativeApp) *ui.Tester {
	return tester(t, a, func() {
		ui.Column().Style(s.Width(296)).Children(a.buildSearchSection)
		a.buildProxyDialog()
	})
}
