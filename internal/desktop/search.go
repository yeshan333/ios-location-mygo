package desktop

import (
	"context"
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/yeshan333/ios-location-mygo/internal/locales"
	"github.com/yeshan333/ios-location-mygo/internal/maps"
)

type searchState struct {
	query   string
	cancel  context.CancelFunc // non-nil only for a pending submission
	err     error
	results []maps.SearchResult
}

func (a *nativeApp) clearSearch() {
	if pending := a.search.Peek(); pending != nil && pending.cancel != nil {
		pending.cancel()
	}
	a.search.Set(nil)
}

func (a *nativeApp) runSearch(query string) {
	a.clearSearch()
	q := strings.TrimSpace(query)
	if q == "" {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	pending := &searchState{query: q, cancel: cancel}
	a.search.Set(pending)
	post := a.updateFunc()
	camera := a.camera.Peek()
	go func() {
		items, err := a.network.SearchPlaceNear(ctx, q, camera)
		post(func() {
			// An edit can arrive after the network reply but before UI delivery.
			if ctx.Err() != nil || a.search.Peek() != pending {
				return
			}
			cancel()
			if len(items) == 1 && items[0].Direct {
				a.jumpToWGS(items[0].Latitude, items[0].Longitude, 15)
				a.search.Set(nil)
				a.toast(locales.JumpedCoord())
				return
			}
			a.search.Set(&searchState{query: q, results: items, err: err})
		})
	}()
}

func (a *nativeApp) buildSearchSection() {
	ui.Column().Style(s.Gap(5)).Children(func() {
		a.searchInput = ui.SearchField(&a.searchQuery).Placeholder(locales.SearchPlaceholder()).
			OnChange(a.clearSearch).OnSubmit(func() { a.runSearch(a.searchQuery.Peek()) })
		a.searchInput.Label(locales.SearchPlaceholder()).Style(
			s.Height(34), s.Radius(10), s.Background(pal.inputBg), border(pal.divider),
			s.FontSize(12.5),
		)
		ui.OnCleanup(func() { a.searchInput = nil })
		ui.DynamicOn(a.search.Get, func(st *searchState) {
			if st == nil {
				return
			}
			ui.Column().Style(
				s.Padding(4), s.Gap(2), s.Radius(11), s.Background(pal.cardBg), border(pal.panelBorder),
			).Children(func() {
				a.buildResults(st)
			})
		})
	})
}

func (a *nativeApp) buildResults(st *searchState) {
	switch {
	case st.cancel != nil:
		searchNotice(locales.Searching())
	case st.err != nil:
		ui.Column().Style(s.Padding(8, 9), s.Gap(8)).Children(func() {
			ui.Text(maps.ErrorText(st.err)).Style(s.FontSize(12), s.TextColor(pal.text))
			ui.Row().Style(s.Gap(7)).Children(func() {
				actionButton(locales.ProxyTitle(), false).OnClick(a.openProxySettings)
				actionButton(locales.SearchRetry(), true).OnClick(func() { a.runSearch(st.query) })
			})
		})
	case len(st.results) == 0:
		if maps.PostalCode(st.query) != "" {
			searchNotice(locales.PostalEmpty())
		} else {
			searchNotice(locales.SearchEmpty())
		}
	default:
		if st.results[0].PostalCode != "" {
			searchNotice(locales.PostalHint())
		} else if maps.PartialMatch(st.query, st.results) {
			searchNotice(locales.SearchPartial())
		}
		for _, it := range st.results {
			a.buildResult(it)
		}
		buildSearchCredit(st.results[0].Source)
	}
}

func searchNotice(message string) {
	ui.Box().Style(s.Padding(7, 9)).Children(func() {
		ui.Text(message).Style(s.FontSize(12), s.TextColor(pal.textSub))
	})
}

func (a *nativeApp) buildResult(it maps.SearchResult) {
	sub := it.Sub
	if sub == "" {
		sub = fmt.Sprintf("%.5f, %.5f", it.Latitude, it.Longitude)
	}
	row := ui.ButtonBase().Label(it.Name).Style(
		s.Direction(s.Horizontal), s.Padding(7, 9), s.Gap(8), s.Radius(8), s.Align(s.Center),
		s.Cursor(s.CursorPointer), s.Hover(s.Background(pal.surfaceHover)),
	)
	row.Children(func() {
		glyph(icPin, 13, pal.accent)
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
			ui.Text(it.Name).Style(s.FontSize(12), s.FontWeight(550), s.TextColor(pal.text))
			ui.Text(sub).Style(s.FontSize(10.5), s.TextColor(pal.muted))
		})
		if it.CountryCode != "" {
			badge(it.CountryCode)
		}
	}).OnClick(func() {
		if it.PostalCode != "" {
			// A postal centroid describes an area, even after street-level zoom.
			cam := a.camera.Peek()
			cam.Zoom = 13
			cam.Jump(it.Latitude, it.Longitude, 13)
			a.setCamera(cam)
			a.toast(locales.PostalSelected(it.PostalCode))
		} else {
			a.jumpToWGS(it.Latitude, it.Longitude, 15)
		}
		a.clearSearch()
	})
}

func badge(label string) {
	ui.Box().Style(s.Padding(2, 6), s.Radius(5), s.Background(pal.surface)).Children(func() {
		ui.Text(label).Style(s.FontSize(10.5), s.FontWeight(650), s.TextColor(pal.textSub))
	})
}
