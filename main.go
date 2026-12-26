package main

import (
	"log"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"ios-location-mygo/locales"
)

const appVersion = "0.3.2"

func main() {
	mygo.App.SetName("iOS Location")
	mygo.App.SetVersion(appVersion)

	svc := NewSpooferService()
	app := newNativeApp(svc)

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
		w.OnClosed(func() {
			// On macOS closing the last window need not quit the app.
			if app.win == w {
				app.closeAddress()
				app.addressCache = nil
			}
		})
		return w
	}

	mygo.App.WhenReady(func() {
		svc.InitDataDir()
		app.keyLoadError = svc.network.loadMapKey()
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
		app.closeAddress()
		app.tiles.Close()
		svc.Shutdown()
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
