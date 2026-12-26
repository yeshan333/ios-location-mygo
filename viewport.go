package main

import (
	"math"
	"time"
)

// Use identical tile bounds for failure detection and drawing. In particular,
// the center key has to be recomputed after a GCJ-02 / WGS-84 layer switch.
type tileViewport struct {
	center                 tileKey
	pitch, left, top       float64
	minX, maxX, minY, maxY int
}

func viewport(layer MapLayer, lang string, lat, lng, zoom, w, h float64) tileViewport {
	if layer.isGCJ() {
		lat, lng = wgsToGCJ(lat, lng)
	}
	z := max(2, min(int(math.Floor(zoom)), layer.maxZoom()))
	n := 1 << z
	pitch := tileSize * math.Exp2(zoom-float64(z))
	cx, cy := latLngToWorldPx(lat, lng, zoom)
	left, top := cx-w/2, cy-h/2
	v := tileViewport{
		center: tileKey{layer: layer, lang: lang, z: z}.canonical(),
		left:   left, top: top, pitch: pitch,
		minX: int(math.Floor(left / pitch)), maxX: int(math.Ceil((left+w)/pitch)) - 1,
		minY: max(0, int(math.Floor(top/pitch))), maxY: min(n-1, int(math.Ceil((top+h)/pitch))-1),
	}
	v.center = v.key(int(math.Floor(cx/pitch)), max(0, min(n-1, int(math.Floor(cy/pitch)))))
	return v
}

func (v tileViewport) key(x, y int) tileKey {
	k := v.center
	n := 1 << k.z
	k.x, k.y = ((x%n)+n)%n, y
	return k
}

func (v tileViewport) contains(k tileKey) bool {
	if k.layer != v.center.layer || k.lang != v.center.lang || k.z != v.center.z || k.y < v.minY || k.y > v.maxY {
		return false
	}
	n := 1 << k.z
	return ((k.x-v.minX)%n+n)%n <= v.maxX-v.minX
}

// Prefer the center, then consider the rest of the visible base map. An
// isolated failure on the edge or a missing overlay shouldn't flip providers.
func (tm *TileManager) availableLocked(v tileViewport, now time.Time) bool {
	if tm.failedLocked(v.center, now) {
		return false
	}
	if len(tm.failed) == 0 && len(tm.blocked) == 0 {
		return true
	}
	missing := 0
	for y := v.minY; y <= v.maxY; y++ {
		for x := v.minX; x <= v.maxX; x++ {
			if tm.failedLocked(v.key(x, y), now) {
				missing++
			}
		}
	}
	return missing < 2 || missing*3 < (v.maxX-v.minX+1)*(v.maxY-v.minY+1)
}

func (a *nativeApp) resolveLayer(w, h float64) {
	lang := a.googleLang()
	tm := a.tiles
	tm.mu.Lock()
	defer tm.mu.Unlock()
	if a.dragging {
		tm.focusLocked(viewport(a.layer, lang, a.wgsLat, a.wgsLng, a.zoom, w, h))
		return // keep the drag origin and its projection together
	}
	choices := a.choice.candidates(a.wgsLat, a.wgsLng, a.svc.network.mapTilerKey() != "")
	now := time.Now()
	a.layer, a.mapUnavailable = choices[0], true
	for _, l := range choices {
		v := viewport(l, lang, a.wgsLat, a.wgsLng, a.zoom, w, h)
		if tm.availableLocked(v, now) {
			a.layer, a.mapUnavailable = l, false
			break
		}
	}
	a.mapFallback = a.layer != choices[0] || (a.choice != LayerAuto && a.choice != LayerAutoSat && a.choice != a.layer)
	tm.focusLocked(viewport(a.layer, lang, a.wgsLat, a.wgsLng, a.zoom, w, h))
}
