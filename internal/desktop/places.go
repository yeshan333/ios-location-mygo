package desktop

import (
	"slices"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/yeshan333/ios-location-mygo/internal/favorites"
	"github.com/yeshan333/ios-location-mygo/internal/locales"
)

type presetCity struct {
	name   func() string
	region string
	lat    float64
	lng    float64
}

var initialCity = presetCity{locales.CityLA, "US", 34.0536923, -118.2427676}

var presetCities = []presetCity{
	initialCity,
	{locales.CitySF, "US", 37.7749295, -122.4194155},
	{locales.CityTokyo, "JP", 35.6585805, 139.7454329},
	{locales.CitySG, "SG", 1.2833754, 103.8607264},
	{locales.CityLondon, "UK", 51.5007292, -0.1246254},
	{locales.CityBeijing, "CN", 39.90872, 116.39748},
}

func (a *nativeApp) reloadFavorites() {
	if a.favorites == nil {
		return
	}
	places, err := a.favorites.List()
	if err != nil {
		a.toast(err.Error())
		return
	}
	a.places.Set(places)
}

func (a *nativeApp) saveFavorite() {
	if a.favorites == nil {
		return
	}
	cam := a.camera.Peek()
	if _, err := a.favorites.Add(a.favName.Peek(), cam.Lat, cam.Lng); err != nil {
		a.toast(err.Error())
		return
	}
	a.favName.Set("")
	a.favFormOpen.Set(false)
	a.tab.Set(1)
	a.reloadFavorites()
	a.toast(locales.FavAdded())
}

func (a *nativeApp) buildPlacesSection() {
	ui.Column().Style(s.Gap(9)).Children(func() {
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			seg := ui.SegmentedBase(&a.tab)
			seg.Group.Style(s.Grow(1), s.Padding(3), s.Radius(10), s.Background(pal.inputBg), s.Gap(2)).Children(func() {
				for i, label := range []string{locales.TabCities(), locales.TabFav()} {
					seg.Segment().Label(label).Style(
						s.Direction(s.Horizontal), s.Grow(1), s.Height(26), s.Radius(7.5), s.Gap(4), center(),
						s.Cursor(s.CursorPointer), s.Checked(s.Background(pal.surfaceHover)),
					).Children(func() {
						ui.Text(label).Style(s.FontSize(11.5), s.FontWeight(600), s.TextColor(func() s.Color {
							if a.tab.Get() == i {
								return pal.text
							}
							return pal.muted
						}))
						if i == 1 {
							ui.Box().Style(s.Padding(0, 5), s.Radius(999), s.Background(pal.surface)).Children(func() {
								ui.Text(func() string { return strconv.Itoa(len(a.places.Get())) }).Style(
									s.FontSize(10), s.TextColor(pal.muted),
								)
							})
						}
					})
				}
			})
			ui.ButtonBase().Label(locales.BtnAddFav()).Disabled(a.favorites == nil).Style(
				s.Direction(s.Horizontal), s.Height(32), s.Padding(0, 10), s.Gap(4), s.Radius(9),
				s.Background(pal.surface), border(pal.divider), center(), s.Cursor(s.CursorPointer),
				s.Hover(s.Background(pal.surfaceHover)),
			).Children(func() {
				glyph(icPlus, 12, pal.textSub)
				ui.Text(locales.BtnAddFav()).Style(s.FontSize(11.5), s.FontWeight(600), s.TextColor(pal.textSub))
			}).OnClick(func() {
				a.tab.Set(1)
				a.favFormOpen.Set(true)
				a.favName.Set("")
			})
		})
		ui.Show(&a.favFormOpen, a.buildFavoriteForm)
		ui.Show(func() bool { return a.tab.Get() == 0 }, a.buildPresets, a.buildFavorites)
	})
}

