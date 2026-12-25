package analytics

import (
	"slices"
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

// read is a period that must not be refused.
func (r Range) read(t *testing.T, now time.Time, zone *time.Location) Period {
	t.Helper()
	p, problems := r.period(now, zone)
	if len(problems) > 0 {
		t.Fatalf("%+v at %v: %v", r, now, problems)
	}
	return p
}

func TestPeriods(t *testing.T) {
	berlin := zone(t, "Europe/Berlin")
	utc := func(month time.Month, day, hour int) time.Time {
		return time.Date(2026, month, day, hour, 0, 0, 0, time.UTC)
	}
	// In Berlin it is already 00:45 on 22 December.
	now := time.Date(2026, 12, 21, 23, 45, 6, 7000, time.UTC)
	for _, tc := range []struct {
		name       string
		in         Range
		zone       *time.Location
		applied    string
		starts     int
		first      time.Time
		last       time.Time // the start of the last hour or day
		end        time.Time
		wantHourly bool
	}{
		{"24 hours", Range{Name: "24h"}, time.UTC, "24h", 24, utc(12, 21, 0), utc(12, 21, 23), now, true},
		{"7 days", Range{Name: "7d"}, time.UTC, "7d", 7, utc(12, 15, 0), utc(12, 21, 0), now, false},
		{"30 days", Range{Name: "30d"}, time.UTC, "30d", 30, utc(11, 22, 0), utc(12, 21, 0), now, false},
		{"90 days", Range{Name: "90d"}, time.UTC, "90d", 90, utc(9, 23, 0), utc(12, 21, 0), now, false},
		{"custom", Range{Name: "custom", From: "2026-12-01", To: " 2026-12-03 "}, time.UTC, "custom", 3,
			utc(12, 1, 0), utc(12, 3, 0), utc(12, 4, 0), false},

		{"24 hours in Berlin", Range{Name: "24h"}, berlin, "24h", 24, utc(12, 21, 0), utc(12, 21, 23), now, true},
		{"7 days in Berlin", Range{Name: "7d"}, berlin, "7d", 7, utc(12, 15, 23), utc(12, 21, 23), now, false},
		{"30 days in Berlin", Range{Name: "30d"}, berlin, "30d", 30, utc(11, 22, 23), utc(12, 21, 23), now, false},
		// It starts in summer time.
		{"90 days in Berlin", Range{Name: "90d"}, berlin, "90d", 90, utc(9, 23, 22), utc(12, 21, 23), now, false},
		{"custom in Berlin", Range{Name: "custom", From: "2026-10-24", To: "2026-10-26"}, berlin, "custom", 3,
			utc(10, 23, 22), utc(10, 25, 23), utc(10, 26, 23), false},

		{"today only", Range{Name: "custom", From: "2026-12-22", To: "2026-12-22"}, berlin, "custom", 1,
			utc(12, 21, 23), utc(12, 21, 23), now, false},
		{"into the future", Range{Name: "custom", From: "2026-12-20", To: "9999-12-31"}, time.UTC, "custom", 2,
			utc(12, 20, 0), utc(12, 21, 0), now, false},
		{"from the first possible day", Range{Name: "custom", From: "2026-01-01", To: "2026-01-01"}, berlin, "custom", 1,
			time.Date(2025, 12, 31, 23, 0, 0, 0, time.UTC), time.Date(2025, 12, 31, 23, 0, 0, 0, time.UTC), utc(1, 1, 23), false},
		{"not set", Range{}, time.UTC, "30d", 30, utc(11, 22, 0), utc(12, 21, 0), now, false},
		{"unknown, with days that do not count", Range{Name: "24H", From: "2026-12-01", To: "x"}, time.UTC, "30d", 30,
			utc(11, 22, 0), utc(12, 21, 0), now, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := tc.in.read(t, now, tc.zone)
			if p.Range != tc.applied || p.Hourly() != tc.wantHourly || len(p.Starts) != tc.starts {
				t.Fatalf("range %q, by hour %t, %d starts", p.Range, p.Hourly(), len(p.Starts))
			}
			if last := p.Starts[len(p.Starts)-1]; !p.Starts[0].Equal(tc.first) || !last.Equal(tc.last) || !p.End.Equal(tc.end) {
				t.Errorf("from %v, last start %v, until %v", p.Starts[0], last, p.End)
			}
			if p.Starts[0].Location() != tc.zone {
				t.Errorf("times are in %v", p.Starts[0].Location())
			}
		})
	}
}

