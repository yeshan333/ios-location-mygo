package main

import (
	_ "embed"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
	"ios-location-mygo/locales"
)

//go:embed assets/maptiler-logo.svg
var mapTilerLogoData []byte

var mapTilerLogo = ui.MustParseSVG(mapTilerLogoData)

func (a *nativeApp) chooseLayer(layer MapLayer) {
	a.layerMenuOpen = false
	if layer.needsKey() && a.svc.network.mapTilerKey() == "" {
		a.openProxySettings()
		if d := a.proxyDialog; d != nil {
			d.resetCheck()
			d.page = 1
			d.requestedLayer = layer
		}
		return
	}
	a.choice = layer
	a.zoom = min(a.zoom, float64(layer.maxZoom()))
}

func (a *nativeApp) buildLayerBar(c *ui.Context, pal palette) {
	ui.Column(c).Absolute().Top(14).Right(14).Gap(6).AlignItems(ui.End).Children(func() {
		ui.Row(c).Padding(4).Gap(2).Radius(13).AlignItems(ui.Center).
			Material(glass.Glass{Tint: pal.glassPill}).Border(1, pal.panelBorder).Children(func() {
			for i, label := range []string{locales.LayerStreet(), locales.LayerSatellite()} {
				active := a.choice.satellite() == (i == 1)
				btn := ui.ButtonBase(c).Label(label).Height(28).Padding(0, 12).Radius(9).Center().Cursor(ui.CursorPointer)
				fg := pal.text
				if active {
					btn.Background(pal.accent)
					fg = ui.RGB(255, 255, 255)
				} else if btn.Hovered() {
					btn.Background(pal.surfaceHover)
				}
				btn.Children(func() { ui.Text(c, label).FontSize(12).FontWeight(600).TextColor(fg) })
				if btn.Clicked() && !active {
					if i == 1 {
						a.chooseLayer(LayerAutoSat)
					} else {
						a.chooseLayer(LayerAuto)
					}
				}
			}
			ui.Box(c).Width(1).Height(16).Background(pal.divider)
			label := a.choice.label()
			if a.choice == LayerAuto || a.choice == LayerAutoSat {
				label += " · " + a.layer.label()
			}
			trigger := ui.ButtonBase(c).Label(locales.LayerSource()).Row().MinWidth(154).Height(28).
				Radius(9).Padding(0, 9).Gap(7).AlignItems(ui.Center).Cursor(ui.CursorPointer)
			if trigger.Hovered() || a.layerMenuOpen {
				trigger.Background(pal.surfaceHover)
			}
			trigger.Children(func() {
				ui.Text(c, label).FontSize(12).FontWeight(550).TextColor(pal.text)
				ui.Box(c).Grow(1)
				ui.Icon(c, icChevUD).Size(12, 12).TextColor(pal.textSub)
			})
			if trigger.Clicked() {
				a.layerMenuOpen = !a.layerMenuOpen
			}
			ui.PopoverBase(c, trigger, &a.layerMenuOpen, func(panel ui.Element) {
				panel.Width(190).Margin(7, 0, 0, 0).Gap(2).Padding(5).Radius(14).
					Material(glass.Glass{Tint: pal.glassTint, Clarity: 0.2}).Border(1, pal.panelBorder)
				layers := streetLayers
				if a.choice.satellite() {
					layers = satelliteLayers
				}
				for _, layer := range layers {
					item := ui.ButtonBase(c).Label(layer.label()).Row().Height(30).Gap(6).Padding(0, 9).
						AlignItems(ui.Center).Radius(8).Cursor(ui.CursorPointer)
					if item.Hovered() {
						item.Background(pal.surfaceHover)
					} else if a.choice == layer {
						item.Background(pal.accentSoft)
					}
					item.Children(func() {
						ui.Text(c, layer.label()).FontSize(12).FontWeight(550).TextColor(pal.text)
						ui.Box(c).Grow(1)
						if layer == a.choice {
							ui.Icon(c, icCheck).Size(13, 13).TextColor(pal.accent)
						} else if layer.needsKey() && a.svc.network.mapTilerKey() == "" {
							ui.Text(c, locales.KeySetup()).FontSize(10.5).TextColor(pal.textSub)
						}
					})
					if item.Clicked() {
						a.chooseLayer(layer)
					}
				}
			})
		})
		if a.mapUnavailable || a.mapFallback {
			message := locales.LayerFallback(a.layer.label())
			if a.mapUnavailable {
				message = locales.LayerUnavailable()
				c.After(30 * time.Second)
			} else if a.choice == LayerUSGS && !inRegion("USA", a.wgsLat, a.wgsLng) {
				message = locales.UsOnly(a.layer.label())
			}
			ui.Row(c).Gap(8).Padding(5, 10).Radius(10).AlignItems(ui.Center).
				Material(glass.Glass{Tint: pal.glassPill}).Border(1, pal.panelBorder).Children(func() {
				ui.Text(c, message).FontSize(11.5).FontWeight(500).TextColor(pal.text)
				if a.choice == LayerUSGS && !inRegion("USA", a.wgsLat, a.wgsLng) && !a.mapUnavailable {
					return
				}
				btn := ui.ButtonBase(c).Label(locales.LayerRetry()).Padding(2, 4).Cursor(ui.CursorPointer)
				btn.Children(func() {
					ui.Text(c, locales.SearchRetry()).FontSize(11.5).FontWeight(600).TextColor(pal.accent)
				})
				if btn.Clicked() {
					a.tiles.reset(false)
					c.Invalidate()
				}
			})
		}
	})
}

