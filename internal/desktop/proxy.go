package desktop

import (
	"context"
	"strconv"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/yeshan333/ios-location-mygo/internal/locales"
	"github.com/yeshan333/ios-location-mygo/internal/maps"
)

var proxyModes = [...]string{maps.ProxyAuto, maps.ProxyManual, maps.ProxyDirect}

// The draft is isolated from traffic until Save succeeds.
type proxyDialog struct {
	page, mode        ui.Signal[int]
	address, keyInput ui.Signal[string]
	allowFallback     ui.Signal[bool]
	requestedLayer    maps.Layer
	cancel            context.CancelFunc
	check             ui.Signal[proxyCheck]
}

type proxyCheck struct {
	route              string
	testing, resolving bool
	elapsed            time.Duration
	err                error
}

func (d *proxyDialog) draft() maps.ProxySettings {
	return maps.ProxySettings{Mode: proxyModes[d.mode.Peek()], Address: d.address.Peek(), SingleSearch: !d.allowFallback.Peek()}
}

func (d *proxyDialog) stop() {
	if d.cancel != nil {
		d.cancel()
		d.cancel = nil
	}
}

func (d *proxyDialog) resetCheck() {
	d.stop()
	d.check.Set(proxyCheck{})
}

func (a *nativeApp) closeProxy() {
	if d := a.proxyDialog.Peek(); d != nil {
		d.stop()
		a.proxyDialog.Set(nil)
	}
}

func (a *nativeApp) openProxySettings() {
	if a.modalOpen() {
		return
	}
	current := a.network.Settings()
	d := &proxyDialog{}
	d.address.Set(current.Address)
	d.allowFallback.Set(!current.SingleSearch)
	for i, mode := range proxyModes {
		if mode == current.Mode {
			d.mode.Set(i)
		}
	}
	a.proxyDialog.Set(d)
	if current.Mode == maps.ProxyAuto {
		a.inspectProxy(d, false)
	} else if current.Mode == "" {
		d.check.Set(proxyCheck{err: maps.ErrInvalidProxy})
	}
}

// System proxy resolution can run a PAC script. Keep it off the UI thread.
func (a *nativeApp) inspectProxy(d *proxyDialog, test bool) {
	d.stop()
	draft := d.draft()
	ctx, cancel := context.WithCancel(context.Background())
	d.cancel = cancel
	d.check.Set(proxyCheck{testing: test, resolving: true})
	post := a.updateFunc()
	go func() {
		start := time.Now()
		route, err := a.network.InspectProxy(ctx, draft, test)
		result := proxyCheck{route: route, err: err}
		if test {
			result.elapsed = time.Since(start)
		}
		post(func() {
			if ctx.Err() != nil || a.proxyDialog.Peek() != d {
				return
			}
			cancel()
			d.cancel = nil
			d.check.Set(result)
		})
	}()
}

func (a *nativeApp) saveProxy(d *proxyDialog) {
	if a.proxyDialog.Peek() != d {
		return
	}
	d.stop()
	if err := a.network.SaveProxy(d.draft()); err != nil {
		d.check.Set(proxyCheck{err: err})
		return
	}
	a.closeProxy()
	a.addressCache = nil
	if a.tiles != nil {
		a.tiles.Reset(false)
		a.refreshMap()
	}
	if st := a.search.Peek(); needsRetry(st) {
		a.runSearch(st.query)
	} else {
		a.toast(locales.ProxySaved())
	}
}

func needsRetry(st *searchState) bool { return st != nil && (st.err != nil || st.cancel != nil) }

func (a *nativeApp) buildProxyDialog() {
	ui.Watch(a.proxyDialog.Get, func(_, prev *proxyDialog) {
		if prev != nil {
			prev.stop()
		}
	})
	ui.DialogFor(&a.proxyDialog, func(d *proxyDialog, panel ui.Element) {
		panelStyle(panel, locales.ProxyTitle(), 430).Style(s.Padding(20), s.Gap(14))
		change := func() {
			d.resetCheck()
			if d.page.Peek() == 0 && proxyModes[d.mode.Peek()] == maps.ProxyAuto {
				a.inspectProxy(d, false)
			}
		}
		ui.Segmented(&d.page, locales.ProxyTitle(), "MapTiler").FillEqually().OnChange(change)
		ui.DynamicOn(d.page.Get, func(page int) {
			if page == 1 {
				a.buildKeySettings(d)
				return
			}
			ui.Text(locales.ProxyScope()).Style(s.FontSize(12), s.TextColor(pal.textSub))
			ui.Segmented(&d.mode, locales.ProxyAuto(), locales.ProxyManual(), locales.ProxyDirect()).FillEqually().Label(locales.ProxyTitle()).OnChange(change)
			ui.Column().Style(s.Gap(7)).Children(func() {
				ui.DynamicOn(d.mode.Get, func(mode int) { a.buildProxyMode(d, proxyModes[mode]) })
			})
			ui.Column().Style(s.Gap(5)).Children(func() {
				if a.network.CustomSearchOnly() {
					ui.Text(locales.CustomSearchOnly()).Style(s.FontSize(11.5), s.TextColor(pal.textSub))
					return
				}
				ui.Checkbox(&d.allowFallback, locales.SearchFallback())
				ui.Text(locales.SearchFallbackHint()).Style(s.FontSize(11.5), s.TextColor(pal.textSub))
			})
			ui.Dynamic(func() {
				status := d.check.Get()
				if status.err != nil {
					ui.Text(maps.ErrorText(status.err)).Style(s.FontSize(12), s.TextColor(pal.red))
				} else if status.elapsed > 0 {
					ms := strconv.FormatInt(status.elapsed.Milliseconds(), 10)
					ui.Text(locales.ProxyConnected(ms)).Style(s.FontSize(12), s.TextColor(pal.green))
				}
			})
			a.buildProxyActions(d)
		})
	})
}

