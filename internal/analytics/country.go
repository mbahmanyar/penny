package analytics

import (
	"cmp"
	"fmt"
	"log/slog"
	"net/netip"
	"os"
	"regexp"
	"strings"

	"github.com/oschwald/maxminddb-golang/v2"
	"golang.org/x/text/language"
	"golang.org/x/text/language/display"
)

// CountryLookup returns the code of the country that an address belongs to, or
// "" if it is unknown.
type CountryLookup func(netip.Addr) string

// OpenCountries returns a lookup in a GeoLite2 file. Penny works without one: an
// empty path gives nil, and so does a file that cannot be used, with a warning.
func OpenCountries(path string, log *slog.Logger) CountryLookup {
	if path == "" {
		return nil
	}
	lookUp, err := openCountries(path)
	if err != nil {
		log.Warn("The country database in GEOIP_DB_PATH cannot be used, so Penny does without it.", "reason", err)
		return nil
	}
	return lookUp
}

func openCountries(path string) (CountryLookup, error) {
	// The library could also map the file into memory. Penny would then crash if
	// someone copied a new version over it.
	content, err := os.ReadFile(path) //nolint:gosec // the operator chooses the file
	if err != nil {
		return nil, err
	}
	db, err := maxminddb.OpenBytes(content)
	if err != nil {
		return nil, err
	}
	// Other kinds would open, and then know no country. City files hold the same
	// field as country files.
	if kind := db.Metadata.DatabaseType; !strings.Contains(kind, "Country") && !strings.Contains(kind, "City") {
		return nil, fmt.Errorf("the file holds %q instead of countries", kind)
	}
	return func(address netip.Addr) string {
		var code string
		// An error can quote the address, so it must not be logged.
		if db.Lookup(address.Unmap()).DecodePath(&code, "country", "iso_code") != nil {
			return ""
		}
		return code
	}, nil
}

var countryCode = regexp.MustCompile(`^[A-Z]{2}$`)

// country works out the country of a visit: from the header if it has a usable
// value, and otherwise from the database. The result is always two capital
// letters, or empty for unknown.
func (r *Recorder) country(v Visit) (code string) {
	switch {
	case v.Country == "XX", v.Country == "ZZ", v.Country == "T1": // unknown to the CDN, and Tor
		return ""
	case countryCode.MatchString(v.Country):
		return v.Country
	case r.lookUp == nil:
		return ""
	}
	// A damaged file costs the country, and not the click.
	defer func() { _ = recover() }()
	if found := r.lookUp(v.Address); found != "XX" && found != "ZZ" && countryCode.MatchString(found) {
		return found
	}
	return ""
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
