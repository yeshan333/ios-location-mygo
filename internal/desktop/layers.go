package desktop

import (
	_ "embed"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/yeshan333/ios-location-mygo/internal/geo"
	"github.com/yeshan333/ios-location-mygo/internal/locales"
	"github.com/yeshan333/ios-location-mygo/internal/maps"
)

//go:embed assets/maptiler-logo.svg
var mapTilerLogoData []byte

var mapTilerLogo = ui.MustParseSVG(mapTilerLogoData)

func (a *nativeApp) chooseLayer(layer maps.Layer) {
	a.layerMenuOpen.Set(false)
	if layer.NeedsKey() && !a.network.HasMapKey() {
		a.openProxySettings()
		if d := a.proxyDialog.Peek(); d != nil {
			d.resetCheck()
			d.requestedLayer = layer
			d.page.Set(1)
		}
		return
	}
	cam := a.camera.Peek()
	cam.Select(layer)
	a.setCamera(cam)
}

func (a *nativeApp) buildLayerBar() {
	ui.Column().Style(s.Position(s.Absolute), s.Top(14), s.Right(14), s.Gap(6), s.Align(s.End)).Children(func() {
		glassPanel(ui.Row(), pal.glassPill, 0).Style(s.Padding(4), s.Gap(2), s.Radius(13), s.Align(s.Center)).Children(func() {
			ui.DynamicOn(func() bool { return a.camera.Get().Choice.Satellite() }, func(satellite bool) {
				a.layerButton(locales.LayerStreet(), !satellite, maps.LayerAuto)
				a.layerButton(locales.LayerSatellite(), satellite, maps.LayerAutoSat)
			})
			ui.Box().Style(s.Width(1), s.Height(16), s.Background(pal.divider))
			a.buildLayerMenu()
		})
		ui.DynamicOn(a.layerNotice, a.buildLayerNotice)
	})
}

func (a *nativeApp) layerButton(label string, active bool, layer maps.Layer) {
	btn := ui.ButtonBase().Label(label).Style(s.Height(28), s.Padding(0, 12), s.Radius(9), center(), s.Cursor(s.CursorPointer))
	fg := pal.text
	if active {
		btn.Style(s.Background(pal.accent))
		fg = s.RGB(255, 255, 255)
	} else {
		btn.Style(s.Hover(s.Background(pal.surfaceHover))).OnClick(func() { a.chooseLayer(layer) })
	}
	btn.Children(func() { ui.Text(label).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(fg)) })
}

func (a *nativeApp) buildLayerMenu() {
	trigger := ui.ButtonBase().Label(locales.LayerSource()).Style(
		s.Direction(s.Horizontal), s.MinWidth(154), s.Height(28), s.Radius(9), s.Padding(0, 9),
		s.Gap(7), s.Align(s.Center), s.Cursor(s.CursorPointer),
		s.Hover(s.Background(pal.surfaceHover)),
	)
	trigger.Children(func() {
		ui.Text(func() string {
			cam := a.camera.Get()
			label := cam.Choice.Label()
			if cam.Choice == maps.LayerAuto || cam.Choice == maps.LayerAutoSat {
				label += " · " + cam.Layer.Label()
			}
			return label
		}).Style(s.FontSize(12), s.FontWeight(550), s.TextColor(pal.text))
		spacer()
		glyph(icChevUD, 12, pal.textSub)
	}).OnClick(func() { a.layerMenuOpen.Set(!a.layerMenuOpen.Peek()) })
	ui.PopoverBase(trigger, &a.layerMenuOpen, func(panel ui.Element) {
		glassPanel(panel, pal.glassTint, 0.2).Style(s.Width(190), s.Margin(7, 0, 0, 0), s.Gap(2), s.Padding(5), s.Radius(14))
		choice := a.camera.Peek().Choice
		layers := maps.StreetLayers
		if choice.Satellite() {
			layers = maps.SatelliteLayers
		}
		for _, layer := range layers {
			item := ui.ButtonBase().Label(layer.Label()).Style(
				s.Direction(s.Horizontal), s.Height(30), s.Gap(6), s.Padding(0, 9), s.Align(s.Center),
				s.Radius(8), s.Cursor(s.CursorPointer), s.Hover(s.Background(pal.surfaceHover)),
			)
			if layer == choice {
				item.Style(s.Background(pal.accentSoft))
			}
			item.Children(func() {
				ui.Text(layer.Label()).Style(s.FontSize(12), s.FontWeight(550), s.TextColor(pal.text))
				spacer()
				if layer == choice {
					glyph(icCheck, 13, pal.accent)
				} else if layer.NeedsKey() && !a.network.HasMapKey() {
					ui.Text(locales.KeySetup()).Style(s.FontSize(10.5), s.TextColor(pal.textSub))
				}
			}).OnClick(func() { a.chooseLayer(layer) })
		}
	})
}

