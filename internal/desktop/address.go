package desktop

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/yeshan333/ios-location-mygo/internal/geo"
	"github.com/yeshan333/ios-location-mygo/internal/locales"
	"github.com/yeshan333/ios-location-mygo/internal/maps"
)

type cachedAddress struct {
	point    geo.Point
	settings maps.ProxySettings
	received time.Time
	value    maps.Address
}

type addressDialog struct {
	point                     geo.Point
	locked, local, unreadable bool
	cancel                    context.CancelFunc
	result                    ui.Signal[*addressResult]
	form                      addressForm
	saved                     ui.Signal[bool]
	pending                   ui.Signal[billingAction]
	feedback                  ui.Signal[formMessage]
}

type addressResult struct {
	source    string
	meters    int
	hasNumber bool
	err       error
}

func (d *addressDialog) setResult(addr maps.Address, err error) {
	d.form.load(addr.Fields)
	d.result.Set(&addressResult{source: addr.Source, meters: addr.Meters, hasNumber: addr.HasNumber, err: err})
}

func (d *addressDialog) stop() {
	if d.cancel != nil {
		d.cancel()
		d.cancel = nil
	}
}

func (a *nativeApp) closeAddress() {
	if d := a.addressDialog.Peek(); d != nil {
		d.stop()
		a.addressDialog.Set(nil)
	}
}

func (a *nativeApp) lookupAddress(point geo.Point, locked bool) {
	if a.pairOpen.Peek() || a.proxyDialog.Peek() != nil {
		return
	}
	a.closeAddress()
	d := &addressDialog{point: point, locked: locked}
	a.addressDialog.Set(d)
	settings := a.network.Settings()
	// Cache only the original response, never edited or saved fields.
	if cached := a.addressCache; cached != nil && cached.point == point && cached.settings == settings && time.Since(cached.received) < 5*time.Minute {
		d.setResult(cached.value, nil)
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	d.cancel = cancel
	post := a.updateFunc()
	go func() {
		addr, err := a.network.Reverse(ctx, point)
		post(func() {
			if ctx.Err() != nil || a.addressDialog.Peek() != d {
				return
			}
			d.stop()
			d.setResult(addr, err)
			if err == nil {
				a.addressCache = &cachedAddress{point, settings, time.Now(), addr}
			}
		})
	}()
}

func (a *nativeApp) buildAddressLookup() {
	other := func() bool {
		st, cam := a.state.Get(), a.camera.Get()
		return st.Active && (cam.Lat != st.Latitude || cam.Lng != st.Longitude)
	}
	billing := func() ui.Element {
		return actionButton(locales.BillingOpen(), false).Tooltip(locales.BillingLocal()).OnClick(a.openBilling)
	}
	ui.Row().Style(s.Gap(6)).Children(func() {
		btn := ui.ButtonBase().Label(locales.AddressLookup()).Tooltip(locales.AddressPrivacy()).Style(
			s.Direction(s.Horizontal), s.Grow(1), s.Height(30), s.Padding(0, 9), s.Gap(6),
			s.Align(s.Center), s.Radius(8), s.Background(pal.accentSoft),
			s.Hover(s.Background(pal.accent.Alpha(0.25))), s.Cursor(s.CursorPointer),
		)
		btn.Children(func() {
			glyph(icPin, 14, pal.accent)
			ui.Text(locales.AddressLookup()).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(pal.accent))
		}).OnClick(func() {
			cam := a.camera.Peek()
			a.lookupAddress(geo.Point{Lat: cam.Lat, Lng: cam.Lng}, false)
		})
		ui.Show(other, func() {
			actionButton(locales.AddressLocked(), false).Tooltip(locales.AddressPrivacy()).OnClick(func() {
				st := a.state.Peek()
				a.lookupAddress(geo.Point{Lat: st.Latitude, Lng: st.Longitude}, true)
			})
		}, func() { billing() })
	})
	ui.Show(other, func() { billing().Style(s.Width(s.Fill)) })
}

func (d *addressDialog) title() string {
	if d.local {
		return locales.BillingTitle()
	}
	if d.locked {
		return locales.AddressLockedTitle()
	}
	return locales.AddressTitle()
}

func (a *nativeApp) buildAddressDialog() {
	ui.Watch(a.addressDialog.Get, func(_, prev *addressDialog) {
		if prev != nil {
			prev.stop()
		}
	})
	ui.DialogFor(&a.addressDialog, func(d *addressDialog, panel ui.Element) {
		panelStyle(panel, d.title(), 465)
		d.buildHeader()
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(pal.divider))
		ui.DynamicOn(d.result.Get, func(result *addressResult) {
			switch {
			case result == nil:
				ui.Text(locales.AddressWait()).Style(s.FontSize(13), s.TextColor(pal.textSub))
				actionButton(locales.BtnCancel(), false).OnClick(a.closeAddress)
			case result.err != nil:
				a.buildAddressError(d, result.err)
			default:
				d.buildFields(result)
				a.buildAddressActions(d)
			}
		})
	})
}

func (d *addressDialog) buildHeader() {
	ui.Row().Style(s.Gap(9), s.Align(s.Center)).Children(func() {
		ui.Box().Style(
			square(34), s.Radius(10), center(), s.Background(pal.accentSoft),
		).Children(func() { glyph(icPin, 18, pal.accent) })
		ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
			ui.Text(d.title()).Style(s.FontSize(16), s.FontWeight(650), s.TextColor(pal.text))
			if d.local {
				ui.Text(locales.BillingLocal()).Style(s.FontSize(11), s.TextColor(pal.muted))
			} else {
				ui.Text(fmt.Sprintf("%.6f, %.6f", d.point.Lat, d.point.Lng)).Style(
					s.Font("monospace"), s.FontSize(11), s.TextColor(pal.muted),
				)
			}
		})
		if d.local {
			url := "https://support.apple.com/en-us/118429"
			if locales.Current() == "zh-Hans" {
				url = "https://support.apple.com/zh-cn/118429"
			}
			credit(locales.BillingHelp(), url, pal.accent)
		} else {
			ui.DynamicOn(d.result.Get, func(result *addressResult) {
				if result != nil && result.source != "" {
					ui.Text(locales.AddressDistance(strconv.Itoa(result.meters))).Style(
						s.FontSize(11.5), s.TextColor(pal.textSub),
					)
				}
			})
		}
	})
}

func (a *nativeApp) buildAddressError(d *addressDialog, err error) {
	message := maps.ErrorText(err)
	if errors.Is(err, maps.ErrNoAddress) {
		message = locales.AddressEmpty()
	}
	ui.Text(message).Style(s.FontSize(12.5), s.TextColor(pal.text))
	ui.Row().Style(s.Gap(7)).Children(func() {
		actionButton(locales.AddressManual(), false).OnClick(a.openBilling)
		spacer()
		actionButton(locales.BtnCancel(), false).OnClick(a.closeAddress)
		actionButton(locales.SearchRetry(), true).OnClick(func() { a.lookupAddress(d.point, d.locked) })
	})
}
