package maps

import (
	"cmp"
	"regexp"
	"slices"
	"strings"

	"github.com/yeshan333/ios-location-mygo/internal/geo"
)

// Match the name next to Apartment(s), not a neighborhood in the subtitle.
var apartmentPattern = regexp.MustCompile(`(?i)\b([a-z][a-z'-]*)\s+apartments?\b`)

func apartmentName(text string) string {
	if m := apartmentPattern.FindStringSubmatch(text); m != nil {
		return strings.ToLower(m[1])
	}
	return ""
}

func (r SearchResult) matchesApartment(name string) bool {
	return !r.road && apartmentName(r.Name) == name
}

func nearby(r SearchResult, camera Camera) bool {
	center := geo.Point{Lat: camera.Lat, Lng: camera.Lng}
	return camera.Zoom >= 10 && distanceMeters(center, r.Latitude, r.Longitude) <= 30000
}

func matchingApartments(items []SearchResult, name string, camera Camera) []SearchResult {
	var matches []SearchResult
	for _, item := range items {
		if item.matchesApartment(name) {
			matches = append(matches, item)
		}
	}
	score := func(r SearchResult) int {
		// Prefer nearby namesakes at city zoom, then buildings with a door number.
		n := 0
		if nearby(r, camera) {
			n += 2
		}
		if r.numbered {
			n++
		}
		return n
	}
	slices.SortStableFunc(matches, func(a, b SearchResult) int {
		return cmp.Compare(score(b), score(a))
	})
	return matches
}

// PostalCode on SearchResult is reserved for postal areas (different zoom).
func withPostcode(sub, code string) string {
	if sub == "" {
		return code
	}
	if code == "" || strings.Contains(sub, code) {
		return sub
	}
	return sub + ", " + code
}
