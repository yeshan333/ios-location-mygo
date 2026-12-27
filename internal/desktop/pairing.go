package desktop

import (
	"cmp"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/yeshan333/ios-location-mygo/internal/device"
	"github.com/yeshan333/ios-location-mygo/internal/locales"
)

const pairingHost = "MacBook-Location"

func (a *nativeApp) openPairing() {
	a.pairOpen.Set(true)
	post := a.updateFunc()
	go func() {
		ps, err := a.svc.StartWifiPairing(pairingHost)
		if err != nil {
			post(func() {
				if a.pairOpen.Peek() {
					a.pairing.Set(ps)
				}
			})
		}
	}()
}

func (a *nativeApp) buildPairingDialog() {
	ui.Watch(a.pairOpen.Get, func(open, wasOpen bool) {
		if wasOpen && !open && a.pairing.Peek().Status != "paired" {
			go a.svc.StopWifiPairing()
		}
	})
	ui.DialogBase(&a.pairOpen, func(backdrop, panel ui.Element) {
		backdrop.Style(s.Background(s.RGBA(0, 0, 0, 0.38)))
		panelStyle(panel, locales.PairTitle(), 384).Style(s.Padding(20), s.Gap(14), s.Radius(20))
		closeDialog := func() { a.pairOpen.Set(false) }
		ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
			if a.icon != nil {
				ui.Image(a.icon).Style(square(30), s.Radius(8), s.Overflow(s.Clip))
			}
			ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
				ui.Text(locales.PairTitle()).Style(s.FontSize(15), s.FontWeight(650), s.TextColor(pal.text))
				ui.Text(locales.PairSubtitle()).Style(s.FontSize(11), s.TextColor(pal.muted))
			})
			iconButton(locales.BtnCancel(), icClose, 14).OnClick(closeDialog)
		})
		ui.DynamicOn(a.pairing.Get, pairingDetails)
		ui.Row().Style(s.Gap(8)).Children(func() {
			actionButton(locales.PairRestart(), false).Style(s.Grow(1), s.Height(36)).OnClick(a.openPairing)
			actionButton(locales.BtnCancel(), false).Style(s.Grow(1), s.Height(36)).OnClick(closeDialog)
		})
	})
}

func pairingDetails(pairing device.PairingState) {
	host := cmp.Or(pairing.HostName, pairingHost)
	// Steps
	ui.Column().Style(
		s.Padding(12), s.Gap(6), s.Radius(12), s.Background(pal.cardBg), s.BorderWidth(1),
		s.BorderColor(pal.divider),
	).Children(func() {
		ui.Text(locales.PairStep1()).Style(s.FontSize(12), s.TextColor(pal.textSub))
		ui.Text(locales.PairStep2()).Style(s.FontSize(12), s.TextColor(pal.textSub))
		ui.Text(locales.PairStep3(host)).Style(s.FontSize(12), s.TextColor(pal.textSub))
	})

	// 6-digit PIN display
	if pairing.PIN != "" {
		pin := pairing.PIN
		if len(pin) == 6 {
			pin = pin[:3] + " " + pin[3:]
		}
		ui.Column().Style(
			s.Padding(16, 12), s.Gap(6), s.Radius(14), s.Background(pal.accentSoft),
			s.BorderWidth(1), s.BorderColor(pal.accentBorder), s.Align(s.Center),
		).Children(func() {
			ui.Text(locales.PairPinLabel()).Style(s.FontSize(11), s.FontWeight(600), s.TextColor(pal.accent))
			ui.Text(pin).Style(s.Font("monospace"), s.FontSize(30), s.FontWeight(700), s.TextColor(pal.text))
		})
	}

	// Live status text
	statusTxt := pairing.Message
	statusCol := pal.muted
	if pairing.Error != "" {
		statusTxt = pairing.Error
		statusCol = pal.red
	} else if pairing.Status == "paired" {
		statusCol = pal.green
	} else if statusTxt == "" {
		statusTxt = locales.PairWaiting(host)
	}
	ui.Row().Style(s.Justify(s.Center)).Children(func() {
		ui.Text(statusTxt).Style(s.FontSize(12), s.TextColor(statusCol))
	})
}
