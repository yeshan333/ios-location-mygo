package desktop

import (
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/yeshan333/ios-location-mygo/internal/device"
	"github.com/yeshan333/ios-location-mygo/internal/locales"
)

func (a *nativeApp) buildCollapsedPill() {
	glassPanel(ui.ButtonBase().Label(locales.ExpandLabel()), pal.glassPill, 0).Style(
		s.Direction(s.Horizontal), s.Position(s.Absolute), s.Top(14), s.Left(96), s.Height(32),
		s.Padding(0, 12), s.Gap(7), s.Radius(11), s.Align(s.Center), s.Cursor(s.CursorPointer),
	).
		Children(func() {
			glyph(icSidebar, 14, pal.text)
			ui.Text(locales.ExpandLabel()).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(pal.text))
			ui.Show(func() bool { return a.state.Get().Active }, func() {
				ui.Box().Style(
					square(7), s.Radius(99), s.Background(pal.green),
				)
			})
		}).OnClick(func() { a.collapsed.Set(false) })
}

func (a *nativeApp) buildInspector() {
	panel := glassPanel(ui.Column(), pal.glassTint, 0.18)
	panel.Style(
		s.Position(s.Absolute), s.Top(14), s.Left(14), s.Bottom(14), s.Width(326), s.Radius(18),
		s.Overflow(s.Clip),
	).Children(func() {
		a.buildTitleBar()
		ui.Row().Style(s.Padding(2, 16, 10, 16), s.Justify(s.SpaceBetween), s.Align(s.Center)).DragWindow().Children(func() {
			ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
				if a.icon != nil {
					ui.Image(a.icon).Style(square(28), s.Radius(7), s.Overflow(s.Clip))
				}
				ui.Text(locales.AppTitle()).Style(s.FontSize(15.5), s.FontWeight(650), s.TextColor(pal.text))
			})
			ui.DynamicOn(a.selectedDevice, connectionPill)
		})
		ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Padding(0, 14, 12, 14)).Children(func() {
			ui.Column().Style(s.Gap(11)).Children(func() {
				a.buildDeviceRow()
				a.buildSearchSection()
				a.buildTelemetryCard()
				a.buildPlacesSection()
			})
		})
		a.buildConsoleDrawer()
	})
}

func (a *nativeApp) buildTitleBar() {
	c := ui.Current()
	// Leave the native traffic lights clear and the rest of the strip draggable.
	ui.Row().Style(
		s.Height(36), s.Padding(0, 10, 0, 82), s.Gap(4), s.Justify(s.End), s.Align(s.Center),
	).DragWindow().Children(func() {
		ui.ButtonBase().Label(locales.ToggleLanguage()).Style(
			s.Height(24), s.Padding(0, 8), s.Radius(7), center(), s.Cursor(s.CursorPointer),
			s.Hover(s.Background(pal.surfaceHover)),
		).Children(func() {
			ui.Text(locales.LangBtn()).Style(s.FontSize(11), s.FontWeight(650), s.TextColor(pal.textSub))
		}).OnClick(func() {
			next := "zh-Hans"
			if locales.Current() == "zh-Hans" {
				next = "en"
			}
			mygo.App.SetLocale(next)
		})
		iconButton(locales.ProxyTitle(), icSettings, 15).Tooltip(locales.ProxyTitle() + "  ⌘,").OnClick(a.openProxySettings)
		ui.DynamicOn(func() bool { return c.Theme().Dark }, func(dark bool) {
			icon, source := icMoon, mygo.ThemeDark
			if dark {
				icon, source = icSun, mygo.ThemeLight
			}
			iconButton(locales.ToggleTheme(), icon, 14).OnClick(func() { mygo.Theme.SetSource(source) })
		})
		iconButton(locales.CollapsePanel(), icSidebar, 14).OnClick(func() { a.collapsed.Set(true) })
	})
}

func connectionPill(d device.Device) {
	label, icon := locales.Offline(), icOffline
	bg, fg, line := pal.surface, pal.muted, pal.divider
	if d.UDID != "" {
		label, icon = transportLabel(d.Transport), icUSB
		if d.Transport == "wifi" {
			icon = icWifi
		}
		if d.Transport == "usb+wifi" {
			label = "USB + Wi-Fi"
		}
		bg, fg, line = pal.greenSoft, pal.green, pal.green.Alpha(0.32)
	}
	ui.Row().Style(
		s.Height(24), s.Padding(0, 10), s.Gap(5), s.Radius(999), s.Background(bg), border(line),
		s.Align(s.Center),
	).Children(func() {
		ui.Box().Style(square(6), s.Radius(99), s.Background(fg))
		glyph(icon, 12, fg)
		ui.Text(label).Style(s.FontSize(11.5), s.FontWeight(600), s.TextColor(fg))
	})
}
