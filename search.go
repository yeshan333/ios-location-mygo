package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Each fallback gets a bounded share of one search. Never forward the query
// to a public backup when a user has configured a private geocoder.
func (n *mapNetwork) search(ctx context.Context, q, locale string) ([]SearchResult, error) {
	settings := n.settings.Load()
	if settings.Mode == "" {
		return nil, errInvalidProxy
	}
	key := n.mapTilerKey()
	useTiler := key != "" && n.baseURL == defaultNominatim
	if settings.SingleSearch || (!useTiler && n.photonURL == "") {
		return n.nominatim(ctx, q, locale)
	}
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	primary, stop := context.WithTimeout(ctx, 5*time.Second)
	items, firstErr := n.nominatim(primary, q, locale)
	stop()
	if len(items) != 0 || errors.Is(firstErr, errInvalidProxy) {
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
		endpoint := n.photonURL + "/api/?limit=6&q=" + url.QueryEscape(q)
		if source == "MapTiler" {
			if n.mapTilerKey() != key {
				continue
			}
			lang := "en"
			if locale == "zh-Hans" {
				lang = "zh"
			}
			endpoint = mapTilerAPI + "/geocoding/" + url.PathEscape(q) + ".json?limit=6&autocomplete=false&language=" + lang + "&key=" + url.QueryEscape(key)
		}
		attempt, stop := context.WithTimeout(ctx, 3500*time.Millisecond)
		results, err := n.searchGeoJSON(attempt, endpoint, source)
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
		return []SearchResult{}, nil
	}
	return nil, firstErr
}

// A fuzzy geocoder can match just the city in "Philadelphia Maud Street".
// Warn about a missing street token, without discarding potentially useful
// suggestions, translated names or addresses with different abbreviations.
func missingStreetName(query string, results []SearchResult) bool {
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

func (n *mapNetwork) nominatim(ctx context.Context, q, locale string) ([]SearchResult, error) {
	acceptLang := "en,zh-CN"
	if locale == "zh-Hans" {
		acceptLang = "zh-CN,en"
	}
	path := "/search?format=json&limit=6&accept-language=" + acceptLang + "&q=" + url.QueryEscape(q)
	var raw []struct {
		DisplayName string `json:"display_name"`
		Lat         string `json:"lat"`
		Lon         string `json:"lon"`
	}
	if err := n.getJSON(ctx, n.client, path, &raw); err != nil {
		return nil, err
	}
	if raw == nil {
		return nil, errBadResponse
	}

	results := make([]SearchResult, 0, len(raw))
	for _, it := range raw {
		lat, err1 := strconv.ParseFloat(it.Lat, 64)
		lng, err2 := strconv.ParseFloat(it.Lon, 64)
		if err1 != nil || err2 != nil || validateCoords(lat, lng) != nil {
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
		results = append(results, SearchResult{
			Name:      name,
			Source:    "Nominatim",
			Sub:       sub,
			Latitude:  lat,
			Longitude: lng,
		})
	}
	if len(raw) > 0 && len(results) == 0 {
		return nil, errBadResponse
	}
	return results, nil
}

// Photon and MapTiler both use GeoJSON [longitude, latitude]. A missing
// number must never become a synthetic result at latitude/longitude zero.
type placeFeature struct {
	Text      string     `json:"text"`
	PlaceName string     `json:"place_name"`
	Center    []*float64 `json:"center"`
	Geometry  struct {
		Type        string          `json:"type"`
		Coordinates json.RawMessage `json:"coordinates"`
	} `json:"geometry"`
	Properties struct {
		Name, Housenumber, Street, District, City, State, Country string
	} `json:"properties"`
}

func (n *mapNetwork) searchGeoJSON(ctx context.Context, endpoint, source string) ([]SearchResult, error) {
	var data struct {
		Features []placeFeature `json:"features"`
	}
	if err := requestJSON(ctx, n.client, endpoint, &data); err != nil {
		return nil, err
	}
	if data.Features == nil {
		return nil, errBadResponse
	}
	var results []SearchResult
	for _, f := range data.Features {
		var c []*float64
		if source == "MapTiler" && len(f.Center) > 0 {
			c = f.Center
		} else if f.Geometry.Type != "Point" || json.Unmarshal(f.Geometry.Coordinates, &c) != nil {
			continue
		}
		if len(c) < 2 || c[0] == nil || c[1] == nil || validateCoords(*c[1], *c[0]) != nil {
			continue
		}
		name, sub := f.label(source)
		if name == "" {
			continue
		}
		results = append(results, SearchResult{Source: source, Name: name, Sub: sub, Latitude: *c[1], Longitude: *c[0]})
		if len(results) == 6 {
			break
		}
	}
	if len(data.Features) > 0 && len(results) == 0 {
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
