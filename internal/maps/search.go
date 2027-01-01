package maps

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/yeshan333/ios-location-mygo/internal/geo"
	"github.com/yeshan333/ios-location-mygo/internal/locales"
)

// SearchResult is a geocoding match returned to the map UI.
type SearchResult struct {
	Source      string  `json:"source,omitempty"`
	PostalCode  string  `json:"postalCode,omitempty"`
	CountryCode string  `json:"countryCode,omitempty"`
	Name        string  `json:"name"`
	Sub         string  `json:"sub"`
	Latitude    float64 `json:"latitude"`
	Longitude   float64 `json:"longitude"`
	Direct      bool    `json:"direct,omitempty"`
	addressCode string  // Building postcode, distinct from a selectable postal area.
	road        bool
	numbered    bool
}

// SearchPlace handles coordinates locally, before contacting any search provider.
func (s *Network) SearchPlace(ctx context.Context, query string) ([]SearchResult, error) {
	return s.SearchPlaceNear(ctx, query, Camera{})
}

// SearchPlaceNear uses the camera only for local ranking, never in requests.
func (s *Network) SearchPlaceNear(ctx context.Context, query string, camera Camera) ([]SearchResult, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return []SearchResult{}, nil
	}
	if lat, lng, ok := geo.Parse(q); ok {
		return []SearchResult{{
			Name:      locales.SearchDirectCoordName(fmt.Sprintf("%.5f", lat), fmt.Sprintf("%.5f", lng)),
			Sub:       locales.SearchDirectCoordSub(),
			Latitude:  lat,
			Longitude: lng,
			Direct:    true,
		}}, nil
	}

	return s.search(ctx, q, locales.Current(), camera)
}

// Forward and reverse queries use the same time budget, provider order and
// opt-out. Never send a custom geocoder's query to a public backup by default.
func geocode[T any](ctx context.Context, n *Network, fetch func(context.Context, string, string) ([]T, error)) ([]T, error) {
	settings := n.settings.Load()
	if settings.Mode == "" {
		return nil, ErrInvalidProxy
	}
	key := n.mapTilerKey()
	useTiler := key != "" && n.baseURL == defaultNominatim
	if settings.SingleSearch || (!useTiler && n.photonURL == "") {
		return fetch(ctx, "Nominatim", "")
	}
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	primary, stop := context.WithTimeout(ctx, 5*time.Second)
	items, firstErr := fetch(primary, "Nominatim", "")
	stop()
	if len(items) != 0 || errors.Is(firstErr, ErrInvalidProxy) {
		return items, firstErr
	}

	var backups []string
	if useTiler {
		backups = append(backups, "MapTiler")
	}
	if n.photonURL != "" {
		backups = append(backups, "Photon")
	}
	hadResponse := firstErr == nil
	for _, source := range backups {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if n.settings.Load() != settings {
			return nil, context.Canceled
		}
		credential := ""
		if source == "MapTiler" {
			if n.mapTilerKey() != key {
				continue
			}
			credential = key
		}
		attempt, stop := context.WithTimeout(ctx, 3500*time.Millisecond)
		results, err := fetch(attempt, source, credential)
		stop()
		if err == nil {
			if len(results) != 0 {
				return results, nil
			}
			hadResponse = true
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if hadResponse {
		return []T{}, nil
	}
	return nil, firstErr
}

func (n *Network) search(ctx context.Context, q, locale string, camera Camera) ([]SearchResult, error) {
	postal := parsePostalQuery(q)
	if postal.code != "" {
		q = postal.code
	}
	apt := apartmentName(q)
	preferLocal := apt != "" && camera.Zoom >= 10 && apartmentPattern.FindString(q) == q
	var partial []SearchResult
	fetch := func(ctx context.Context, source, key string) ([]SearchResult, error) {
		if source == "Nominatim" {
			return n.nominatim(ctx, q, locale, postal)
		}
		limit := "6"
		if apt != "" {
			limit = "16"
		}
		endpoint := n.photonURL + "/api/?limit=" + limit + "&q=" + url.QueryEscape(q)
		if source == "MapTiler" {
			lang := "en"
			if locale == "zh-Hans" {
				lang = "zh"
			}
			endpoint = mapTilerAPI + "/geocoding/" + url.PathEscape(q) + ".json?limit=6&autocomplete=false&language=" + lang + "&key=" + url.QueryEscape(key)
			if postal.code != "" {
				endpoint += "&types=postal_code"
				if postal.country != "" {
					endpoint += "&country=" + strings.ToLower(postal.country)
				}
			}
		} else if postal.code != "" {
			endpoint = n.photonURL + "/structured?limit=6&postcode=" + url.QueryEscape(postal.code)
			if postal.country != "" {
				endpoint += "&countrycode=" + postal.country
			}
		}
		return n.searchGeoJSON(ctx, endpoint, source, postal)
	}
	area := postalQuery{code: ukInAddress.FindString(q)}
	results, err := geocode(ctx, n, func(ctx context.Context, source, key string) ([]SearchResult, error) {
		items, err := fetch(ctx, source, key)
		if err != nil || postal.code != "" {
			return items, err
		}
		if area.code != "" {
			items = slices.DeleteFunc(items, func(it SearchResult) bool {
				return !area.matches(it.addressCode, "")
			})
		}
		if apt != "" && len(items) > 0 {
			matches := matchingApartments(items, apt, camera)
			if len(matches) > 0 {
				if !preferLocal || nearby(matches[0], camera) {
					return matches, nil
				}
				// No nearby namesake. Retain the first exact match over weaker
				// suggestions in case the next provider cannot improve on it.
				if len(partial) == 0 || !partial[0].matchesApartment(apt) {
					partial = matches
				}
			} else if len(partial) == 0 {
				partial = items
			}
			return nil, nil
		}
		return items, nil
	})
	if len(results) == 0 && len(partial) > 0 && err == nil {
		results = partial
	}
	return results[:min(6, len(results))], err
}

// PartialMatch flags weak suggestions when no provider matched the requested
// building or street. Translated names and abbreviations may still be useful.
func PartialMatch(query string, results []SearchResult) bool {
	if apt := apartmentName(query); apt != "" && len(results) > 0 && !results[0].matchesApartment(apt) {
		return true
	}
	words := func(s string) []string {
		return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
			return !unicode.IsLetter(r) && !unicode.IsDigit(r)
		})
	}
	parts := words(query)
	for i := len(parts) - 1; i > 0; i-- {
		switch parts[i] {
		case "street", "st", "avenue", "ave", "boulevard", "blvd", "road", "rd", "lane", "ln", "drive", "dr":
			for _, place := range results {
				if slices.Contains(words(place.Name+" "+place.Sub), parts[i-1]) {
					return false
				}
			}
			return len(results) > 0
		}
	}
	return false
}

