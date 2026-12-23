package analytics

import (
	"strings"
	"time"

	"penny/internal/users"
)

// The ranges that figures can cover.
const (
	Range24Hours = "24h"
	Range7Days   = "7d"
	Range30Days  = "30d"
	Range90Days  = "90d"
	RangeCustom  = "custom"
)

// lengths is how many days a range has, with today.
var lengths = map[string]int{Range7Days: 7, Range30Days: 30, Range90Days: 90}

// KnownRange reports whether a name is that of a range.
func KnownRange(name string) bool {
	_, ofDays := lengths[name]
	return ofDays || name == Range24Hours || name == RangeCustom
}

// Range is what a person asks for. An unknown name counts as 30 days.
type Range struct {
	Name string
	// From and To are the first and last day of a custom range, as typed. They
	// do not matter for the others.
	From, To string
}

// Period is the time that figures cover, divided into hours or days of the
// instance time zone.
type Period struct {
	Range string // as it was applied
	// Starts holds the start of each hour or day. Each ends where the next one
	// starts, and the last at End.
	Starts []time.Time
	// End is the first moment that is not covered any more.
	End time.Time
}

// Hourly reports whether the period is divided into hours rather than days.
func (p Period) Hourly() bool { return p.Range == Range24Hours }

// days returns the start of each day that the period touches, also when it is
// divided into hours. The first can start before the period does.
func (p Period) days() []time.Time {
	first, last := p.Starts[0], p.Starts[len(p.Starts)-1]
	return days(dayOf(first), dayOf(last), first.Location())
}

const (
	missingDay = "Enter a day that exists, like 2026-12-22."
	tooEarly   = "Choose a day in 2026 or later. Penny has no clicks from before."
	notYet     = "This day is in the future. Choose today or an earlier day."
	wrongOrder = "The last day cannot be before the first."

	firstYear = 2026 // there was no Penny before it
)

// period works out the edges of the range at the time now, or says what is
// wrong with the days of a custom one.
func (r Range) period(now time.Time, zone *time.Location) (Period, users.FieldErrors) {
	p := Period{Range: r.Name, End: now}
	now = now.In(zone)
	today := dayOf(now)
	switch r.Name {
	case Range24Hours:
		// Going back by the clock's minutes, rather than setting the hour, also
		// works within an hour that comes twice.
		sinceHour := time.Duration(now.Minute())*time.Minute + time.Duration(now.Second())*time.Second + time.Duration(now.Nanosecond())
		for i := range 24 {
			p.Starts = append(p.Starts, now.Add(time.Duration(i-23)*time.Hour-sinceHour))
		}
		return p, nil
	case RangeCustom:
		first, last, problems := r.typedDays(today)
		if len(problems) > 0 {
			return Period{}, problems
		}
		if last.Before(today) {
			p.End = startOfDay(last.AddDate(0, 0, 1), zone)
		} else {
			last = today
		}
		p.Starts = days(first, last, zone)
		return p, nil
	}
	length, known := lengths[r.Name]
	if !known {
		p.Range, length = Range30Days, lengths[Range30Days]
	}
	p.Starts = days(today.AddDate(0, 0, 1-length), today, zone)
	return p, nil
}

// typedDays reads the first and last day of a custom range.
func (r Range) typedDays(today time.Time) (first, last time.Time, problems users.FieldErrors) {
	problems = users.FieldErrors{}
	first, err := time.Parse(time.DateOnly, strings.TrimSpace(r.From))
	switch {
	case err != nil:
		problems["from"] = missingDay
	case first.Year() < firstYear:
		problems["from"] = tooEarly
	case first.After(today):
		problems["from"] = notYet
	}
	last, err = time.Parse(time.DateOnly, strings.TrimSpace(r.To))
	switch {
	case err != nil:
		problems["to"] = missingDay
	// With a wrong first day, there is nothing to compare with.
	case problems["from"] == "" && last.Before(first):
		problems["to"] = wrongOrder
	}
	return first, last, problems
}

// A day on the calendar is kept as its midnight in UTC, where every day has 24
// hours, until startOfDay turns it into a moment.

// dayOf returns the day that a clock shows.
func dayOf(t time.Time) time.Time {
	year, month, day := t.Date()
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

// days returns the start of each day from first to last.
func days(first, last time.Time, zone *time.Location) (starts []time.Time) {
	for day := first; !day.After(last); day = day.AddDate(0, 0, 1) {
		starts = append(starts, startOfDay(day, zone))
	}
	return starts
}

// startOfDay returns the first moment of a day in a zone. This is not always
// midnight: where the clocks change at midnight, it can be skipped or come
// twice, and time.Date does not say which moment it picks then.
func startOfDay(day time.Time, zone *time.Location) time.Time {
	// From noon on the day before, look at one stretch between two clock changes
	// after the other.
	at := time.Date(day.Year(), day.Month(), day.Day()-1, 12, 0, 0, 0, zone)
	for {
		_, offset := at.Zone()
		midnight := day.Add(-time.Duration(offset) * time.Second).In(zone)
		_, change := at.ZoneBounds()
		switch {
		case midnight.Before(at): // skipped by the change at this moment
			return at
		case change.IsZero() || midnight.Before(change):
			return midnight
		}
		at = change
	}
}
