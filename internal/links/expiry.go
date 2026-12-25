package links

import (
	"strings"
	"time"
)

// ExpiryLayout is how an expiry is typed: the value of a datetime-local field,
// in the instance time zone.
const ExpiryLayout = "2006-01-02T15:04"

// ExpiryText is an expiry as the form shows it, or "" for none.
func ExpiryText(t *time.Time, zone *time.Location) string {
	if t == nil {
		return ""
	}
	return t.In(zone).Format(ExpiryLayout)
}

// readExpiry reads a typed expiry, to the minute. Empty text means none. A time
// that the clocks skip on that day is refused; a time that occurs twice means
// the first of the two.
func readExpiry(text string, zone *time.Location) (*time.Time, string) {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil, ""
	}
	t, err := time.ParseInLocation(ExpiryLayout, text, zone)
	if err != nil {
		return nil, "Enter a date and a time."
	}
	if t.Format(ExpiryLayout) != text {
		return nil, "This time does not exist on that day, because the clocks change. Choose another time."
	}
	// Go may pick either of two moments that show the same time. If the same
	// text also fits before the last change of offset, take that one.
	if start, _ := t.ZoneBounds(); !start.IsZero() {
		_, before := start.Add(-time.Second).Zone()
		_, now := t.Zone()
		if earlier := t.Add(time.Duration(now-before) * time.Second); earlier.Before(start) && earlier.Format(ExpiryLayout) == text {
			t = earlier
		}
	}
	t = t.UTC()
	return &t, ""
}
