package geo

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"

	"github.com/yeshan333/ios-location-mygo/internal/locales"
)

// Point is always WGS-84, regardless of the active tile projection.
type Point struct {
	Lat, Lng float64
}

func Validate(lat, lng float64) error {
	if math.IsNaN(lat) || math.IsInf(lat, 0) || lat < -90 || lat > 90 {
		return errors.New(locales.ErrLatOutOfRange(fmt.Sprintf("%v", lat)))
	}
	if math.IsNaN(lng) || math.IsInf(lng, 0) || lng < -180 || lng > 180 {
		return errors.New(locales.ErrLngOutOfRange(fmt.Sprintf("%v", lng)))
	}
	return nil
}

var coordPairRe = regexp.MustCompile(`^\s*(-?\d+(?:\.\d+)?)\s*[,\s]\s*(-?\d+(?:\.\d+)?)\s*$`)

func Parse(q string) (float64, float64, bool) {
	m := coordPairRe.FindStringSubmatch(q)
	if len(m) != 3 {
		return 0, 0, false
	}
	lat, err1 := strconv.ParseFloat(m[1], 64)
	lng, err2 := strconv.ParseFloat(m[2], 64)
	if err1 != nil || err2 != nil || Validate(lat, lng) != nil {
		return 0, 0, false
	}
	return lat, lng, true
}
