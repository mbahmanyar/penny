package analytics

import (
	"testing"
	"time"
)

func TestCountryFromTheHeader(t *testing.T) {
	for header, want := range map[string]string{
		"DE": "DE",
		"XK": "XK",
		"":   "",
		// The CDN does not know, or the visitor uses Tor.
		"XX": "",
		"T1": "",
		"ZZ": "",
		// Malformed, so as good as no header. The table would refuse these, and
		// with them a whole batch.
		"de":       "",
		"xx":       "",
		"DEU":      "",
		"D":        "",
		"D1":       "",
		"T2":       "",
		" DE":      "",
		"DE\n":     "",
		"DE,FR":    "",
		"ÄÖ":       "",
		"\x00\xff": "",
	} {
		if got := country(header); got != want {
			t.Errorf("%q: got %q, want %q", header, got, want)
		}
	}
}

func TestCountryOfAStoredClick(t *testing.T) {
	r := record(t, 1, never)
	r.stop(time.Second) // from here on, the test does the worker's part
	for _, header := range []string{"DE", "", "XX", "T1", "de", "not a code"} {
		r.takeIn(Visit{LinkID: 1, Time: time.Now(), Country: header})
	}
	if err := r.write(t.Context(), r.waiting); err != nil {
		t.Fatal(err)
	}
	r.wantStored(6)
	if n := r.count("SELECT count(*) FROM clicks WHERE country = 'DE'"); n != 1 {
		t.Errorf("%d clicks from the header's country", n)
	}
	if n := r.count("SELECT count(*) FROM clicks WHERE country = ''"); n != 5 || r.lostClicks() != 0 {
		t.Errorf("%d clicks from an unknown country, and %d lost", n, r.lostClicks())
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