func TestPeriodAtTheExactHour(t *testing.T) {
	now := time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)
	for name, want := range map[string]int{"24h": 24, "7d": 7} {
		p := Range{Name: name}.read(t, now, time.UTC)
		if len(p.Starts) != want || !p.Starts[want-1].Equal(now) || !p.End.Equal(now) {
			t.Errorf("%s: %d starts, the last at %v, until %v", name, len(p.Starts), p.Starts[len(p.Starts)-1], p.End)
		}
	}
}

func TestRefusedPeriods(t *testing.T) {
	now := time.Date(2026, 12, 21, 23, 45, 0, 0, time.UTC)
	for name, tc := range map[string]struct {
		from, to string
		fields   []string
	}{
		"both missing":              {"", "", []string{"from", "to"}},
		"first missing":             {"", "2026-12-01", []string{"from"}},
		"last missing":              {"2026-12-01", " ", []string{"to"}},
		"first impossible":          {"2026-02-30", "2026-12-01", []string{"from"}},
		"last impossible":           {"2026-02-01", "2026-02-30", []string{"to"}},
		"another format":            {"01.12.2026", "2026-12-1", []string{"from", "to"}},
		"with a time":               {"2026-12-01T00:00", "2026-12-02", []string{"from"}},
		"last before first":         {"2026-12-02", "2026-12-01", []string{"to"}},
		"before 2026":               {"2025-12-31", "2026-12-01", []string{"from"}},
		"after today":               {"2026-12-22", "2026-12-23", []string{"from"}},
		"after today, and reversed": {"2026-12-23", "2026-12-21", []string{"from"}},
	} {
		p, problems := Range{Name: "custom", From: tc.from, To: tc.to}.period(now, time.UTC)
		fields := []string{}
		for field, text := range problems {
			if fields = append(fields, field); text == "" {
				t.Errorf("%s: no message under %s", name, field)
			}
		}
		slices.Sort(fields)
		if !slices.Equal(fields, tc.fields) || p.Starts != nil {
			t.Errorf("%s: problems under %v, want %v; period %+v", name, fields, tc.fields, p)
		}
	}
	// Today depends on the zone: in Berlin, 22 December has begun.
	Range{Name: "custom", From: "2026-12-22", To: "2026-12-23"}.read(t, now, zone(t, "Europe/Berlin"))
}

func TestDaysWithAClockChange(t *testing.T) {
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		zone, day string
		hours     float64
		begins    string // on the clock of that day
	}{
		{"Europe/Berlin", "2026-03-28", 24, "00:00"},
		{"Europe/Berlin", "2026-03-29", 23, "00:00"},
		{"Europe/Berlin", "2026-03-30", 24, "00:00"},
		{"Europe/Berlin", "2026-10-24", 24, "00:00"},
		{"Europe/Berlin", "2026-10-25", 25, "00:00"},
		{"Europe/Berlin", "2026-10-26", 24, "00:00"},
		// The clocks go from midnight to 1:00, so these days have no midnight.
		{"America/Santiago", "2026-09-05", 24, "00:00"},
		{"America/Santiago", "2026-09-06", 23, "01:00"},
		{"Africa/Cairo", "2026-04-24", 23, "01:00"},
		// They go from midnight back to 23:00 on the day before.
		{"America/Santiago", "2026-04-04", 25, "00:00"},
		{"America/Santiago", "2026-04-05", 24, "00:00"},
		// They go from 1:00 back to midnight, which comes twice.
		{"Atlantic/Azores", "2026-10-25", 25, "00:00"},
		{"Australia/Lord_Howe", "2026-04-05", 24.5, "00:00"},
	} {
		p := Range{Name: "custom", From: tc.day, To: tc.day}.read(t, now, zone(t, tc.zone))
		if len(p.Starts) != 1 || p.Starts[0].Format("2006-01-02 15:04") != tc.day+" "+tc.begins || p.End.Sub(p.Starts[0]).Hours() != tc.hours {
			t.Errorf("%s in %s: %v until %v, want %v hours", tc.day, tc.zone, p.Starts, p.End, tc.hours)
		}
	}
}

