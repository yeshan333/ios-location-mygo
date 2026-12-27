package maps

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Draw only queues visible tiles. The same viewport calculation is used to
// project a locked location and to decide which provider is still usable.
func (tm *TileManager) Draw(p *ui.Painter, r ui.Rect, cam Camera, lang string) (float64, float64) {
	w := float64(r.W)
	h := float64(r.H)
	if w <= 1 || h <= 1 {
		return 0, 0
	}

	v := viewport(cam.Layer, lang, cam.Lat, cam.Lng, cam.Zoom, w, h)
	tlWX, tlWY := v.left, v.top
	size := float32(v.pitch) + 0.6
	// Probe the center before fanning out. A missing coverage response
	// or a rejected API key should cost one request, not a screenful.
	ready := tm.tile(v.center, !cam.Unavailable) != nil
	for y := v.minY; y <= v.maxY; y++ {
		for x := v.minX; x <= v.maxX; x++ {
			key := v.key(x, y)
			dst := ui.Rect{X: r.X + float32(float64(x)*v.pitch-tlWX), Y: r.Y + float32(float64(y)*v.pitch-tlWY), W: size, H: size}
			if bm := tm.tile(key, ready && !cam.Unavailable); bm != nil {
				p.Image(bm, dst, ui.FillBox)
			} else {
				p.Fill(dst, s.RGBA(130, 148, 168, 0.08), 0)
			}
			if cam.Layer.hasOverlay() && ready {
				key.overlay = true
				if bm := tm.tile(key, !cam.Unavailable); bm != nil {
					p.Image(bm, dst, ui.FillBox)
				}
			}
		}
	}
	return tlWX, tlWY
}

// CenterReady reports whether the current map has a usable center tile.
func (tm *TileManager) CenterReady(cam Camera, lang string) bool {
	k := viewport(cam.Layer, lang, cam.Lat, cam.Lng, cam.Zoom, 1, 1).center
	return tm.tile(k, false) != nil
}
