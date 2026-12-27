package desktop

import (
	"cmp"
	"fmt"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/yeshan333/ios-location-mygo/internal/device"
	"github.com/yeshan333/ios-location-mygo/internal/locales"
)

func statusHeader(st device.State) {
	dotCol := pal.muted
	title := locales.StatusIdle()
	if st.Busy {
		dotCol = pal.amber
		title = locales.StatusSyncingTitle()
	} else if st.Active {
		dotCol = pal.green
		if st.Label != "" {
			title = locales.StatusLockedPrefix(st.Label)
		} else {
			title = locales.StatusLocked()
		}
	} else if st.Error != "" {
		dotCol = pal.red
	}

	methodLabel := ""
	if st.Active && st.Method != "" {
		switch st.Method {
		case "devicectl":
			methodLabel = locales.MethodXcode()
		case "remotepairing":
			methodLabel = locales.MethodRemote()
		default:
			methodLabel = locales.MethodWifi()
		}
	}

	ui.Row().Style(s.Justify(s.SpaceBetween), s.Align(s.Center), s.Gap(8)).Children(func() {
		ui.Row().Style(s.Gap(7), s.Align(s.Center), s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.Box().Style(s.Width(8), s.Height(8), s.Radius(99), s.Background(dotCol))
			ui.Text(title).Style(s.FontSize(13), s.FontWeight(650), s.TextColor(pal.text))
		})
		if methodLabel != "" {
			ui.Box().Style(s.Padding(2, 7), s.Radius(999), s.Background(pal.accentSoft)).Children(func() {
				ui.Text(methodLabel).Style(s.FontSize(10.5), s.FontWeight(600), s.TextColor(pal.accent))
			})
		}
	})
}

func (a *nativeApp) buildTelemetryCard() {
	ui.Column().Style(s.Padding(12), s.Gap(10), s.Radius(14), s.Background(pal.cardBg), border(pal.divider)).Children(func() {
		ui.Dynamic(func() { statusHeader(a.state.Get()) })
		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			coordinate("LAT", func() string { return fmt.Sprintf("%.5f", a.camera.Get().Lat) })
			coordinate("LNG", func() string { return fmt.Sprintf("%.5f", a.camera.Get().Lng) })
			ui.ButtonBase().Label(locales.CopyCoordinates()).Style(s.Width(34), s.Height(44), s.Radius(9), center(), s.Cursor(s.CursorPointer), s.Hover(s.Background(pal.surfaceHover)),
				s.Background(func() s.Color {
					if a.copied.Get() {
						return pal.greenSoft
					}
					return pal.inputBg
				})).OnClick(a.copyCoords).Children(func() {
				ui.Show(&a.copied, func() { glyph(icCheck, 14, pal.green) }, func() { glyph(icCopy, 14, pal.textSub) })
			})
		})
		a.buildAddressLookup()
		ui.Text(func() string { return cmp.Or(a.state.Get().Message, locales.StatusHint()) }).Style(
			s.FontSize(11.5), s.TextColor(pal.muted),
		)
		ui.DynamicOn(func() string { return a.state.Get().Error }, func(message string) {
			if message == "" {
				return
			}
			ui.Box().Style(s.Padding(6, 9), s.Radius(8), s.Background(pal.redSoft)).Children(func() {
				ui.Text(message).Style(s.FontSize(11), s.TextColor(pal.red))
			})
		})
		a.buildLocationActions()
	})
}

func coordinate(label string, value func() string) {
	ui.Column().Style(s.Grow(1), s.Padding(7, 10), s.Gap(2), s.Radius(9), s.Background(pal.inputBg)).Children(func() {
		ui.Text(label).Style(s.FontSize(9.5), s.FontWeight(650), s.TextColor(pal.muted))
		ui.Text(value).Style(s.Font("monospace"), s.FontSize(12.5), s.FontWeight(600), s.TextColor(pal.text))
	})
}

func (a *nativeApp) buildLocationActions() {
	busy := func() bool { return a.state.Get().Busy }
	button := func(label string, icon *ui.SVG, fg s.Color) ui.Element {
		return ui.ButtonBase().Label(label).Disabled(busy).Style(
			s.Direction(s.Horizontal), s.Grow(1), s.Height(36), s.Radius(10), s.Gap(6), center(),
			s.Cursor(s.CursorPointer), s.Disabled(s.Opacity(0.6)),
		).Children(func() {
			glyph(icon, 14, fg)
			ui.Text(label).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(fg))
		})
	}
	ui.Row().Style(s.Gap(8)).Children(func() {
		button(locales.BtnLock(), icTarget, s.RGB(255, 255, 255)).Style(
			s.Background(pal.accent), s.Hover(s.Background(pal.accent.Alpha(0.88))),
		).OnClick(func() {
			cam := a.camera.Peek()
			a.lockLocation(cam.Lat, cam.Lng, fmt.Sprintf("%.4f, %.4f", cam.Lat, cam.Lng))
		})
		ui.DynamicOn(func() bool { return a.state.Get().Active }, func(active bool) {
			bg, fg, line := pal.surface, pal.textSub, pal.divider
			if active {
				bg, fg, line = pal.redSoft, pal.red, pal.red.Alpha(0.35)
			}
			button(locales.BtnClear(), icReset, fg).Style(
				s.Background(bg), border(line), s.Hover(s.Background(pal.surfaceHover)),
			).OnClick(a.clearLocation)
		})
	})
}

func (a *nativeApp) buildConsoleDrawer() {
	ui.Column().Style(s.BorderColor(pal.divider), s.BorderWidth(1, 0, 0, 0)).Children(func() {
		ui.ButtonBase().Label(locales.LogsTitle()).Style(
			s.Direction(s.Horizontal), s.Height(36), s.Padding(0, 14), s.Gap(7), s.Align(s.Center),
			s.Cursor(s.CursorPointer), s.Hover(s.Background(pal.surface)),
		).Children(func() {
			glyph(icTerminal, 13, pal.muted)
			ui.Text(locales.LogsTitle()).Style(s.FontSize(11.5), s.FontWeight(600), s.TextColor(pal.muted))
			ui.Box().Style(s.Padding(0, 6), s.Radius(999), s.Background(pal.surface)).Children(func() {
				ui.Text(func() string { return strconv.Itoa(len(a.state.Get().Logs)) }).Style(
					s.FontSize(10), s.TextColor(pal.muted),
				)
			})
			spacer()
			ui.Show(&a.logOpen, func() { glyph(icChevronDn, 13, pal.muted) }, func() { glyph(icChevronUp, 13, pal.muted) })
		}).OnClick(func() { a.logOpen.Set(!a.logOpen.Peek()) })
		ui.Show(&a.logOpen, func() {
			ui.Box().Style(s.Padding(0, 12, 12, 12)).Children(func() {
				ui.ScrollView().Style(
					s.MaxHeight(120), s.Padding(8, 10), s.Radius(10), s.Background(pal.logBg),
					border(pal.divider),
				).Children(func() {
					ui.Text(func() string {
						logs := a.state.Get().Logs
						if len(logs) == 0 {
							return locales.LogsEmpty()
						}
						return strings.Join(logs[max(len(logs)-10, 0):], "\n")
					}).Style(s.Font("monospace"), s.FontSize(10.5), s.TextColor(pal.textSub))
				})
			})
		})
	})
}
