package desktop

import (
	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type palette struct {
	canvasBg     s.Color
	glassTint    s.Color
	glassPill    s.Color
	panelBorder  s.Color
	cardBg       s.Color
	inputBg      s.Color
	surface      s.Color
	surfaceHover s.Color
	divider      s.Color
	text         s.Color
	textSub      s.Color
	muted        s.Color
	accent       s.Color
	accentSoft   s.Color
	accentBorder s.Color
	green        s.Color
	greenSoft    s.Color
	red          s.Color
	redSoft      s.Color
	amber        s.Color
	logBg        s.Color
}

var pal = palette{
	canvasBg:     s.LightDark(s.RGB(232, 238, 245), s.RGB(22, 22, 24)),
	glassTint:    s.LightDark(s.RGBA(250, 250, 254, 0.48), s.RGBA(20, 20, 24, 0.56)),
	glassPill:    s.LightDark(s.RGBA(250, 250, 254, 0.45), s.RGBA(20, 20, 24, 0.52)),
	panelBorder:  s.LightDark(s.RGBA(0, 0, 0, 0.11), s.RGBA(255, 255, 255, 0.16)),
	cardBg:       s.LightDark(s.RGBA(0, 0, 0, 0.04), s.RGBA(255, 255, 255, 0.06)),
	inputBg:      s.LightDark(s.RGBA(0, 0, 0, 0.065), s.RGBA(0, 0, 0, 0.34)),
	surface:      s.LightDark(s.RGBA(0, 0, 0, 0.055), s.RGBA(255, 255, 255, 0.09)),
	surfaceHover: s.LightDark(s.RGBA(0, 0, 0, 0.10), s.RGBA(255, 255, 255, 0.16)),
	divider:      s.LightDark(s.RGBA(0, 0, 0, 0.10), s.RGBA(255, 255, 255, 0.12)),
	text:         s.LightDark(s.RGB(24, 24, 28), s.RGB(248, 248, 250)),
	textSub:      s.LightDark(s.RGB(64, 64, 70), s.RGB(228, 228, 234)),
	muted:        s.LightDark(s.RGB(102, 102, 112), s.RGB(186, 188, 198)),
	accent:       s.LightDark(s.RGB(0, 122, 255), s.RGB(10, 132, 255)),
	accentSoft:   s.LightDark(s.RGBA(0, 122, 255, 0.14), s.RGBA(10, 132, 255, 0.24)),
	accentBorder: s.LightDark(s.RGBA(0, 122, 255, 0.38), s.RGBA(10, 132, 255, 0.50)),
	green:        s.LightDark(s.RGB(28, 178, 62), s.RGB(64, 224, 104)),
	greenSoft:    s.LightDark(s.RGBA(40, 205, 65, 0.16), s.RGBA(48, 209, 88, 0.22)),
	red:          s.LightDark(s.RGB(235, 50, 40), s.RGB(255, 79, 68)),
	redSoft:      s.LightDark(s.RGBA(255, 59, 48, 0.14), s.RGBA(255, 69, 58, 0.20)),
	amber:        s.LightDark(s.RGB(235, 138, 0), s.RGB(255, 169, 20)),
	logBg:        s.LightDark(s.RGBA(242, 242, 247, 0.88), s.RGBA(12, 12, 14, 0.78)),
}

func border(color s.Color) s.Attr { return s.Of(s.BorderWidth(1), s.BorderColor(color)) }
func center() s.Attr              { return s.Of(s.Align(s.Center), s.Justify(s.Center)) }
func square(size float32) s.Attr  { return s.Of(s.Width(size), s.Height(size)) }
func spacer()                     { ui.Box().Style(s.Grow(1)) }
func glyph(icon *ui.SVG, size float32, color s.Color) {
	ui.Icon(icon).Style(square(size), s.TextColor(color))
}

func iconButton(label string, icon *ui.SVG, size float32) ui.Element {
	return ui.ButtonBase().Label(label).Tooltip(label).Style(
		square(27), s.Radius(7), center(), s.Hover(s.Background(pal.surfaceHover)),
		s.Cursor(s.CursorPointer),
	).Children(func() { glyph(icon, size, pal.textSub) })
}

func actionButton(title string, primary bool) ui.Element {
	bg, fg := pal.surface, pal.text
	hover := pal.surfaceHover
	if primary {
		bg, fg = pal.accent, s.RGB(255, 255, 255)
		hover = pal.accent.Alpha(0.86)
	}
	return ui.ButtonBase().Label(title).Style(
		s.Height(30), s.Padding(0, 12), s.Radius(8), center(), s.Cursor(s.CursorPointer),
		s.Background(bg), s.Hover(s.Background(hover)),
	).Children(func() {
		ui.Text(title).Style(s.FontSize(12), s.FontWeight(550), s.TextColor(fg))
	})
}

func glassPanel(el ui.Element, tint s.Color, clarity float32) ui.Element {
	c := ui.Current()
	return el.MaterialFunc(func() ui.Material { return glass.Glass{Tint: c.Theme().Resolve(tint), Clarity: clarity} }).Style(border(pal.panelBorder))
}

func panelStyle(panel ui.Element, title string, width float32) ui.Element {
	return glassPanel(panel.Label(title), pal.glassTint, 0.2).Style(s.Width(width), s.Padding(18), s.Gap(10), s.Radius(18))
}

func inputStyle() s.Attr {
	return s.Of(s.Height(34), s.Radius(9), s.Background(pal.inputBg), border(pal.divider), s.FontSize(13))
}
