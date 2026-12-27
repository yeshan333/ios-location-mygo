package desktop

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/yeshan333/ios-location-mygo/internal/locales"
)

func (a *nativeApp) buildMapControls() {
	ui.Column().Style(s.Position(s.Absolute), s.Bottom(36), s.Right(14), s.Gap(8)).Children(func() {
		rec := glassPanel(ui.ButtonBase().Label(locales.Recenter()), pal.glassPill, 0.2).Style(
			square(36), center(), s.Radius(12), s.Cursor(s.CursorPointer),
		)
		rec.Children(func() {
			ui.Icon(icTeleport).Style(square(15), s.TextColor(func() s.Color {
				if a.state.Get().Active {
					return pal.accent
				}
				return pal.text
			}))
		})
		rec.OnClick(func() {
			st := a.state.Peek()
			if !st.Active {
				a.toast(locales.RecenterNone())
				return
			}
			a.jumpToWGS(st.Latitude, st.Longitude, 15)
			a.toast(locales.RecenterOk())
		})
		glassPanel(ui.Column(), pal.glassPill, 0.2).Style(s.Radius(12), s.Overflow(s.Clip)).Children(func() {
			zoom := func(label string, icon *ui.SVG, delta float64) {
				iconButton(label, icon, 15).Style(square(36), s.Radius(0)).OnClick(func() {
					cam := a.camera.Peek()
					cam.Zoom = max(2.5, min(cam.Zoom+delta, float64(cam.Choice.MaxZoom())))
					a.setCamera(cam)
				})
			}
			zoom(locales.ZoomIn(), icPlus, 1)
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(pal.divider))
			zoom(locales.ZoomOut(), icMinus, -1)
		})
	})
}

func (a *nativeApp) buildBottomHUD() {
	size := ui.Current().Size()
	left := func() float32 {
		if a.collapsed.Get() {
			return 0
		}
		return max(0, min(340, 1050-size.Get().Width))
	}
	ui.Row().Style(
		s.Position(s.Absolute), s.Bottom(30), s.Left(left), s.Right(0), s.Justify(s.Center),
	).PassThrough(true).Children(func() {
		hud := glassPanel(ui.ButtonBase().Label(locales.CopyWGS()), pal.glassPill, 0.2)
		hud.Style(
			s.Direction(s.Horizontal), s.Height(32), s.Padding(0, 13), s.Gap(8), s.Radius(999),
			s.Align(s.Center), s.Cursor(s.CursorPointer),
		).Children(func() {
			ui.Box().Style(s.Padding(2, 6), s.Radius(999), s.Background(pal.accentSoft)).Children(func() {
				ui.Text("WGS-84").Style(s.FontSize(9.5), s.FontWeight(700), s.TextColor(pal.accent))
			})
			ui.Text(func() string {
				cam := a.camera.Get()
				return fmt.Sprintf("%.5f, %.5f", cam.Lat, cam.Lng)
			}).Style(
				s.Font("monospace"), s.FontSize(12), s.FontWeight(600), s.TextColor(pal.text),
			)
			ui.Box().Style(s.Width(1), s.Height(13), s.Background(pal.divider))
			ui.Text(func() string { return a.camera.Get().Layer.Label() }).Style(
				s.FontSize(11), s.FontWeight(550), s.TextColor(pal.textSub),
			)
		}).OnClick(a.copyCoords)
	})
}
