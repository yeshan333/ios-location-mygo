package main

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
	"ios-location-mygo/locales"
)

type cachedAddress struct {
	point    addressPoint
	settings *proxySettings
	received time.Time
	value    mapAddress
}

type addressDialog struct {
	open, locked             bool
	local, saved, unreadable bool
	pending                  billingAction
	point                    addressPoint
	cancel                   context.CancelFunc
	err                      error
	value                    mapAddress
	feedback                 string
	failed                   bool
}

func (a *nativeApp) closeAddress() {
	if d := a.addressDialog; d != nil {
		if d.cancel != nil {
			d.cancel()
		}
		d.open = false
		a.addressDialog = nil
	}
}

func (a *nativeApp) lookupAddress(point addressPoint, locked bool) {
	if a.pairOpen || a.proxyDialog != nil {
		return
	}
	a.closeAddress()
	d := &addressDialog{open: true, point: point, locked: locked}
	a.addressDialog = d
	n, w := a.svc.network, a.win
	settings := n.settings.Load()
	// Reopening should neither submit a duplicate request nor retain any user edits.
	if cached := a.addressCache; cached != nil && cached.point == point && cached.settings == settings && time.Since(cached.received) < 5*time.Minute {
		d.value = cached.value
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	d.cancel = cancel
	go func() {
		addr, err := n.reverse(ctx, point)
		w.Update(func() {
			if ctx.Err() != nil || a.addressDialog != d {
				return
			}
			cancel()
			d.value, d.err, d.cancel = addr, err, nil
			if err == nil {
				a.addressCache = &cachedAddress{point, settings, time.Now(), addr}
			}
		})
	}()
}

func (a *nativeApp) buildAddressLookup(c *ui.Context, pal palette) {
	selected := addressPoint{a.wgsLat, a.wgsLng}
	locked := addressPoint{a.state.Latitude, a.state.Longitude}
	other := a.state.Active && selected != locked
	ui.Row(c).Gap(6).Children(func() {
		btn := ui.ButtonBase(c).Label(locales.AddressLookup()).Tooltip(locales.AddressPrivacy()).Row().Grow(1).Height(30).Padding(0, 9).Gap(6).AlignItems(ui.Center).Radius(8).Background(pal.accentSoft).Cursor(ui.CursorPointer)
		if btn.Hovered() {
			btn.Background(pal.accent.Alpha(0.25))
		}
		btn.Children(func() {
			ui.Icon(c, icPin).Size(14, 14).TextColor(pal.accent)
			ui.Text(c, locales.AddressLookup()).FontSize(12).FontWeight(600).TextColor(pal.accent)
		})
		if btn.Clicked() {
			a.lookupAddress(selected, false)
		}
		if other && actionButton(c, pal, locales.AddressLocked(), false).Tooltip(locales.AddressPrivacy()).Clicked() {
			a.lookupAddress(locked, true)
		}
		if !other && actionButton(c, pal, locales.BillingOpen(), false).Tooltip(locales.BillingLocal()).Clicked() {
			a.openBilling()
		}
	})
	if other && actionButton(c, pal, locales.BillingOpen(), false).FillWidth().Tooltip(locales.BillingLocal()).Clicked() {
		a.openBilling()
	}
}

func (d *addressDialog) copy(c *ui.Context, value, success string) {
	value = strings.TrimSpace(value)
	if value == "" {
		return
	}
	c.WriteClipboardThen(value, func(err error) {
		d.failed = err != nil
		d.feedback = success
		if err != nil {
			d.feedback = locales.AddressCopyError()
		}
	})
}

func (d *addressDialog) field(c *ui.Context, pal palette, label, hint string, value *string) {
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Box(c).Width(105).Children(func() {
			ui.Text(c, label).FontSize(12).FontWeight(500).TextColor(pal.textSub)
		})
		input := ui.TextInput(c, value).Label(label).Placeholder(hint).Grow(1).MinWidth(0).Height(31).FontSize(12.5).Radius(8).Background(pal.inputBg).Border(1, pal.divider)
		if input.Changed() {
			d.feedback = ""
			d.pending = billingNone
			if value == &d.value.Country {
				d.value.setCountryCode()
			}
		}
		var code string
		if value == &d.value.State {
			code = d.value.stateCode()
		}
		if code != "" {
			copyCode := locales.AddressCopy(locales.AddressAbbr())
			badge := ui.ButtonBase(c).Label(copyCode).Tooltip(copyCode).Padding(4, 7).Radius(6).Background(pal.accentSoft).Cursor(ui.CursorPointer)
			badge.Children(func() { ui.Text(c, code).FontSize(11.5).FontWeight(650).TextColor(pal.accent) })
			if badge.Clicked() {
				d.copy(c, code, locales.AddressCopied(locales.AddressAbbr()))
			}
		}
		title := locales.AddressCopy(label)
		copyBtn := ui.ButtonBase(c).Label(title).Tooltip(title).Size(30, 30).Radius(8).Center().Disabled(strings.TrimSpace(*value) == "")
		if !copyBtn.IsDisabled() {
			copyBtn.Cursor(ui.CursorPointer)
			if copyBtn.Hovered() {
				copyBtn.Background(pal.surfaceHover)
			}
		}
		copyBtn.Children(func() { ui.Icon(c, icCopy).Size(15, 15).TextColor(pal.accent) })
		if copyBtn.Clicked() {
			d.copy(c, *value, locales.AddressCopied(label))
		}
	})
}