func (n *Network) nominatim(ctx context.Context, q, locale string, postal postalQuery) ([]SearchResult, error) {
	acceptLang := "en,zh-CN"
	if locale == "zh-Hans" {
		acceptLang = "zh-CN,en"
	}
	path := "/search?format=json&limit=6&addressdetails=1&accept-language=" + acceptLang
	if postal.code != "" {
		path += "&postalcode=" + url.QueryEscape(postal.code)
		if postal.country != "" {
			path += "&countrycodes=" + strings.ToLower(postal.country)
		}
	} else {
		path += "&q=" + url.QueryEscape(q)
		if ukInAddress.MatchString(q) {
			path += "&countrycodes=gb"
		}
	}
	var raw []struct {
		DisplayName string `json:"display_name"`
		Lat         string `json:"lat"`
		Lon         string `json:"lon"`
		Type        string `json:"type"`
		Class       string `json:"class"`
		Address     struct {
			Postcode, City, Town, Village string
			HouseNumber                   string `json:"house_number"`
			CountryCode                   string `json:"country_code"`
		} `json:"address"`
	}
	if err := n.getJSON(ctx, n.client, path, &raw); err != nil {
		return nil, err
	}
	if raw == nil {
		return nil, errBadResponse
	}

	results := make([]SearchResult, 0, len(raw))
	valid := false
	for _, it := range raw {
		lat, err1 := strconv.ParseFloat(it.Lat, 64)
		lng, err2 := strconv.ParseFloat(it.Lon, 64)
		if err1 != nil || err2 != nil || geo.Validate(lat, lng) != nil {
			continue
		}
		valid = true
		if postal.code != "" {
			address := it.Address
			code, _, _ := strings.Cut(it.DisplayName, ",")
			code = cmp.Or(address.Postcode, code)
			if (it.Type == "postcode" || it.Type == "postal_code") && postal.matches(code, address.CountryCode) {
				city := cmp.Or(address.City, address.Town, address.Village)
				results = postal.add(results, "Nominatim", address.CountryCode, city, it.DisplayName, lat, lng)
			}
			continue
		}
		parts := strings.Split(it.DisplayName, ",")
		name := strings.TrimSpace(parts[0])
		sub := ""
		if len(parts) > 1 {
			end := len(parts)
			if end > 4 {
				end = 4
			}
			trimmed := make([]string, 0, end-1)
			for _, p := range parts[1:end] {
				trimmed = append(trimmed, strings.TrimSpace(p))
			}
			sub = strings.Join(trimmed, ", ")
		}
		code := cmp.Or(it.Address.Postcode, ukInAddress.FindString(it.DisplayName))
		results = append(results, SearchResult{
			Name:        name,
			Source:      "Nominatim",
			Sub:         withPostcode(sub, code),
			addressCode: code,
			road:        it.Class == "highway",
			numbered:    it.Address.HouseNumber != "",
			Latitude:    lat,
			Longitude:   lng,
		})
	}
	if len(raw) > 0 && !valid {
		return nil, errBadResponse
	}
	return results, nil
}

