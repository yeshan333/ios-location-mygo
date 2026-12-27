package maps

import (
	"math"

	"github.com/yeshan333/ios-location-mygo/internal/geo"
)

// Camera keeps the user's requested layer and WGS-84 point independent of tile failures.
type Camera struct {
	Lat, Lng, Zoom                  float64
	Choice, Layer                   Layer
	Dragging, Fallback, Unavailable bool
}

func (a *Camera) Select(layer Layer) {
	a.Choice = layer
	a.Zoom = min(a.Zoom, float64(layer.MaxZoom()))
}

func (a *Camera) Display(lat, lng float64) (float64, float64) {
	if a.Layer.IsGCJ() {
		return geo.WGSToGCJ(lat, lng)
	}
	return lat, lng
}

func (a *Camera) WGS(lat, lng float64) (float64, float64) {
	if a.Layer.IsGCJ() {
		return geo.GCJToWGS(lat, lng)
	}
	return lat, lng
}

func (a *Camera) Jump(lat, lng, minZoom float64) {
	a.Lat = geo.ClampLatitude(lat)
	a.Lng = lng
	if a.Zoom < minZoom {
		a.Zoom = minZoom
	}
	if maxZ := float64(a.Choice.MaxZoom()); a.Zoom > maxZ {
		a.Zoom = maxZ
	}
}

func (a *Camera) ZoomAround(mx, my, width, height, deltaZoom float64) {
	maxZ := float64(a.Choice.MaxZoom())
	oldZoom := a.Zoom
	newZoom := oldZoom + deltaZoom
	if newZoom < 2.5 {
		newZoom = 2.5
	}
	if newZoom > maxZ {
		newZoom = maxZ
	}
	if math.Abs(newZoom-oldZoom) < 1e-4 {
		return
	}
	cx := width * 0.5
	cy := height * 0.5
	offX := mx - cx
	offY := my - cy

	dlat, dlng := a.Display(a.Lat, a.Lng)
	oldWX, oldWY := geo.WorldPixels(dlat, dlng, oldZoom)
	cLat, cLng := geo.FromWorldPixels(oldWX+offX, oldWY+offY, oldZoom)
	newCWX, newCWY := geo.WorldPixels(cLat, cLng, newZoom)
	nLat, nLng := geo.FromWorldPixels(newCWX-offX, newCWY-offY, newZoom)
	a.Zoom = newZoom
	a.Lat, a.Lng = a.WGS(nLat, nLng)
}
