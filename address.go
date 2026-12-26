package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

type addressPoint struct{ lat, lng float64 }

// Address fields are a local draft. Never include edits in subsequent network
// requests, logs, saved proxy settings or favorites.
type mapAddress struct {
	Street, Unit, City, State, Postal, Country string
	countryCode, source                        string
	hasNumber                                  bool
	meters                                     int
}

// USPS Publication 28, Appendix B. Photon supplies state names without codes.
var usStateCodes = map[string]string{
	"Alabama": "AL", "Alaska": "AK", "American Samoa": "AS", "Arizona": "AZ",
	"Arkansas": "AR", "California": "CA", "Colorado": "CO", "Connecticut": "CT",
	"Delaware": "DE", "District of Columbia": "DC", "Federated States of Micronesia": "FM", "Florida": "FL",
	"Georgia": "GA", "Guam": "GU", "Hawaii": "HI", "Idaho": "ID",
	"Illinois": "IL", "Indiana": "IN", "Iowa": "IA", "Kansas": "KS",
	"Kentucky": "KY", "Louisiana": "LA", "Maine": "ME", "Marshall Islands": "MH",
	"Maryland": "MD", "Massachusetts": "MA", "Michigan": "MI", "Minnesota": "MN",
	"Mississippi": "MS", "Missouri": "MO", "Montana": "MT", "Nebraska": "NE",
	"Nevada": "NV", "New Hampshire": "NH", "New Jersey": "NJ", "New Mexico": "NM",
	"New York": "NY", "North Carolina": "NC", "North Dakota": "ND", "Northern Mariana Islands": "MP",
	"Ohio": "OH", "Oklahoma": "OK", "Oregon": "OR", "Palau": "PW",
	"Pennsylvania": "PA", "Puerto Rico": "PR", "Rhode Island": "RI", "South Carolina": "SC",
	"South Dakota": "SD", "Tennessee": "TN", "Texas": "TX", "Utah": "UT",
	"Vermont": "VT", "Virgin Islands": "VI", "Virginia": "VA", "Washington": "WA",
	"West Virginia": "WV", "Wisconsin": "WI", "Wyoming": "WY",
}

func (a *mapAddress) setCountryCode() {
	switch strings.ToUpper(joinAddress(" ", a.Country)) {
	case "US", "USA", "U.S.", "U.S.A.", "UNITED STATES", "UNITED STATES OF AMERICA", "美国":
		a.countryCode = "US"
	case "CN", "CHINA", "中国":
		a.countryCode = "CN"
	default:
		a.countryCode = ""
	}
}

func (a mapAddress) stateCode() string {
	if a.countryCode != "US" || a.State == "" {
		return ""
	}
	state := joinAddress(" ", a.State)
	if code := usStateCodes[state]; code != "" {
		return code
	}
	// Pasted billing statements often use all caps.
	for name, code := range usStateCodes {
		if strings.EqualFold(name, state) {
			return code
		}
	}
	return ""
}

func joinAddress(sep string, fields ...string) string {
	var result []string
	for _, s := range fields {
		if v := strings.Join(strings.Fields(s), " "); v != "" {
			result = append(result, v)
		}
	}
	return strings.Join(result, sep)
}

func (a mapAddress) full() string {
	if a.countryCode == "CN" {
		return joinAddress("\n", joinAddress(" ", a.Country, a.State, a.City), joinAddress(" ", a.Street, a.Unit), a.Postal)
	}
	cityLine := joinAddress(" ", joinAddress(", ", a.City, cmp.Or(a.stateCode(), a.State)), a.Postal)
	return joinAddress("\n", a.Street, a.Unit, cityLine, a.Country)
}

// A reverse-geocoded location belongs to a nearby map object. Return one
// coherent source and keep its distance, never combine neighboring addresses.
func (p addressPoint) match(a mapAddress, number, street string, lat, lng float64) ([]mapAddress, error) {
	if validateCoords(lat, lng) != nil {
		return nil, errBadResponse
	}
	a.countryCode = strings.ToUpper(strings.TrimSpace(a.countryCode))
	if a.countryCode == "" {
		a.setCountryCode()
	}
	a.hasNumber = strings.TrimSpace(number) != "" && strings.TrimSpace(street) != ""
	if street != "" {
		a.Street = joinAddress(" ", number, street)
		if a.countryCode == "CN" {
			a.Street = joinAddress("", street, number)
		}
	}
	if joinAddress("", a.Street, a.City, a.State, a.Postal) == "" {
		return nil, nil
	}
	const rad = math.Pi / 180
	dLat, dLng := (lat-p.lat)*rad, (lng-p.lng)*rad
	h := math.Pow(math.Sin(dLat/2), 2) + math.Cos(p.lat*rad)*math.Cos(lat*rad)*math.Pow(math.Sin(dLng/2), 2)
	a.meters = int(math.Round(2 * 6371000 * math.Asin(math.Sqrt(min(1, h)))))
	return []mapAddress{a}, nil
}

