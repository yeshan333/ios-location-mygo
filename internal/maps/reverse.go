package maps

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

	"github.com/yeshan333/ios-location-mygo/internal/address"
	"github.com/yeshan333/ios-location-mygo/internal/geo"
)

// Address couples one provider's fields with the distance from the requested point.
// The local billing store only accepts the editable Fields.
type Address struct {
	address.Fields
	Source    string
	HasNumber bool
	Meters    int
}

// A reverse-geocoded location belongs to a nearby map object. Return one
// coherent source and keep its distance, never combine neighboring addresses.
func match(p geo.Point, a Address, number, street string, lat, lng float64) ([]Address, error) {
	if geo.Validate(lat, lng) != nil {
		return nil, errBadResponse
	}
	a.CountryCode = strings.ToUpper(strings.TrimSpace(a.CountryCode))
	if a.CountryCode == "" {
		a.SetCountryCode()
	}
	a.HasNumber = strings.TrimSpace(number) != "" && strings.TrimSpace(street) != ""
	if street != "" {
		a.Street = address.Join(" ", number, street)
		if a.CountryCode == "CN" {
			a.Street = address.Join("", street, number)
		}
	}
	// A provider may use the street address itself as the building label.
	a.Unit = address.Join(" ", a.Unit)
	if strings.EqualFold(a.Unit, a.Street) || strings.EqualFold(a.Unit, strings.TrimSpace(street)) || strings.EqualFold(a.Unit, strings.TrimSpace(number)) {
		a.Unit = ""
	}
	if address.Join("", a.Street, a.City, a.State, a.Postal) == "" {
		return nil, nil
	}
	a.Meters = distanceMeters(p, lat, lng)
	return []Address{a}, nil
}

func distanceMeters(p geo.Point, lat, lng float64) int {
	const rad = math.Pi / 180
	dLat, dLng := (lat-p.Lat)*rad, (lng-p.Lng)*rad
	h := math.Pow(math.Sin(dLat/2), 2) + math.Cos(p.Lat*rad)*math.Cos(lat*rad)*math.Pow(math.Sin(dLng/2), 2)
	return int(math.Round(2 * 6371000 * math.Asin(math.Sqrt(min(1, h)))))
}

func (n *Network) Reverse(ctx context.Context, p geo.Point) (Address, error) {
	if geo.Validate(p.Lat, p.Lng) != nil {
		return Address{}, errBadResponse
	}
	lat, lon := fmt.Sprintf("%.6f", p.Lat), fmt.Sprintf("%.6f", p.Lng)
	lang := "en"
	if !geo.OutsideChina(p.Lat, p.Lng) {
		lang = "zh"
	}
	items, err := geocode(ctx, n, func(ctx context.Context, source, key string) ([]Address, error) {
		switch source {
		case "Nominatim":
			path := "/reverse?format=jsonv2&addressdetails=1&zoom=18&accept-language=" + lang + "&lat=" + lat + "&lon=" + lon
			var data struct {
				Lat, Lon, Error string
				Category, Name  string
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
			a := Address{Source: source, Fields: address.Fields{Country: x["country"], CountryCode: x["country_code"], Postal: x["postcode"],
				City: cmp.Or(x["city"], x["town"], x["village"], x["municipality"], x["township"]), State: cmp.Or(x["state"], x["province"], x["region"])}}
			// A nearby shop or other POI name is not a building or flat number.
			a.Unit = x["building"]
			if data.Category == "building" && strings.TrimSpace(a.Unit) == "" {
				a.Unit = data.Name
			}
			road := cmp.Or(x["road"], x["pedestrian"], x["residential"], x["footway"], x["path"])
			return match(p, a, x["house_number"], road, latitude, longitude)
		case "MapTiler":
			endpoint := mapTilerAPI + "/geocoding/" + lon + "," + lat + ".json?types=address&limit=1&language=" + lang + "&key=" + url.QueryEscape(key)
			return n.reverseGeoJSON(ctx, p, endpoint, source)
		default:
			endpoint := n.photonURL + "/reverse?limit=1&radius=0.1&lang=en&lat=" + lat + "&lon=" + lon
			return n.reverseGeoJSON(ctx, p, endpoint, source)
		}
	})
	if err != nil {
		return Address{}, err
	}
	if len(items) == 0 {
		return Address{}, ErrNoAddress
	}
	return items[0], nil
}

var ErrNoAddress = errors.New("no nearby address")

func (n *Network) reverseGeoJSON(ctx context.Context, p geo.Point, endpoint, source string) ([]Address, error) {
	var result struct {
		Features []placeFeature `json:"features"`
	}
	if err := n.requestJSON(ctx, n.client, endpoint, &result); err != nil {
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
		a := Address{Source: source, Fields: address.Fields{
			City: props.City, State: props.State, Postal: props.Postcode,
			Country: props.Country, CountryCode: props.Countrycode,
		}}
		if props.OSMKey == "building" {
			a.Unit = props.Name
		}
		return match(p, a, props.Housenumber, props.Street, *c[1], *c[0])
	}
	if !slices.Contains(f.PlaceType, "address") {
		return nil, nil
	}
	parts := map[string]string{}
	for _, item := range f.Context {
		kind, _, _ := strings.Cut(item.ID, ".")
		parts[kind] = item.Text
	}
	a := Address{Source: source, Fields: address.Fields{
		City:   cmp.Or(parts["municipality"], parts["locality"], parts["place"]),
		State:  cmp.Or(parts["region"], parts["state"]),
		Postal: parts["postal_code"], Country: parts["country"], CountryCode: props.MapTilerCountry,
	}}
	street := cmp.Or(parts["road"], strings.TrimSpace(strings.TrimPrefix(f.Text, f.Address+" ")))
	return match(p, a, f.Address, street, *c[1], *c[0])
}