const osmCopyright = "https://www.openstreetmap.org/copyright"
const mapTilerCopyright = "https://www.maptiler.com/copyright/"

func credit(c *ui.Context, label, link string, fg ui.Color) {
	if ui.ButtonBase(c).Label(label).Cursor(ui.CursorPointer).Children(func() {
		ui.Text(c, label).FontSize(10.5).TextColor(fg)
	}).Clicked() {
		c.OpenURL(link)
	}
}

func (a *nativeApp) buildAttribution(c *ui.Context) {
	if a.layer.needsKey() {
		left := float32(350)
		if a.collapsed {
			left = 10
		}
		if ui.ButtonBase(c).Absolute().Bottom(5).Left(left).Label("MapTiler").Cursor(ui.CursorPointer).Children(func() {
			ui.Image(c, mapTilerLogo).Size(67, 20)
		}).Clicked() {
			c.OpenURL("https://www.maptiler.com/")
		}
	}
	ui.Row(c).Absolute().Bottom(4).Right(10).Padding(2, 6).Gap(6).Radius(5).
		AlignItems(ui.Center).Background(ui.RGBA(255, 255, 255, 0.9)).Children(func() {
		fg := ui.RGB(36, 50, 66)
		switch a.layer {
		case LayerMapTiler, LayerMapTilerSat:
			credit(c, a.layer.attribution(), mapTilerCopyright, fg)
			credit(c, LayerOSM.attribution(), osmCopyright, fg)
		case LayerOSM:
			credit(c, a.layer.attribution(), osmCopyright, fg)
		case LayerUSGS:
			credit(c, a.layer.attribution(), "https://basemap.nationalmap.gov/arcgis/rest/services/USGSImageryOnly/MapServer", fg)
		default:
			ui.Text(c, a.layer.attribution()).FontSize(10.5).TextColor(fg)
		}
	})
}

func buildSearchCredit(c *ui.Context, pal palette, source string) {
	ui.Row(c).Padding(5, 8).Gap(6).AlignItems(ui.Center).Children(func() {
		if source == "MapTiler" {
			credit(c, "© MapTiler", mapTilerCopyright, pal.textSub)
		} else {
			ui.Text(c, source).FontSize(10.5).TextColor(pal.textSub)
		}
		credit(c, LayerOSM.attribution(), osmCopyright, pal.textSub)
	})
}
