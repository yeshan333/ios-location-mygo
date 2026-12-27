package maps

import (
	"fmt"
	"net/url"
	"path/filepath"
	"strconv"

	"github.com/yeshan333/ios-location-mygo/internal/geo"
	"github.com/yeshan333/ios-location-mygo/internal/locales"
)

type Layer int

const (
	LayerAuto Layer = iota
	LayerAutoSat
	LayerGoogleMaps
	LayerGoogleSat
	LayerEsriStreets
	LayerAutoNavi
	LayerAutoNaviSat
	LayerOSM
	LayerUSGS
	LayerMapTiler
	LayerMapTilerSat
)

var StreetLayers = []Layer{LayerAuto, LayerGoogleMaps, LayerAutoNavi, LayerOSM, LayerEsriStreets, LayerMapTiler}
var SatelliteLayers = []Layer{LayerAutoSat, LayerGoogleSat, LayerAutoNaviSat, LayerUSGS, LayerMapTilerSat}

func (l Layer) Satellite() bool {
	return l == LayerAutoSat || l == LayerGoogleSat || l == LayerAutoNaviSat || l == LayerUSGS || l == LayerMapTilerSat
}

func (l Layer) NeedsKey() bool {
	return l == LayerMapTiler || l == LayerMapTilerSat
}

// A viewport always uses one projection and one base layer. Exhaust aerial
// options before offering a street map when no imagery is available.
func (l Layer) candidates(lat, lng float64, hasKey bool) []Layer {
	mainland := !geo.OutsideChina(lat, lng)
	var layers []Layer
	add := func(layer Layer) {
		if layer.NeedsKey() && !hasKey {
			return
		}
		if layer == LayerUSGS && !geo.InRegion("USA", lat, lng) {
			return
		}
		for _, existing := range layers {
			if existing == layer {
				return
			}
		}
		layers = append(layers, layer)
	}
	if l != LayerAuto && l != LayerAutoSat {
		add(l)
	}
	if l.Satellite() {
		if mainland {
			add(LayerAutoNaviSat)
		}
		add(LayerGoogleSat)
		add(LayerUSGS)
		add(LayerMapTilerSat)
	}
	if mainland {
		add(LayerAutoNavi)
	}
	add(LayerGoogleMaps)
	add(LayerMapTiler)
	add(LayerEsriStreets)
	add(LayerOSM)
	return layers
}

func (l Layer) IsGCJ() bool {
	return l == LayerGoogleMaps || l == LayerGoogleSat || l == LayerAutoNavi || l == LayerAutoNaviSat
}

func (l Layer) MaxZoom() int {
	switch l {
	case LayerAuto, LayerAutoSat, LayerGoogleMaps, LayerGoogleSat:
		return 20
	case LayerUSGS:
		return 16
	case LayerOSM:
		return 19
	default:
		return 18
	}
}

func (l Layer) hasOverlay() bool {
	return l == LayerAutoNaviSat
}

func (l Layer) Label() string {
	switch l {
	case LayerAuto, LayerAutoSat:
		return locales.LayerAuto()
	case LayerOSM:
		return "OpenStreetMap"
	case LayerUSGS:
		return locales.LayerUSGS()
	case LayerMapTiler:
		return "MapTiler"
	case LayerMapTilerSat:
		return locales.LayerTilerSat()
	case LayerGoogleMaps:
		return locales.LayerGmap()
	case LayerGoogleSat:
		return locales.LayerGsat()
	case LayerEsriStreets:
		return locales.LayerEsri()
	case LayerAutoNavi:
		return locales.LayerAmap()
	case LayerAutoNaviSat:
		return locales.LayerSat()
	default:
		return ""
	}
}