func (a *nativeApp) buildAddressDialog(c *ui.Context, pal palette) {
	d := a.addressDialog
	if d == nil {
		return
	}
	ui.DialogBase(c, &d.open, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.38))
		title := locales.AddressTitle()
		if d.locked {
			title = locales.AddressLockedTitle()
		}
		if d.local {
			title = locales.BillingTitle()
		}
		panel.Label(title).Width(465).Padding(18).Gap(10).Radius(18).
			Material(glass.Glass{Tint: pal.glassTint, Clarity: 0.2}).Border(1, pal.panelBorder)
		ui.Row(c).Gap(9).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(34, 34).Radius(10).Center().Background(pal.accentSoft).Children(func() {
				ui.Icon(c, icPin).Size(18, 18).TextColor(pal.accent)
			})
			ui.Column(c).Gap(2).Grow(1).Children(func() {
				ui.Text(c, title).FontSize(16).FontWeight(650).TextColor(pal.text)
				if d.local {
					ui.Text(c, locales.BillingLocal()).FontSize(11).TextColor(pal.muted)
				} else {
					ui.Text(c, fmt.Sprintf("%.6f, %.6f", d.point.lat, d.point.lng)).Font("monospace").FontSize(11).TextColor(pal.muted)
				}
			})
			if d.value.source != "" {
				ui.Text(c, locales.AddressDistance(strconv.Itoa(d.value.meters))).FontSize(11.5).TextColor(pal.textSub)
			} else if d.local {
				url := "https://support.apple.com/en-us/118429"
				if a.svc.GetLocale() == "zh-Hans" {
					url = "https://support.apple.com/zh-cn/118429"
				}
				credit(c, locales.BillingHelp(), url, pal.accent)
			}
		})
		ui.Box(c).FillWidth().Height(1).Background(pal.divider)
		if d.cancel != nil {
			ui.Text(c, locales.AddressWait()).FontSize(13).TextColor(pal.textSub)
			if actionButton(c, pal, locales.BtnCancel(), false).Clicked() {
				d.open = false
			}
			return
		}
		if d.err != nil {
			message := networkErrorText(d.err)
			if errors.Is(d.err, errNoAddress) {
				message = locales.AddressEmpty()
			}
			ui.Text(c, message).FontSize(12.5).TextColor(pal.text)
			ui.Row(c).Gap(7).Children(func() {
				if actionButton(c, pal, locales.AddressManual(), false).Clicked() {
					a.openBilling()
				}
				ui.Box(c).Grow(1)
				if actionButton(c, pal, locales.BtnCancel(), false).Clicked() {
					d.open = false
				}
				if actionButton(c, pal, locales.SearchRetry(), true).Clicked() {
					a.lookupAddress(d.point, d.locked)
				}
			})
			return
		}
		addr := &d.value
		if !addr.hasNumber && addr.source != "" {
			ui.Text(c, locales.AddressMissing()).FontSize(12).FontWeight(550).TextColor(pal.amber)
		}
		ui.Column(c).Gap(6).Children(func() {
			d.field(c, pal, locales.AddressStreet(), locales.AddressStreetHint(), &addr.Street)
			d.field(c, pal, locales.AddressUnit(), locales.AddressUnitHint(), &addr.Unit)
			d.field(c, pal, locales.AddressCity(), locales.AddressFill(), &addr.City)
			d.field(c, pal, locales.AddressState(), locales.AddressFill(), &addr.State)
			d.field(c, pal, locales.AddressPostal(), locales.AddressFill(), &addr.Postal)
			d.field(c, pal, locales.AddressCountry(), locales.AddressFill(), &addr.Country)
		})
		ui.Column(c).Gap(3).Children(func() {
			warning := locales.AddressCheck()
			if d.local {
				warning = locales.BillingVerify()
			}
			ui.Text(c, warning).FontSize(11.5).TextColor(pal.textSub)
			if d.unreadable {
				ui.Text(c, locales.BillingReadError()).FontSize(11.5).TextColor(pal.red)
			}
			if d.feedback == "" && !d.unreadable {
				ui.Text(c, locales.BillingLocalHint()).FontSize(11.5).TextColor(pal.muted)
			} else if d.feedback != "" {
				fg := pal.green
				if d.failed {
					fg = pal.red
				}
				ui.Text(c, d.feedback).FontSize(11.5).FontWeight(550).TextColor(fg)
			}
			if addr.source != "" {
				buildSearchCredit(c, pal, addr.source)
			}
		})
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			if d.billingActions(c, pal, a.billingStore) {
				return
			}
			ui.Box(c).Grow(1)
			if actionButton(c, pal, locales.AddressDone(), false).Clicked() {
				d.open = false
			}
			full := addr.full()
			if actionButton(c, pal, locales.AddressCopyAll(), true).Disabled(full == "").Clicked() {
				d.copy(c, full, locales.AddressCopiedAll())
			}
		})
	})
	if !d.open && a.addressDialog == d {
		a.closeAddress()
	}
}
