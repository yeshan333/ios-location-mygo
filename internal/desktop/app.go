// Package desktop composes native MyGo views with the map, device and local storage services.
package desktop

import (
	"log"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/yeshan333/ios-location-mygo/internal/device"
	"github.com/yeshan333/ios-location-mygo/internal/favorites"
	"github.com/yeshan333/ios-location-mygo/internal/keychain"
	"github.com/yeshan333/ios-location-mygo/internal/locales"
	"github.com/yeshan333/ios-location-mygo/internal/maps"
)

// Run owns the macOS event loop. Closing the last window follows MyGo's
// default quit path, so OnBeforeQuit also stops the device service.
func Run(name, version string) error {
	mygo.App.SetName(name)
	mygo.App.SetVersion(version)

	app := newNativeApp(device.New(), maps.Options{Version: version, Secrets: keychain.System()})

	openMainWindow := func() *mygo.Window {
		w := mygo.NewWindow(mygo.WindowOptions{
			Title:                locales.AppTitle(),
			Content:              ui.View(app.view),
			Width:                1180,
			Height:               780,
			MinWidth:             820,
			MinHeight:            560,
			TitleBarStyle:        mygo.TitleBarHiddenInset,
			TrafficLightPosition: &mygo.Point{X: 26, Y: 24},
			StateKey:             "main",
			BackgroundColor:      "light-dark(#e8eef5, #161618)",
		})
		app.attachWindow(w)
		app.refreshDevices()
		w.OnClosed(func() { app.detachWindow(w) })
		return w
	}

	mygo.App.WhenReady(func() {
		app.initLocalData(name)
		settings := &mygo.MenuItem{
			Label:       locales.ProxyTitle() + "…",
			Accelerator: "Cmd+,",
			Click: func(_ *mygo.MenuItem, w *mygo.Window) {
				if w != nil {
					w.Update(app.openProxySettings)
				}
			},
		}
		mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{
			{Role: mygo.RoleAppMenu, Submenu: []*mygo.MenuItem{
				{Role: mygo.RoleAbout}, mygo.Separator(), settings, mygo.Separator(),
				{Role: mygo.RoleServices}, mygo.Separator(), {Role: mygo.RoleHide},
				{Role: mygo.RoleHideOthers}, {Role: mygo.RoleUnhide}, mygo.Separator(), {Role: mygo.RoleQuit},
			}},
			{Role: mygo.RoleFileMenu}, {Role: mygo.RoleEditMenu}, {Role: mygo.RoleViewMenu}, {Role: mygo.RoleWindowMenu},
		}))
		mygo.App.OnLocaleChanged(func(tag string) {
			settings.SetLabel(locales.ProxyTitle() + "…")
			app.invalidate()
		})
		openMainWindow()
	})

	mygo.App.OnActivate(func(hasVisibleWindows bool) {
		if !hasVisibleWindows {
			openMainWindow()
		}
	})

	mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) {
		app.shutdown()
	})

	return mygo.App.Run()
}

// initLocalData runs after MyGo resolves the app's user-data path and
// before any window can start an HTTP request or device discovery.
func (a *nativeApp) initLocalData(name string) {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil || dir == "" {
		root, e := os.UserConfigDir()
		if e != nil {
			log.Printf("Unable to resolve the application data directory: %v", e)
		} else {
			dir = filepath.Join(root, name)
		}
	}
	if dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			log.Printf("Unable to create the application data directory: %v", err)
		}
		a.favorites = favorites.New(dir)
		a.network.Load(dir)
	}
	a.keyLoadError = a.network.LoadMapKey()

	a.icon, _ = ui.DecodeBitmap(appIconPNG)
	root := ""
	if dir, err := os.UserCacheDir(); err == nil {
		root = filepath.Join(dir, name, "tiles")
	}
	a.tiles = maps.NewTileManager(a.network, root, a.invalidate)
}