func TestEveryDayStartsAtItsFirstMoment(t *testing.T) {
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	for _, name := range []string{"UTC", "Europe/Berlin", "America/Santiago", "Atlantic/Azores", "Africa/Cairo", "Asia/Beirut",
		"Asia/Kolkata", "Australia/Lord_Howe", "Pacific/Kiritimati", "Pacific/Pago_Pago"} {
		p := Range{Name: "custom", From: "2026-01-01", To: "2026-12-30"}.read(t, now, zone(t, name))
		if len(p.Starts) != 364 {
			t.Errorf("%s: %d days", name, len(p.Starts))
		}
		for i, start := range p.Starts {
			day := time.Date(2026, 1, 1+i, 0, 0, 0, 0, time.UTC).Format(time.DateOnly)
			if got, before := start.Format(time.DateOnly), start.Add(-1).Format(time.DateOnly); got != day || before >= day {
				t.Errorf("%s: %s starts at %v, and just before it is %s", name, day, start, before)
			}
		}
	}
}

func TestHoursAcrossAClockChange(t *testing.T) {
	for _, tc := range []struct {
		name, zone string
		now        time.Time
		first      string
		around     []string // some hours in a row
	}{
		{"forward", "Europe/Berlin", time.Date(2026, 3, 29, 10, 20, 0, 0, time.UTC), "2026-03-28 12:00 +0100",
			[]string{"2026-03-29 01:00 +0100", "2026-03-29 03:00 +0200"}},
		{"back", "Europe/Berlin", time.Date(2026, 10, 25, 10, 20, 0, 0, time.UTC), "2026-10-24 13:00 +0200",
			[]string{"2026-10-25 02:00 +0200", "2026-10-25 02:00 +0100", "2026-10-25 03:00 +0100"}},
		{"within the repeated hour", "Europe/Berlin", time.Date(2026, 10, 25, 1, 20, 0, 0, time.UTC), "2026-10-24 04:00 +0200",
			[]string{"2026-10-25 02:00 +0200", "2026-10-25 02:00 +0100"}},
		{"half an hour beside UTC", "Asia/Kolkata", time.Date(2026, 12, 22, 10, 20, 0, 0, time.UTC), "2026-12-21 16:00 +0530",
			[]string{"2026-12-22 14:00 +0530", "2026-12-22 15:00 +0530"}},
	} {
		p := Range{Name: "24h"}.read(t, tc.now, zone(t, tc.zone))
		hours := []string{}
		for i, start := range p.Starts {
			hours = append(hours, start.Format("2006-01-02 15:04 -0700"))
			if i > 0 && start.Sub(p.Starts[i-1]) != time.Hour {
				t.Errorf("%s: %v does not follow %v", tc.name, start, p.Starts[i-1])
			}
		}
		at := slices.Index(hours, tc.around[0])
		if len(hours) != 24 || hours[0] != tc.first || at < 0 || !slices.Equal(hours[at:min(at+len(tc.around), 24)], tc.around) {
			t.Errorf("%s: hours are %v", tc.name, hours)
		}
		if last := p.Starts[23]; last.After(tc.now) || tc.now.Sub(last) >= time.Hour {
			t.Errorf("%s: the last hour starts at %v", tc.name, last)
		}
	}
}

func TestKnownRange(t *testing.T) {
	for _, name := range []string{"24h", "7d", "30d", "90d", "custom"} {
		if !KnownRange(name) {
			t.Errorf("%q is a range", name)
		}
	}
	for _, name := range []string{"", "1d", "7D", " 7d", "365d", "Custom", "anything"} {
		if KnownRange(name) {
			t.Errorf("%q is not a range", name)
		}
	}
}