type layerNotice struct {
	message        string
	retry, offline bool
}

func (a *nativeApp) layerNotice() layerNotice {
	cam := a.camera.Get()
	switch {
	case cam.Unavailable:
		return layerNotice{locales.LayerUnavailable(), true, true}
	case !cam.Fallback:
		return layerNotice{}
	case cam.Choice == maps.LayerUSGS && !geo.InRegion("USA", cam.Lat, cam.Lng):
		return layerNotice{message: locales.UsOnly(cam.Layer.Label())}
	default:
		return layerNotice{message: locales.LayerFallback(cam.Layer.Label()), retry: true}
	}
}

func (a *nativeApp) buildLayerNotice(notice layerNotice) {
	if notice.message == "" {
		return
	}
	if notice.offline {
		c := ui.Current()
		var tick, cancel func()
		tick = func() {
			cancel = c.After(30*time.Second, tick)
			a.refreshMap()
		}
		cancel = c.After(30*time.Second, tick)
		ui.OnCleanup(func() { cancel() })
	}
	glassPanel(ui.Row(), pal.glassPill, 0).Style(s.Gap(8), s.Padding(5, 10), s.Radius(10), s.Align(s.Center)).Children(func() {
		ui.Text(notice.message).Style(s.FontSize(11.5), s.FontWeight(500), s.TextColor(pal.text))
		if notice.retry {
			ui.ButtonBase().Label(locales.LayerRetry()).Style(s.Padding(2, 4), s.Cursor(s.CursorPointer)).Children(func() {
				ui.Text(locales.SearchRetry()).Style(s.FontSize(11.5), s.FontWeight(600), s.TextColor(pal.accent))
			}).OnClick(func() {
				a.tiles.Reset(false)
				a.refreshMap()
			})
		}
	})
}

const osmCopyright = "https://www.openstreetmap.org/copyright"
const mapTilerCopyright = "https://www.maptiler.com/copyright/"

func credit(label, link string, fg s.Color) {
	c := ui.Current()
	ui.ButtonBase().Label(label).Style(s.Cursor(s.CursorPointer)).Children(func() {
		ui.Text(label).Style(s.FontSize(10.5), s.TextColor(fg))
	}).OnClick(func() { c.OpenURL(link) })
}

func (a *nativeApp) buildAttribution() {
	ui.DynamicOn(func() maps.Layer { return a.camera.Get().Layer }, func(layer maps.Layer) {
		if layer.NeedsKey() {
			c := ui.Current()
			left := func() float32 {
				if a.collapsed.Get() {
					return 10
				}
				return 350
			}
			ui.ButtonBase().Label("MapTiler").Style(
				s.Position(s.Absolute), s.Bottom(5), s.Left(left), s.Cursor(s.CursorPointer),
			).Children(func() {
				ui.Image(mapTilerLogo).Style(s.Width(67), s.Height(20))
			}).OnClick(func() { c.OpenURL("https://www.maptiler.com/") })
		}
		ui.Row().Style(
			s.Position(s.Absolute), s.Bottom(4), s.Right(10), s.Padding(2, 6), s.Gap(6),
			s.Radius(5), s.Align(s.Center), s.Background(s.RGBA(255, 255, 255, 0.9)),
		).Children(func() {
			fg := s.RGB(36, 50, 66)
			switch layer {
			case maps.LayerMapTiler, maps.LayerMapTilerSat:
				credit(layer.Attribution(), mapTilerCopyright, fg)
				credit(maps.LayerOSM.Attribution(), osmCopyright, fg)
			case maps.LayerOSM:
				credit(layer.Attribution(), osmCopyright, fg)
			case maps.LayerUSGS:
				credit(layer.Attribution(), "https://basemap.nationalmap.gov/arcgis/rest/services/USGSImageryOnly/MapServer", fg)
			default:
				ui.Text(layer.Attribution()).Style(s.FontSize(10.5), s.TextColor(fg))
			}
		})
	})
}

func buildSearchCredit(source string) {
	ui.Row().Style(s.Padding(5, 8), s.Gap(6), s.Align(s.Center)).Children(func() {
		if source == "MapTiler" {
			credit("© MapTiler", mapTilerCopyright, pal.textSub)
		} else {
			ui.Text(source).Style(s.FontSize(10.5), s.TextColor(pal.textSub))
		}
		credit(maps.LayerOSM.Attribution(), osmCopyright, pal.textSub)
	})
}
