package maps

import (
	"regexp"
	"slices"
	"strings"

	"golang.org/x/text/language"
)

// Only a standalone code (optionally qualified by country) uses structured
// search. Never drop street or city text from an ordinary address query.
type postalQuery struct {
	code, country string
}

const ukPattern = "(?:[A-Z]{1,2}[0-9][A-Z0-9]?|GIR) ?[0-9][A-Z]{2}"

var (
	postalLabel = regexp.MustCompile("^(?:邮政编码|邮编|POSTAL CODE|POSTCODE|ZIP(?: CODE)?)[ :：]*")
	numericCode = regexp.MustCompile("^[0-9]{4,6}$")
	zipPlusFour = regexp.MustCompile("^[0-9]{5}-[0-9]{4}$")
	japanCode   = regexp.MustCompile("^[0-9]{3}-[0-9]{4}$")
	ukCode      = regexp.MustCompile("^" + ukPattern + "$")
	ukInAddress = regexp.MustCompile(`(?i)\b` + ukPattern + `\b`)
	canadaCode  = regexp.MustCompile("^[A-Z][0-9][A-Z] ?[0-9][A-Z][0-9]$")
)

func postalCountry(token string) string {
	switch token {
	case "美国", "USA":
		return "US"
	case "中国":
		return "CN"
	case "英国", "UK":
		return "GB"
	case "加拿大":
		return "CA"
	case "日本":
		return "JP"
	}
	if len(token) == 2 && token[0] >= 'A' && token[0] <= 'Z' && token[1] >= 'A' && token[1] <= 'Z' {
		if region, err := language.ParseRegion(token); err == nil && region.IsCountry() {
			return region.String()
		}
	}
	return ""
}

func parsePostalQuery(q string) postalQuery {
	q = strings.ToUpper(strings.TrimSpace(q))
	q = strings.Map(func(r rune) rune {
		switch {
		case r >= '０' && r <= '９':
			return r - '０' + '0'
		case r == ',' || r == '，':
			return ' '
		}
		return r
	}, q)
	label := postalLabel.FindString(q)
	fields := strings.Fields(q[len(label):])
	if len(fields) == 0 {
		return postalQuery{}
	}
	var country string
	if len(fields) > 1 {
		if cc := postalCountry(fields[0]); cc != "" {
			country, fields = cc, fields[1:]
		} else if cc := postalCountry(fields[len(fields)-1]); cc != "" {
			country, fields = cc, fields[:len(fields)-1]
		}
	}
	code := strings.Join(fields, " ")
	if country == "" && strings.HasPrefix(label, "ZIP") {
		country = "US"
	}
	switch {
	case zipPlusFour.MatchString(code) && (country == "" || country == "US"):
		// Use only the area. Don't send a delivery-specific extension.
		code, country = code[:5], "US"
	case canadaCode.MatchString(code) && (country == "" || country == "CA"):
		code, country = code[:3]+" "+code[len(code)-3:], "CA"
	case ukCode.MatchString(code) && (country == "" || country == "GB"):
		code, country = strings.TrimSpace(code[:len(code)-3])+" "+code[len(code)-3:], "GB"
	case japanCode.MatchString(code) && (country == "" || country == "JP"):
		country = "JP"
	case numericCode.MatchString(code):
		// The same number can identify different areas in different countries.
		// Preserve leading zeros and keep unqualified numeric searches global.
	default:
		return postalQuery{}
	}
	return postalQuery{code: code, country: country}
}

func (p postalQuery) matches(code, country string) bool {
	compact := func(s string) string {
		return strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(s), " ", ""), "-", "")
	}
	return strings.EqualFold(compact(code), compact(p.code)) && (p.country == "" || strings.EqualFold(country, p.country))
}

// Keep the country visible even for long or multilingual place names. OSM
// sometimes supplies several scripts for the same name separated by ';'.
func (p postalQuery) add(results []SearchResult, source, country, locality, details string, lat, lng float64) []SearchResult {
	country = strings.ToUpper(country)
	var parts []string
	seen := map[string]bool{"": true}
	for _, part := range append([]string{locality}, strings.Split(details, ",")...) {
		part, _, _ = strings.Cut(part, ";")
		part = strings.TrimSpace(part)
		if !seen[part] && !p.matches(part, country) {
			parts = append(parts, part)
			seen[part] = true
		}
	}
	title := p.code
	if len(parts) > 0 {
		title += " · " + parts[0]
		parts = parts[1:]
	}
	result := SearchResult{
		Source: source, PostalCode: p.code, CountryCode: country,
		Name: title, Sub: strings.Join(parts, " · "), Latitude: lat, Longitude: lng,
	}
	// Prefer a US ZIP or Chinese postal code without excluding foreign matches.
	if p.country == "" && ((len(p.code) == 5 && country == "US") || (len(p.code) == 6 && country == "CN")) {
		return slices.Insert(results, 0, result)
	}
	return append(results, result)
}

// PostalCode identifies a postcode query without exposing provider-specific parsing.
func PostalCode(query string) string { return parsePostalQuery(query).code }
