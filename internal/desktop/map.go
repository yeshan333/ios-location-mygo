package desktop

import (
	"fmt"
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/yeshan333/ios-location-mygo/internal/geo"
	"github.com/yeshan333/ios-location-mygo/internal/locales"
	"github.com/yeshan333/ios-location-mygo/internal/maps"
)

func googleLang() string {
	if locales.Current() == "zh-Hans" {
		return "zh-CN"
	}
	return "en"
}

func (a *nativeApp) setCamera(cam maps.Camera) {
	if size := a.windowSize; a.tiles != nil && size.Width > 0 && size.Height > 0 {
		cam.Resolve(a.tiles, googleLang(), float64(size.Width), float64(size.Height))
	}
	if a.camera.Peek() != cam {
		a.camera.Set(cam)
	}
	if a.canvas.Valid() {
		a.canvas.Repaint()
	}
}

func (a *nativeApp) refreshMap() { a.setCamera(a.camera.Peek()) }
func (a *nativeApp) jumpToWGS(lat, lng, minZoom float64) {
	cam := a.camera.Peek()
	cam.Jump(lat, lng, minZoom)
	a.setCamera(cam)
}

func (a *nativeApp) zoomAround(x, y float32, dz float64) {
	cam := a.camera.Peek()
	cam.ZoomAround(float64(x), float64(y), float64(a.windowSize.Width), float64(a.windowSize.Height), dz)
	a.setCamera(cam)
}

func (a *nativeApp) buildMapCanvas() {
	size := ui.Current().Size()
	a.canvas = ui.Box().Style(s.Position(s.Absolute), s.Width(s.Fill), s.Height(s.Fill), s.Cursor(func() s.CursorShape {
		if a.camera.Get().Dragging {
			return s.CursorGrabbing
		}
		return s.CursorGrab
	})).Draw(a.drawMap).OnPointer(a.mapPointer).OnScroll(func(ev ui.ScrollEvent) bool {
		dz := -float64(ev.DY) / 100
		if ev.Precise {
			dz /= 2
		}
		a.zoomAround(ev.X, ev.Y, dz)
		return true
	}).OnPinch(func(ev ui.Pinch) {
		if ev.Scale > 0 {
			a.zoomAround(ev.X, ev.Y, math.Log2(float64(ev.Scale)))
		}
	})
	ui.Watch(size.Get, func(sz, _ ui.Size) {
		a.windowSize = sz
		a.refreshMap()
	})
	ui.Effect(func() {
		a.state.Get()
		a.canvas.Repaint()
	})
}

func (a *nativeApp) drawMap(p *ui.Painter, r ui.Rect) {
	cam, state := a.camera.Peek(), a.state.Peek()
	tlWX, tlWY := a.tiles.Draw(p, r, cam, googleLang())

	// Locked location beacon
	if state.Active {
		ldLat, ldLng := cam.Display(state.Latitude, state.Longitude)
		lwx, lwy := geo.WorldPixels(ldLat, ldLng, cam.Zoom)
		lx := r.X + float32(lwx-tlWX)
		ly := r.Y + float32(lwy-tlWY)
		if lx >= r.X-30 && lx <= r.X+r.W+30 && ly >= r.Y-30 && ly <= r.Y+r.H+30 {
			halo := (&ui.Path{}).Circle(lx, ly, 18)
			p.FillPath(halo, s.RGBA(0, 122, 255, 0.24))
			ring := (&ui.Path{}).Circle(lx, ly, 8.5)
			p.FillPath(ring, s.RGB(255, 255, 255))
			core := (&ui.Path{}).Circle(lx, ly, 6.2)
			p.FillPath(core, s.RGB(0, 122, 255))
		}
	}

	// Center precision reticle crosshair
	cx := r.X + r.W*0.5
	cy := r.Y + r.H*0.5
	rad := float32(10.0)
	if cam.Dragging && a.dragMoved {
		rad = 12.0
	}
	blue := s.RGB(0, 122, 255)
	whiteHalo := s.RGBA(255, 255, 255, 0.82)

	ring := (&ui.Path{}).Circle(cx, cy, rad)
	p.StrokePath(ring, 3.2, whiteHalo)
	p.StrokePath(ring, 1.8, blue)

	tick := float32(8.0)
	gap := rad + 1.0
	p.Line(cx, cy-gap-tick, cx, cy-gap, 2.0, blue)
	p.Line(cx, cy+gap, cx, cy+gap+tick, 2.0, blue)
	p.Line(cx-gap-tick, cy, cx-gap, cy, 2.0, blue)
	p.Line(cx+gap, cy, cx+gap+tick, cy, 2.0, blue)

	dotOuter := (&ui.Path{}).Circle(cx, cy, 3.2)
	p.FillPath(dotOuter, s.RGB(255, 255, 255))
	dotInner := (&ui.Path{}).Circle(cx, cy, 2.1)
	p.FillPath(dotInner, blue)
}

func (a *nativeApp) mapPointer(ev ui.PointerEvent) {
	if ev.Button != 0 && ev.Kind != ui.PointerCancel {
		return
	}
	cam := a.camera.Peek()
	switch ev.Kind {
	case ui.PointerPress:
		a.clearSearch()
		cam.Dragging = true
		a.dragMoved = false
		a.dragStart = ui.Point{X: ev.X, Y: ev.Y}
		lat, lng := cam.Display(cam.Lat, cam.Lng)
		a.dragWorld[0], a.dragWorld[1] = geo.WorldPixels(lat, lng, cam.Zoom)
	case ui.PointerMove:
		if !cam.Dragging {
			return
		}
		dx, dy := float64(ev.X-a.dragStart.X), float64(ev.Y-a.dragStart.Y)
		if math.Abs(dx) > 3 || math.Abs(dy) > 3 {
			a.dragMoved = true
		}
		cam.Lat, cam.Lng = cam.WGS(geo.FromWorldPixels(a.dragWorld[0]-dx, a.dragWorld[1]-dy, cam.Zoom))
	case ui.PointerRelease, ui.PointerCancel:
		if !cam.Dragging {
			return
		}
		cam.Dragging = false
		if ev.Kind == ui.PointerRelease && !a.dragMoved {
			dx, dy := float64(ev.X-a.windowSize.Width/2), float64(ev.Y-a.windowSize.Height/2)
			cam.Lat, cam.Lng = cam.WGS(geo.FromWorldPixels(a.dragWorld[0]+dx, a.dragWorld[1]+dy, cam.Zoom))
		}
	default:
		return
	}
	a.setCamera(cam)
}

func (a *nativeApp) copyCoords() {
	cam := a.camera.Peek()
	txt := fmt.Sprintf("%.6f, %.6f", cam.Lat, cam.Lng)
	c := ui.Current()
	c.WriteClipboardThen(txt, func(err error) {
		if err != nil {
			c.Toast(locales.AddressCopyError())
			return
		}
		if a.resetCopy != nil {
			a.resetCopy()
		}
		a.copied.Set(true)
		a.resetCopy = c.After(1500*time.Millisecond, func() { a.copied.Set(false) })
		c.Toast(locales.CopiedToast(txt))
	})
}