func (a *nativeApp) buildFavoriteForm() {
	ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
		ui.TextInput(&a.favName).Placeholder(locales.FavPlaceholder()).OnSubmit(a.saveFavorite).Label(locales.FavPlaceholder()).AutoFocus().Style(
			s.Grow(1), s.MinWidth(0), s.Height(30), s.Radius(8), s.Background(pal.inputBg),
			border(pal.accentBorder), s.FontSize(12),
		)
		actionButton(locales.BtnSave(), true).OnClick(a.saveFavorite)
		actionButton(locales.BtnCancel(), false).OnClick(func() {
			a.favFormOpen.Set(false)
			a.favName.Set("")
		})
	})
}

func (a *nativeApp) buildPresets() {
	ui.Column().Style(s.Gap(7)).Children(func() {
		for row := range slices.Chunk(presetCities, 2) {
			ui.Row().Style(s.Gap(7)).Children(func() {
				for _, p := range row {
					ui.ButtonBase().Label(p.name()).Style(
						s.Direction(s.Horizontal), s.Grow(1), s.Padding(10), s.Gap(6), s.Radius(11),
						s.Background(pal.cardBg), border(pal.divider), s.Justify(s.SpaceBetween),
						s.Align(s.Center), s.Cursor(s.CursorPointer),
						s.Hover(s.Background(pal.surfaceHover), s.BorderColor(pal.accentBorder)),
					).Children(func() {
						ui.Column().Style(s.Gap(2)).Children(func() {
							ui.Text(p.name()).Style(s.FontSize(12.5), s.FontWeight(600), s.TextColor(pal.text))
							ui.Textf("%.2f, %.2f", p.lat, p.lng).Style(
								s.Font("monospace"), s.FontSize(10), s.TextColor(pal.muted),
							)
						})
						badge(p.region)
					}).OnClick(func() { a.jumpToWGS(p.lat, p.lng, 13) })
				}
			})
		}
	})
}

func (a *nativeApp) buildFavorites() {
	ui.Column().Style(s.Gap(6)).Children(func() {
		ui.Dynamic(func() {
			places := a.places.Get()
			if len(places) == 0 {
				ui.Box().Style(s.Padding(14), s.Radius(11), s.Background(pal.cardBg), border(pal.divider)).Children(func() {
					ui.Text(locales.FavEmpty()).Style(s.FontSize(11.5), s.TextColor(pal.muted))
				})
				return
			}
			for _, place := range places {
				a.buildFavorite(place)
			}
		})
	})
}

func (a *nativeApp) buildFavorite(f favorites.Favorite) {
	jump := func() { a.jumpToWGS(f.Latitude, f.Longitude, 15) }
	ui.Row().Style(
		s.Padding(8, 10), s.Gap(6), s.Radius(11), s.Background(pal.cardBg), border(pal.divider),
		s.Align(s.Center), s.Hover(s.Background(pal.surfaceHover)),
	).Children(func() {
		ui.ButtonBase().Label(f.Name).Style(
			s.Direction(s.Vertical), s.Grow(1), s.MinWidth(0), s.Gap(2), s.Cursor(s.CursorPointer),
		).Children(func() {
			ui.Text(f.Name).Style(s.FontSize(12.5), s.FontWeight(600), s.TextColor(pal.text))
			ui.Textf("%.5f, %.5f", f.Latitude, f.Longitude).Style(s.Font("monospace"), s.FontSize(10), s.TextColor(pal.muted))
		}).OnClick(jump)
		actionButton(locales.FavTeleport(), true).Style(
			s.Height(24), s.Padding(0, 8),
		).Disabled(func() bool { return a.state.Get().Busy }).OnClick(func() {
			jump()
			a.lockLocation(f.Latitude, f.Longitude, f.Name)
		})
		iconButton(locales.DeleteFavorite(f.Name), icTrash, 11).Style(
			square(24), s.Background(pal.inputBg), s.Hover(s.Background(pal.redSoft)),
		).OnClick(func() {
			places, err := a.favorites.Delete(f.ID)
			if err != nil {
				a.toast(err.Error())
				return
			}
			a.places.Set(places)
			a.toast(locales.FavDeleted())
		})
	})
}
