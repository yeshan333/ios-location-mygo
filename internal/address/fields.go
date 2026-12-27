// Package address formats editable address fields independently of map providers.
package address

import (
	"cmp"
	"strings"
)

// Address fields are a local draft. Never include edits in subsequent network
// requests, logs, saved proxy settings or favorites.
type Fields struct {
	Street, Unit, City, State, Postal, Country string
	CountryCode                                string `json:"-"`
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

func (a *Fields) SetCountryCode() {
	switch strings.ToUpper(Join(" ", a.Country)) {
	case "US", "USA", "U.S.", "U.S.A.", "UNITED STATES", "UNITED STATES OF AMERICA", "美国":
		a.CountryCode = "US"
	case "CN", "CHINA", "中国":
		a.CountryCode = "CN"
	default:
		a.CountryCode = ""
	}
}

func (a Fields) StateCode() string {
	if a.CountryCode != "US" || a.State == "" {
		return ""
	}
	state := Join(" ", a.State)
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

func Join(sep string, fields ...string) string {
	var result []string
	for _, s := range fields {
		if v := strings.Join(strings.Fields(s), " "); v != "" {
			result = append(result, v)
		}
	}
	return strings.Join(result, sep)
}

func (a Fields) Full() string {
	if a.CountryCode == "CN" {
		return Join("\n", Join(" ", a.Country, a.State, a.City), Join(" ", a.Street, a.Unit), a.Postal)
	}
	cityLine := Join(" ", Join(", ", a.City, cmp.Or(a.StateCode(), a.State)), a.Postal)
	return Join("\n", a.Street, a.Unit, cityLine, a.Country)
}
