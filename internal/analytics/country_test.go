package analytics

import (
	"bytes"
	"log/slog"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSourcesOfTheCountry(t *testing.T) {
	const none = "no database"
	for _, tc := range []struct {
		header, database string
		want             string
		asked            bool // whether the database is
	}{
		{"DE", "FR", "DE", false},
		{"DE", none, "DE", false},
		{"XK", "FR", "XK", false},
		{"", "FR", "FR", true},
		{"", "", "", true},
		{"", none, "", false},
		// The CDN does not know, or the visitor uses Tor.
		{"XX", "FR", "", false},
		{"T1", "FR", "", false},
		{"XX", none, "", false},
		{"ZZ", "FR", "", false},
		{"ZZ", none, "", false},
		// Malformed, so as good as no header.
		{"de", "FR", "FR", true},
		{"xx", "FR", "FR", true},
		{"DEU", "FR", "FR", true},
		{"D", "FR", "FR", true},
		{"D1", "FR", "FR", true},
		{"T2", "FR", "FR", true},
		{" DE", "FR", "FR", true},
		{"DE\n", "FR", "FR", true},
		{"DE,FR", "AT", "AT", true},
		{"ÄÖ", "FR", "FR", true},
		{"\x00\xff", "FR", "FR", true},
		{"DEU", none, "", false},
		// The table would refuse these, and with them a whole batch.
		{"", "fr", "", true},
		{"", "FRA", "", true},
		{"", "T1", "", true},
		{"", "FR\n", "", true},
		{"", "\x00\xff", "", true},
		{"", "XX", "", true},
		{"", "ZZ", "", true},
	} {
		asked := false
		r := &Recorder{}
		if tc.database != none {
			r.lookUp = func(address netip.Addr) string {
				asked = true
				if address.String() != privateAddress {
					t.Errorf("%+v: the database is asked about %s", tc, address)
				}
				return tc.database
			}
		}
		if got := r.country(Visit{Country: tc.header, Address: netip.MustParseAddr(privateAddress)}); got != tc.want || asked != tc.asked {
			t.Errorf("%+v: got %q, asked: %t", tc, got, asked)
		}
	}
}

// The country is worked out by the recorder's goroutine. A lookup that fails
// costs the country, and not the click.
func TestCountryOfAStoredClick(t *testing.T) {
	r := record(t, 1, never)
	r.stop(time.Second) // from here on, the test does the worker's part
	r.lookUp = func(address netip.Addr) string {
		switch address.String() {
		case "198.51.100.1":
			return "AT"
		case "198.51.100.2":
			return "not a code"
		}
		panic("quoted " + address.String())
	}
	for _, v := range []Visit{
		{Country: "DE"},
		{Address: netip.MustParseAddr("198.51.100.1")},
		{Address: netip.MustParseAddr("198.51.100.2")},
		{Address: netip.MustParseAddr(privateAddress)},
		{}, // the address could not be read
		{Country: "de"},
	} {
		v.LinkID, v.Time = 1, time.Now()
		r.takeIn(v)
	}
	if err := r.write(t.Context(), r.waiting); err != nil {
		t.Fatal(err)
	}
	r.wantStored(6)
	if n := r.count("SELECT count(*) FROM clicks WHERE country = 'DE'"); n != 1 {
		t.Errorf("%d clicks from the header's country", n)
	}
	if n := r.count("SELECT count(*) FROM clicks WHERE country = 'AT'"); n != 1 {
		t.Errorf("%d clicks from the database's country", n)
	}
	if n := r.count("SELECT count(*) FROM clicks WHERE country = ''"); n != 4 || r.lostClicks() != 0 {
		t.Errorf("%d clicks from an unknown country, and %d lost", n, r.lostClicks())
	}
}

// countryFile writes a tiny country database into a folder of the test: every
// address below 128.0.0.0 has the record, and no other. It follows
// https://maxmind.github.io/MaxMind-DB/.
func countryFile(t *testing.T, kind, record string) string {
	t.Helper()
	number := func(n byte) string { return "\xA1" + string([]byte{n}) }
	content := "\x00\x00\x11" + "\x00\x00\x01" + // one node: the record on the left, nothing on the right
		strings.Repeat("\x00", 16) + record +
		"\xAB\xCD\xEFMaxMind.com" + "\xE5" +
		text("binary_format_major_version") + number(2) + text("ip_version") + number(4) +
		text("node_count") + number(1) + text("record_size") + number(24) + text("database_type") + text(kind)
	file := filepath.Join(t.TempDir(), "countries")
	if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return file
}

// text is a text of up to 28 bytes as the file holds it, and entry a map with
// one entry.
func text(s string) string         { return string([]byte{0x40 | byte(len(s))}) + s }
func entry(name, v string) string  { return "\xE1" + text(name) + v }
func isoRecord(code string) string { return entry("country", entry("iso_code", text(code))) }

func TestLookingUpAnAddress(t *testing.T) {
	addresses := []string{"81.2.69.142", "::ffff:81.2.69.142", "192.168.1.1", "203.0.113.77", "2001:db8::1", ""}
	for name, tc := range map[string]struct {
		kind, record string
		want         string // for the first two addresses; all others are unknown
	}{
		"country file":        {"GeoLite2-Country", isoRecord("DE"), "DE"},
		"city file":           {"GeoLite2-City", isoRecord("DE"), "DE"},
		"no country":          {"GeoLite2-Country", entry("continent", entry("code", text("EU"))), ""},
		"no code":             {"GeoLite2-Country", entry("country", entry("geoname_id", "\xA1\x01")), ""},
		"code is a number":    {"GeoLite2-Country", entry("country", entry("iso_code", "\xA1\x01")), ""},
		"country is a text":   {"GeoLite2-Country", entry("country", text("DE")), ""},
		"record is cut short": {"GeoLite2-Country", "\xE1\x47coun", ""},
	} {
		var logs bytes.Buffer
		lookUp := OpenCountries(countryFile(t, tc.kind, tc.record), slog.New(slog.NewJSONHandler(&logs, nil)))
		if lookUp == nil {
			t.Errorf("%s: not opened: %s", name, &logs)
			continue
		}
		for i, address := range addresses {
			parsed, _ := netip.ParseAddr(address) // the empty one stays invalid
			want := ""
			if i < 2 {
				want = tc.want
			}
			if got := lookUp(parsed); got != want {
				t.Errorf("%s: %q is in %q, want %q", name, address, got, want)
			}
		}
		if logs.Len() > 0 {
			t.Errorf("%s: log:\n%s", name, &logs)
		}
	}
}

func TestUnusableCountryDatabase(t *testing.T) {
	write := func(content string) string {
		file := filepath.Join(t.TempDir(), "countries")
		if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return file
	}
	whole, err := os.ReadFile(countryFile(t, "GeoLite2-Country", isoRecord("DE")))
	if err != nil {
		t.Fatal(err)
	}
	for name, file := range map[string]string{
		"missing":        filepath.Join(t.TempDir(), "missing.mmdb"),
		"folder":         t.TempDir(),
		"empty":          write(""),
		"something":      write("<html>Sign in to download</html>"),
		"cut short":      write(string(whole[:len(whole)-30])),
		"only its end":   write(string(whole[30:])),
		"another kind":   countryFile(t, "GeoLite2-ASN", entry("autonomous_system_number", "\xA1\x01")),
		"without a kind": countryFile(t, "", isoRecord("DE")),
	} {
		t.Run(name, func(t *testing.T) {
			var logs bytes.Buffer
			lookUp := OpenCountries(file, slog.New(slog.NewJSONHandler(&logs, nil)))
			if lookUp != nil {
				t.Fatal("the file is used")
			}
			if got := logs.String(); strings.Count(got, "\n") != 1 || !strings.Contains(got, `"level":"WARN"`) || !strings.Contains(got, "GEOIP_DB_PATH") {
				t.Errorf("want one warning that names the setting, got:\n%s", got)
			}
		})
	}
	var logs bytes.Buffer
	if lookUp := OpenCountries("", slog.New(slog.NewJSONHandler(&logs, nil))); lookUp != nil || logs.Len() > 0 {
		t.Errorf("without the setting, log:\n%s", &logs)
	}
}

func TestCountryNames(t *testing.T) {
	for code, want := range map[string]string{
		"DE": "Germany", "GB": "United Kingdom", "IR": "Iran", "CI": "Côte d’Ivoire", "XK": "Kosovo",
		"XA": "XA", "QM": "QM", // no country has these
		"": "",
	} {
		if got := countryName(code); got != want {
			t.Errorf("%s is %q, want %q", code, got, want)
		}
	}
}