// Photon and MapTiler both use GeoJSON [longitude, latitude]. A missing
// number must never become a synthetic result at latitude/longitude zero.
type placeFeature struct {
	Text      string                      `json:"text"`
	PlaceName string                      `json:"place_name"`
	PlaceType []string                    `json:"place_type"`
	Center    []*float64                  `json:"center"`
	Address   string                      `json:"address"`
	Context   []struct{ ID, Text string } `json:"context"`
	Geometry  struct {
		Type        string          `json:"type"`
		Coordinates json.RawMessage `json:"coordinates"`
	} `json:"geometry"`
	Properties struct {
		Name, Housenumber, Street, District, City, State, Country string
		Postcode, Countrycode, Type                               string
		OSMValue                                                  string `json:"osm_value"`
		OSMKey                                                    string `json:"osm_key"`
		MapTilerCountry                                           string `json:"country_code"`
	} `json:"properties"`
}

func (n *Network) searchGeoJSON(ctx context.Context, endpoint, source string, postal postalQuery) ([]SearchResult, error) {
	var data struct {
		Features []placeFeature `json:"features"`
	}
	if err := n.requestJSON(ctx, n.client, endpoint, &data); err != nil {
		return nil, err
	}
	if data.Features == nil {
		return nil, errBadResponse
	}
	var results []SearchResult
	valid := false
	for _, f := range data.Features {
		var c []*float64
		if source == "MapTiler" && len(f.Center) > 0 {
			c = f.Center
		} else if f.Geometry.Type != "Point" || json.Unmarshal(f.Geometry.Coordinates, &c) != nil {
			continue
		}
		if len(c) < 2 || c[0] == nil || c[1] == nil || geo.Validate(*c[1], *c[0]) != nil {
			continue
		}
		if postal.code != "" {
			valid = true
			props := f.Properties
			if source == "MapTiler" {
				code, sub := f.label(source)
				code = cmp.Or(f.Text, code)
				if slices.Contains(f.PlaceType, "postal_code") && postal.matches(code, props.MapTilerCountry) {
					results = postal.add(results, source, props.MapTilerCountry, "", sub, *c[1], *c[0])
				}
			} else if props.OSMValue == "postcode" || props.OSMValue == "postal_code" || props.Type == "postcode" {
				code := cmp.Or(props.Postcode, props.Name)
				if postal.matches(code, props.Countrycode) {
					results = postal.add(results, source, props.Countrycode, props.City, strings.Join([]string{props.District, props.State, props.Country}, ","), *c[1], *c[0])
				}
			}
		} else {
			name, sub := f.label(source)
			if name == "" {
				continue
			}
			valid = true
			code := f.Properties.Postcode
			if source == "MapTiler" {
				for _, part := range f.Context {
					if strings.HasPrefix(part.ID, "postal_code.") {
						code = part.Text
						break
					}
				}
				code = cmp.Or(code, ukInAddress.FindString(f.PlaceName))
			}
			results = append(results, SearchResult{
				Source: source, Name: name, Sub: withPostcode(sub, code), addressCode: code,
				Latitude: *c[1], Longitude: *c[0],
				road:     f.Properties.OSMKey == "highway" || slices.Contains(f.PlaceType, "street"),
				numbered: f.Properties.Housenumber != "" || f.Address != "",
			})
		}
		if postal.code != "" && len(results) == 6 {
			break
		}
	}
	if len(data.Features) > 0 && !valid {
		return nil, errBadResponse
	}
	return results, nil
}

func (f placeFeature) label(source string) (string, string) {
	if source == "MapTiler" {
		first, rest, _ := strings.Cut(f.PlaceName, ",")
		if first == "" {
			first = f.Text
		}
		return strings.TrimSpace(first), strings.TrimSpace(rest)
	}
	p := f.Properties
	address := strings.TrimSpace(p.Housenumber + " " + p.Street)
	seen := map[string]bool{"": true}
	var parts []string
	for _, v := range []string{p.Name, address, p.District, p.City, p.State, p.Country} {
		v = strings.TrimSpace(v)
		if !seen[v] {
			parts = append(parts, v)
			seen[v] = true
		}
	}
	if len(parts) == 0 {
		return "", ""
	}
	return parts[0], strings.Join(parts[1:], ", ")
}
