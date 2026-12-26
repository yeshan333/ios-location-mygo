package main

import (
	"context"
	"strconv"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
	"ios-location-mygo/locales"
)

var proxyModes = [...]string{proxyAuto, proxyManual, proxyDirect}

// The dialog edits a draft. Switching modes or typing invalid input must not
// affect traffic until the user saves.
type proxyDialog struct {
	open        bool
	mode        int
	address     string
	autoAddress string
	testing     bool
	cancel      context.CancelFunc
	elapsed     time.Duration
	err         error
}

func (d *proxyDialog) draft() proxySettings {
	return proxySettings{Mode: proxyModes[d.mode], Address: d.address}
}

func (d *proxyDialog) resetCheck() {
	if d.cancel != nil {
		d.cancel()
		d.cancel = nil
	}
	d.elapsed = 0
	d.testing = false
	d.err = nil
}

func (a *nativeApp) openProxySettings() {
	if a.pairOpen || a.proxyDialog != nil {
		return
	}
	n := a.svc.network
	current := n.settings.Load()
	d := &proxyDialog{open: true, address: current.Address}
	for i, mode := range proxyModes {
		if mode == current.Mode {
			d.mode = i
		}
	}
	a.proxyDialog = d
	if current.Mode == proxyAuto {
		a.inspectProxy(d, false)
	} else if current.Mode == "" {
		d.err = errInvalidProxy
	}
}

// System proxy resolution can run a PAC script. Keep it off the UI thread.
func (a *nativeApp) inspectProxy(d *proxyDialog, test bool) {
	d.resetCheck()
	draft := d.draft()
	ctx, cancel := context.WithCancel(context.Background())
	d.cancel = cancel
	d.testing = test
	d.autoAddress = ""
	w := a.win
	go func() {
		start := time.Now()
		route, err := a.svc.network.inspectProxy(ctx, draft, test)
		elapsed := time.Since(start)
		w.Update(func() {
			if ctx.Err() != nil {
				return
			}
			cancel()
			d.cancel, d.testing, d.autoAddress, d.err = nil, false, route, err
			if test {
				d.elapsed = elapsed
			}
		})
	}()
}

func actionButton(c *ui.Context, pal palette, title string, primary bool) ui.Element {
	bg, fg := pal.surface, pal.text
	btn := ui.ButtonBase(c).Row().Height(30).Padding(0, 12).Radius(8).Center().Cursor(ui.CursorPointer)
	if primary {
		bg, fg = pal.accent, ui.RGB(255, 255, 255)
	} else if btn.Hovered() {
		bg = pal.surfaceHover
	}
	return btn.Background(bg).Children(func() {
		ui.Text(c, title).FontSize(12).FontWeight(550).TextColor(fg)
	})
}

func (a *nativeApp) buildProxyDialog(c *ui.Context, pal palette) {
	d := a.proxyDialog
	if d == nil {
		return
	}
	ui.DialogBase(c, &d.open, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.38))
		panel.Width(410).Padding(20).Gap(14).Radius(18).Label(locales.ProxyTitle()).
			Material(glass.Glass{Tint: pal.glassTint, Clarity: 0.18}).Border(1, pal.panelBorder)
		ui.Column(c).Gap(5).Children(func() {
			ui.Text(c, locales.ProxyTitle()).FontSize(16).FontWeight(650).TextColor(pal.text)
			ui.Text(c, locales.ProxyScope()).FontSize(12).TextColor(pal.textSub)
		})
		mode := ui.Segmented(c, &d.mode, locales.ProxyAuto(), locales.ProxyManual(), locales.ProxyDirect()).
			FillEqually().Label(locales.ProxyTitle())
		if mode.Changed() {
			d.resetCheck()
			if proxyModes[d.mode] == proxyAuto {
				a.inspectProxy(d, false)
			}
		}
		submit := false
		ui.Column(c).Gap(7).Children(func() {
			switch proxyModes[d.mode] {
			case proxyAuto:
				route := d.autoAddress
				switch route {
				case proxyDirect:
					route = locales.ProxyDirect()
				case "":
					if d.cancel != nil {
						route = locales.ProxyResolving()
					}
				}
				if route != "" {
					ui.Text(c, locales.ProxyRoute(route)).FontSize(13).FontWeight(550).TextColor(pal.text)
				}
				ui.Text(c, locales.ProxyAutoHint()).FontSize(11.5).TextColor(pal.muted)
			case proxyManual:
				field := ui.TextInput(c, &d.address).Label(locales.ProxyAddress()).
					Placeholder("http://127.0.0.1:7890").AutoFocus().Height(34).Radius(9).
					Background(pal.inputBg).Border(1, pal.divider).FontSize(13)
				if field.Changed() {
					d.resetCheck()
				}
				submit = field.Submitted()
				ui.Text(c, locales.ProxyManualHint()).FontSize(11.5).TextColor(pal.muted)
			case proxyDirect:
				ui.Text(c, locales.ProxyDirectHint()).FontSize(12).TextColor(pal.textSub)
			}
		})
		if d.err != nil {
			ui.Text(c, networkErrorText(d.err)).FontSize(12).TextColor(pal.red)
		} else if d.elapsed > 0 {
			ms := strconv.FormatInt(d.elapsed.Milliseconds(), 10)
			ui.Text(c, locales.ProxyConnected(ms)).FontSize(12).TextColor(pal.green)
		}
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			if d.testing {
				ui.Text(c, locales.ProxyChecking()).FontSize(12).TextColor(pal.muted)
			} else if actionButton(c, pal, locales.ProxyCheck(), false).Clicked() {
				a.inspectProxy(d, true)
			}
			ui.Box(c).Grow(1)
			if actionButton(c, pal, locales.BtnCancel(), false).Clicked() {
				d.open = false
			}
			retry := a.searchOpen && (a.searchErr != nil || a.searchCancel != nil)
			save := locales.BtnSave()
			if retry {
				save = locales.ProxySaveRetry()
			}
			if (actionButton(c, pal, save, true).Clicked() || submit) && d.open {
				d.resetCheck()
				if err := a.svc.network.save(d.draft()); err != nil {
					d.err = err
					return
				}
				d.open = false
				if retry {
					a.runSearch(a.searchQuery)
				} else {
					c.Toast(locales.ProxySaved())
				}
			}
		})
	})
	if !d.open {
		d.resetCheck()
		a.proxyDialog = nil
	}
}
