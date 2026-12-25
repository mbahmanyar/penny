package analytics

import (
	"cmp"
	"regexp"

	"golang.org/x/text/language"
	"golang.org/x/text/language/display"
)

var countryCode = regexp.MustCompile(`^[A-Z]{2}$`)

// country is what the country header says about a visit: two capital letters,
// or empty for unknown.
func country(header string) string {
	// XX and ZZ are what a CDN says when it does not know. T1, its word for Tor,
	// is no pair of letters.
	if header == "XX" || header == "ZZ" || !countryCode.MatchString(header) {
		return ""
	}
	return header
}

var countryNames = display.English.Regions()

// countryName returns the English name of a country, or its code if it has none.
func countryName(code string) string {
	region, err := language.ParseRegion(code)
	if err != nil {
		return code
	}
	return cmp.Or(countryNames.Name(region), code)
}