func (a *nativeApp) buildProxyMode(d *proxyDialog, mode string) {
	switch mode {
	case maps.ProxyAuto:
		ui.Dynamic(func() {
			status := d.check.Get()
			route := status.route
			switch route {
			case maps.ProxyDirect:
				route = locales.ProxyDirect()
			case "":
				if status.resolving {
					route = locales.ProxyResolving()
				}
			}
			if route != "" {
				ui.Text(locales.ProxyRoute(route)).Style(s.FontSize(13), s.FontWeight(550), s.TextColor(pal.text))
			}
		})
		ui.Text(locales.ProxyAutoHint()).Style(s.FontSize(11.5), s.TextColor(pal.muted))
	case maps.ProxyManual:
		ui.TextInput(&d.address).Placeholder("http://127.0.0.1:7890").OnChange(d.resetCheck).OnSubmit(func() { a.saveProxy(d) }).
			Label(locales.ProxyAddress()).AutoFocus().Style(inputStyle())
		ui.Text(locales.ProxyManualHint()).Style(s.FontSize(11.5), s.TextColor(pal.muted))
	case maps.ProxyDirect:
		ui.Text(locales.ProxyDirectHint()).Style(s.FontSize(12), s.TextColor(pal.textSub))
	}
}

func (a *nativeApp) buildProxyActions(d *proxyDialog) {
	ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
		ui.Show(func() bool { return d.check.Get().testing }, func() {
			ui.Text(locales.ProxyChecking()).Style(s.FontSize(12), s.TextColor(pal.muted))
		}, func() { actionButton(locales.ProxyCheck(), false).OnClick(func() { a.inspectProxy(d, true) }) })
		spacer()
		actionButton(locales.BtnCancel(), false).OnClick(a.closeProxy)
		ui.DynamicOn(func() bool { return needsRetry(a.search.Get()) }, func(retry bool) {
			label := locales.BtnSave()
			if retry {
				label = locales.ProxySaveRetry()
			}
			actionButton(label, true).OnClick(func() { a.saveProxy(d) })
		})
	})
}

func (a *nativeApp) buildKeySettings(d *proxyDialog) {
	configured := a.network.HasMapKey()
	ui.Column().Style(s.Gap(6)).Children(func() {
		ui.Text(locales.KeyTitle()).Style(s.FontSize(15), s.FontWeight(600), s.TextColor(pal.text))
		ui.Text(locales.KeyHint()).Style(s.FontSize(12), s.TextColor(pal.textSub))
		credit(locales.KeyLink(), "https://cloud.maptiler.com/account/keys/", pal.accent)
	})
	placeholder := locales.KeyEnter()
	if configured {
		placeholder = locales.KeyReplace()
	}
	save := func() { a.saveMapKey(d, false) }
	ui.TextInput(&d.keyInput).Password(true).Placeholder(placeholder).OnChange(d.resetCheck).OnSubmit(save).Label(locales.KeyTitle()).Style(inputStyle())
	ui.Dynamic(func() {
		err := d.check.Get().err
		if err == nil {
			err = a.keyLoadError
		}
		if err != nil {
			ui.Text(maps.ErrorText(err)).Style(s.FontSize(12), s.TextColor(pal.red))
		} else if configured {
			ui.Text(locales.KeyStored()).Style(s.FontSize(12), s.TextColor(pal.green))
		}
	})
	ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
		if configured {
			actionButton(locales.KeyRemove(), false).OnClick(func() { a.saveMapKey(d, true) })
		}
		spacer()
		actionButton(locales.BtnCancel(), false).OnClick(a.closeProxy)
		actionButton(locales.BtnSave(), true).OnClick(save)
	})
}

func (a *nativeApp) saveMapKey(d *proxyDialog, remove bool) {
	if a.proxyDialog.Peek() != d {
		return
	}
	if err := a.network.SaveMapKey(d.keyInput.Peek(), remove); err != nil {
		d.check.Set(proxyCheck{err: err})
		return
	}
	a.closeProxy()
	a.keyLoadError = nil
	a.addressCache = nil
	if a.tiles != nil {
		a.tiles.Reset(true)
	}
	choice := a.camera.Peek().Choice
	switch {
	case remove && choice.NeedsKey():
		if choice.Satellite() {
			a.chooseLayer(maps.LayerAutoSat)
		} else {
			a.chooseLayer(maps.LayerAuto)
		}
	case !remove && d.requestedLayer.NeedsKey():
		a.chooseLayer(d.requestedLayer)
	default:
		a.refreshMap()
	}
	if remove {
		a.toast(locales.KeyRemoved())
	} else {
		a.toast(locales.KeyStored())
	}
}
