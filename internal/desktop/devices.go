package desktop

import (
	"cmp"
	"context"
	"fmt"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/yeshan333/ios-location-mygo/internal/device"
	"github.com/yeshan333/ios-location-mygo/internal/locales"
)

// deviceBackend is the desktop's boundary to device commands. Only the
// device package resolves executables or owns long-lived child processes.
type deviceBackend interface {
	SetOnChange(func())
	GetState() device.State
	GetPairingState() device.PairingState
	ListDevices(context.Context) ([]device.Device, error)
	SetLocation(context.Context, device.Request) (device.State, error)
	ClearLocation(context.Context, string) (device.State, error)
	StartWifiPairing(string) (device.PairingState, error)
	StopWifiPairing() device.PairingState
	Shutdown()
}

func (a *nativeApp) syncBackendState() {
	a.state.Set(a.svc.GetState())
	previous := a.pairing.Peek()
	current := a.svc.GetPairingState()
	a.pairing.Set(current)
	if current.Status == "paired" && previous.Status != "paired" {
		a.toast(locales.ToastPaired(cmp.Or(current.DeviceName, "iPhone")))
		a.pairOpen.Set(false)
		a.refreshDevices()
	}
}

func (a *nativeApp) refreshDevices() {
	if a.scanning.Peek() {
		return
	}
	a.scanning.Set(true)
	post := a.updateFunc()
	go func() {
		devices, err := a.svc.ListDevices(context.Background())
		post(func() {
			a.scanning.Set(false)
			a.setDevices(devices)
			if err != nil {
				a.toast(err.Error())
			}
		})
	}()
}

func (a *nativeApp) setDevices(devices []device.Device) {
	a.devices.Set(devices)
	for _, d := range devices {
		if d.UDID == a.selectedUDID.Peek() {
			return
		}
	}
	selected := ""
	if len(devices) > 0 {
		selected = devices[0].UDID
	}
	a.selectedUDID.Set(selected)
}

func (a *nativeApp) selectedDevice() device.Device {
	udid := a.selectedUDID.Get()
	for _, d := range a.devices.Get() {
		if d.UDID == udid {
			return d
		}
	}
	return device.Device{}
}

func (a *nativeApp) lockLocation(lat, lng float64, label string) {
	udid := a.selectedUDID.Peek()
	if udid == "" {
		a.toast(locales.ToastNeedDevice())
		return
	}
	req := device.Request{UDID: udid, Latitude: lat, Longitude: lng, Label: label}
	post := a.updateFunc()
	go func() {
		_, err := a.svc.SetLocation(context.Background(), req)
		post(func() {
			if err != nil {
				a.toast(locales.ToastSetFailed())
			} else {
				a.toast(locales.ToastLocked())
			}
		})
	}()
}

func (a *nativeApp) clearLocation() {
	udid := a.selectedUDID.Peek()
	post := a.updateFunc()
	go func() {
		_, err := a.svc.ClearLocation(context.Background(), udid)
		post(func() {
			if err != nil {
				a.toast(locales.ToastClearFailed())
			} else {
				a.toast(locales.ToastCleared())
			}
		})
	}()
}

func transportLabel(transport string) string {
	switch transport {
	case "usb+wifi":
		return "USB+Wi-Fi"
	case "wifi":
		return "Wi-Fi"
	}
	return "USB"
}

func deviceLabel(d device.Device) string {
	return fmt.Sprintf("%s (iOS %s · %s)", d.Name, cmp.Or(d.OSVersion, "?"), transportLabel(d.Transport))
}

func (a *nativeApp) buildDeviceRow() {
	ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
		sel := ui.SelectBase(&a.selectedUDID)
		sel.Trigger.Style(
			s.Grow(1), s.MinWidth(0), s.Height(34), s.Padding(0, 10), s.Gap(7), s.Radius(10),
			s.Background(pal.inputBg), border(pal.divider), s.Align(s.Center),
			s.Cursor(s.CursorPointer), s.Hover(s.BorderColor(pal.accentBorder)),
		)
		sel.Trigger.Children(func() {
			glyph(icPhone, 13, pal.muted)
			ui.Text(func() string {
				if d := a.selectedDevice(); d.UDID != "" {
					return deviceLabel(d)
				}
				if a.scanning.Get() {
					return locales.ScanningDevices()
				}
				return locales.NoDevice()
			}).Style(s.SingleLine(true), s.Grow(1), s.MinWidth(0), s.FontSize(12), s.FontWeight(500), s.TextColor(pal.text))
			glyph(icChevUD, 12, pal.muted)
		})
		sel.Popup(func(pop ui.Element) {
			glassPanel(pop, pal.glassTint, 0.2).Style(s.Margin(4, 0, 0, 0), s.Padding(4), s.Radius(12))
			ui.Dynamic(func() {
				devices := a.devices.Get()
				if len(devices) == 0 {
					searchNotice(locales.NoDevice())
					return
				}
				for _, d := range devices {
					label := deviceLabel(d)
					sel.Item(d.UDID).Label(label).Style(
						s.Padding(7, 10), s.Radius(8), s.Cursor(s.CursorPointer),
						s.Hover(s.Background(pal.surfaceHover)), s.Focused(s.Background(pal.accentSoft)),
					).Children(func() {
						ui.Text(label).Style(s.FontSize(12), s.TextColor(pal.text))
					})
				}
			})
		})
		style := s.Of(square(34), s.Radius(10), s.Background(pal.inputBg), border(pal.divider))
		iconButton(locales.WifiPairing(), icWifi, 14).Style(style).OnClick(a.openPairing)
		ui.ButtonBase().Label(locales.RefreshDevices()).Style(
			style, center(), s.Cursor(s.CursorPointer), s.Hover(s.Background(pal.surfaceHover)),
		).OnClick(a.refreshDevices).Children(func() {
			ui.Show(&a.scanning, func() {
				spin := ui.Loop(900*time.Millisecond, ui.Linear)
				ui.Icon(icRefresh).Style(square(14), s.TextColor(pal.textSub), s.Rotate(func() float32 { return spin.Get() * 360 }))
			}, func() { glyph(icRefresh, 14, pal.textSub) })
		})
	})
}
