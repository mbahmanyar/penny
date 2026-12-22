package links

import (
	"testing"
	"time"
)

func zone(t *testing.T, name string) *time.Location {
	t.Helper()
	z, err := time.LoadLocation(name)
	if err != nil {
		t.Fatal(err)
	}
	return z
}

func TestReadExpiry(t *testing.T) {
	berlin, lordHowe := zone(t, "Europe/Berlin"), zone(t, "Australia/Lord_Howe")
	for _, tc := range []struct {
		name, text string
		zone       *time.Location
		want       time.Time // zero means none
	}{
		{"UTC", "2027-01-03T18:00", time.UTC, time.Date(2027, 1, 3, 18, 0, 0, 0, time.UTC)},
		{"Berlin in winter", "2027-01-03T18:00", berlin, time.Date(2027, 1, 3, 17, 0, 0, 0, time.UTC)},
		{"Berlin in summer", "2027-07-03T18:00", berlin, time.Date(2027, 7, 3, 16, 0, 0, 0, time.UTC)},
		{"spaces around", " 2027-01-03T18:00 ", time.UTC, time.Date(2027, 1, 3, 18, 0, 0, 0, time.UTC)},
		{"empty", "", berlin, time.Time{}},
		{"repeated hour gives the earlier moment", "2027-10-31T02:30", berlin, time.Date(2027, 10, 31, 0, 30, 0, 0, time.UTC)},
		{"repeated half hour on Lord Howe", "2027-04-04T01:45", lordHowe, time.Date(2027, 4, 3, 14, 45, 0, 0, time.UTC)},
	} {
		got, problem := readExpiry(tc.text, tc.zone)
		switch {
		case problem != "":
			t.Errorf("%s: %s", tc.name, problem)
		case tc.want.IsZero() && got != nil:
			t.Errorf("%s: got %v, want none", tc.name, got)
		case !tc.want.IsZero() && (got == nil || !got.Equal(tc.want)):
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
	for name, text := range map[string]string{
		"skipped hour":         "2027-03-28T02:30",
		"with seconds":         "2027-01-03T18:00:30",
		"date only":            "2027-01-03",
		"no such day":          "2027-02-30T18:00",
		"words":                "tomorrow",
		"skipped on Lord Howe": "2027-10-03T02:15",
		"another format":       "03.01.2027 18:00",
	} {
		zoneFor := berlin
		if name == "skipped on Lord Howe" {
			zoneFor = lordHowe
		}
		if got, problem := readExpiry(text, zoneFor); problem == "" {
			t.Errorf("%s: accepted as %v", name, got)
		}
	}
	if _, problem := readExpiry("2027-03-28T02:30", berlin); problem == "" || problem == "Enter a date and a time." {
		t.Errorf("a skipped time needs its own message, got %q", problem)
	}
}

func TestExpiryText(t *testing.T) {
	berlin := zone(t, "Europe/Berlin")
	moment := time.Date(2027, 10, 31, 0, 30, 0, 0, time.UTC)
	if got := ExpiryText(&moment, berlin); got != "2027-10-31T02:30" {
		t.Errorf("got %q", got)
	}
	if got := ExpiryText(nil, berlin); got != "" {
		t.Errorf("none: got %q", got)
	}
	// The text of a moment reads back as the same moment, in every zone.
	for _, name := range []string{"UTC", "Europe/Berlin", "America/New_York", "Australia/Lord_Howe", "Asia/Tehran"} {
		z := zone(t, name)
		for m := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC); m.Year() == 2027; m = m.Add(97 * time.Minute) {
			got, problem := readExpiry(ExpiryText(&m, z), z)
			if problem != "" || !got.Equal(m) {
				// Only the later of two repeated moments may read back differently.
				if earlier := m.Add(-time.Hour); problem != "" || ExpiryText(&earlier, z) != ExpiryText(&m, z) && got.After(m) {
					t.Errorf("%s %v: read back as %v, %q", name, m, got, problem)
				}
			}
		}
	}
}