func (n *mapNetwork) reverse(ctx context.Context, p addressPoint) (mapAddress, error) {
	if validateCoords(p.lat, p.lng) != nil {
		return mapAddress{}, errBadResponse
	}
	lat, lon := fmt.Sprintf("%.6f", p.lat), fmt.Sprintf("%.6f", p.lng)
	lang := "en"
	if !outOfChina(p.lat, p.lng) {
		lang = "zh"
	}
	items, err := geocode(ctx, n, func(ctx context.Context, source, key string) ([]mapAddress, error) {
		switch source {
		case "Nominatim":
			path := "/reverse?format=jsonv2&addressdetails=1&zoom=18&accept-language=" + lang + "&lat=" + lat + "&lon=" + lon
			var data struct {
				Lat, Lon, Error string
				Address         map[string]string `json:"address"`
			}
			if err := n.getJSON(ctx, n.client, path, &data); err != nil {
				if errors.Is(err, serviceStatus(404)) {
					return nil, nil
				}
				return nil, err
			}
			if data.Error != "" {
				return nil, nil
			}
			x := data.Address
			if x == nil {
				return nil, errBadResponse
			}
			latitude, err1 := strconv.ParseFloat(data.Lat, 64)
			longitude, err2 := strconv.ParseFloat(data.Lon, 64)
			if err1 != nil || err2 != nil {
				return nil, errBadResponse
			}
			a := mapAddress{source: source, Country: x["country"], countryCode: x["country_code"], Postal: x["postcode"],
				City: cmp.Or(x["city"], x["town"], x["village"], x["municipality"], x["township"]), State: cmp.Or(x["state"], x["province"], x["region"])}
			road := cmp.Or(x["road"], x["pedestrian"], x["residential"], x["footway"], x["path"])
			return p.match(a, x["house_number"], road, latitude, longitude)
		case "MapTiler":
			endpoint := mapTilerAPI + "/geocoding/" + lon + "," + lat + ".json?types=address&limit=1&language=" + lang + "&key=" + url.QueryEscape(key)
			return n.reverseGeoJSON(ctx, p, endpoint, source)
		default:
			endpoint := n.photonURL + "/reverse?limit=1&radius=0.1&lang=en&lat=" + lat + "&lon=" + lon
			return n.reverseGeoJSON(ctx, p, endpoint, source)
		}
	})
	if err != nil {
		return mapAddress{}, err
	}
	if len(items) == 0 {
		return mapAddress{}, errNoAddress
	}
	return items[0], nil
}

var errNoAddress = errors.New("no nearby address")

func (n *mapNetwork) reverseGeoJSON(ctx context.Context, p addressPoint, endpoint, source string) ([]mapAddress, error) {
	var result struct {
		Features []struct {
			placeFeature
			Address string                      `json:"address"`
			Context []struct{ ID, Text string } `json:"context"`
		} `json:"features"`
	}
	if err := requestJSON(ctx, n.client, endpoint, &result); err != nil {
		return nil, err
	}
	if result.Features == nil {
		return nil, errBadResponse
	}
	if len(result.Features) == 0 {
		return nil, nil
	}
	f := result.Features[0]
	c := f.Center
	if source == "Photon" || len(c) == 0 {
		if f.Geometry.Type != "Point" || json.Unmarshal(f.Geometry.Coordinates, &c) != nil {
			return nil, errBadResponse
		}
	}
	if len(c) < 2 || c[0] == nil || c[1] == nil {
		return nil, errBadResponse
	}
	props := f.Properties
	if source == "Photon" {
		a := mapAddress{source: source, City: props.City, State: props.State, Postal: props.Postcode, Country: props.Country, countryCode: props.Countrycode}
		return p.match(a, props.Housenumber, props.Street, *c[1], *c[0])
	}
	if !slices.Contains(f.PlaceType, "address") {
		return nil, nil
	}
	parts := map[string]string{}
	for _, item := range f.Context {
		kind, _, _ := strings.Cut(item.ID, ".")
		parts[kind] = item.Text
	}
	a := mapAddress{source: source, City: cmp.Or(parts["municipality"], parts["locality"], parts["place"]), State: cmp.Or(parts["region"], parts["state"]),
		Postal: parts["postal_code"], Country: parts["country"], countryCode: props.MapTilerCountry}
	street := cmp.Or(parts["road"], strings.TrimSpace(strings.TrimPrefix(f.Text, f.Address+" ")))
	return p.match(a, f.Address, street, *c[1], *c[0])
}