func (l Layer) Attribution() string {
	switch l {
	case LayerGoogleMaps:
		return "© Google Maps"
	case LayerGoogleSat:
		return "© Google Satellite"
	case LayerEsriStreets:
		return "© Esri World Street Map"
	case LayerOSM:
		return "© OpenStreetMap contributors"
	case LayerUSGS:
		return "USDA, USGS The National Map: Orthoimagery"
	case LayerMapTiler, LayerMapTilerSat:
		return "© MapTiler"
	default:
		return "© AutoNavi"
	}
}

func (l Layer) cachePrefix(lang string, overlay bool) string {
	switch l {
	case LayerGoogleMaps:
		return "gmap_" + lang
	case LayerGoogleSat:
		return "gsat_" + lang
	case LayerEsriStreets:
		return "esri"
	case LayerOSM:
		return "osm"
	case LayerUSGS:
		return "usgs_imagery"
	case LayerAutoNavi:
		return "amap"
	case LayerAutoNaviSat:
		if overlay {
			return "asat_lbl"
		}
		return "asat_img"
	default:
		return "other"
	}
}

func (n *Network) tileURL(k tileKey) string {
	z, x, y, lang, overlay := k.z, k.x, k.y, k.lang, k.overlay
	s4 := (absInt(x) + absInt(y)) % 4
	switch k.layer {
	case LayerOSM:
		return fmt.Sprintf("%s/%d/%d/%d.png", n.osmURL, z, x, y)
	case LayerUSGS:
		return fmt.Sprintf("https://basemap.nationalmap.gov/arcgis/rest/services/USGSImageryOnly/MapServer/tile/%d/%d/%d", z, y, x)
	case LayerMapTiler, LayerMapTilerSat:
		key := n.mapTilerKey()
		if key == "" {
			return ""
		}
		if k.layer == LayerMapTilerSat {
			return fmt.Sprintf("%s/tiles/satellite-v2/%d/%d/%d.jpg?key=%s", mapTilerAPI, z, x, y, url.QueryEscape(key))
		}
		return fmt.Sprintf("%s/maps/streets-v4/256/%d/%d/%d.png?key=%s", mapTilerAPI, z, x, y, url.QueryEscape(key))
	case LayerGoogleMaps:
		return fmt.Sprintf("https://mt%d.google.com/vt/lyrs=m&hl=%s&x=%d&y=%d&z=%d", s4, lang, x, y, z)
	case LayerGoogleSat:
		return fmt.Sprintf("https://mt%d.google.com/vt/lyrs=y&hl=%s&x=%d&y=%d&z=%d", s4, lang, x, y, z)
	case LayerEsriStreets:
		return fmt.Sprintf("https://server.arcgisonline.com/ArcGIS/rest/services/World_Street_Map/MapServer/tile/%d/%d/%d", z, y, x)
	case LayerAutoNavi:
		return fmt.Sprintf("https://wprd0%d.is.autonavi.com/appmaptile?x=%d&y=%d&z=%d&lang=zh_cn&size=1&scl=1&style=7", s4+1, x, y, z)
	case LayerAutoNaviSat:
		if overlay {
			return fmt.Sprintf("https://wprd0%d.is.autonavi.com/appmaptile?x=%d&y=%d&z=%d&lang=zh_cn&size=1&scl=1&style=8", s4+1, x, y, z)
		}
		return fmt.Sprintf("https://webst0%d.is.autonavi.com/appmaptile?style=6&x=%d&y=%d&z=%d", s4+1, x, y, z)
	default:
		return ""
	}
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

type tileKey struct {
	layer   Layer
	lang    string // "zh-CN" or "en" (only relevant for Google layers)
	overlay bool
	z, x, y int
}

func (k tileKey) canonical() tileKey {
	if k.layer != LayerGoogleMaps && k.layer != LayerGoogleSat {
		k.lang = ""
	}
	return k
}

func (k tileKey) diskPath(root string) string {
	return filepath.Join(
		root,
		k.layer.cachePrefix(k.lang, k.overlay),
		strconv.Itoa(k.z),
		strconv.Itoa(k.x),
		strconv.Itoa(k.y)+".tile",
	)
}
