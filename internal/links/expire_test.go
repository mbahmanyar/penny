package links

import (
	"errors"
	"slices"
	"testing"
	"time"

	"penny/internal/destination"
	"penny/internal/users"
)

func utm(source string) destination.UTM { return destination.UTM{Source: source} }

// fixedNow is the time that expiry tests run at, a whole minute.
var fixedNow = time.Date(2027, 1, 3, 18, 0, 0, 0, time.UTC)

func atFixedTime(s *Service) { s.now = func() time.Time { return fixedNow } }

func TestCreateWithExpiryAndFallback(t *testing.T) {
	s, _, ali, _ := start(t)
	atFixedTime(s)
	link := create(t, s, ali, Input{Slug: "sale", Expires: "2027-01-03T18:01", Fallback: " https://example.com/offers "})
	if want := fixedNow.Add(time.Minute); link.ExpiresAt == nil || !link.ExpiresAt.Equal(want) || link.FallbackURL != "https://example.com/offers" {
		t.Errorf("created: %v, %q", link.ExpiresAt, link.FallbackURL)
	}
	for what, in := range map[string]Input{
		"expiry now":          {Expires: "2027-01-03T18:00"},
		"expiry in the past":  {Expires: "2026-12-31T23:59"},
		"expiry not a time":   {Expires: "soon"},
		"skipped expiry time": {Expires: "2027-03-28T02:30"},
	} {
		in.Destination = page
		if what == "skipped expiry time" {
			s.zone = zone(t, "Europe/Berlin")
		}
		_, err := s.Create(t.Context(), ali, in)
		wantProblem(t, what, err, "expires_at")
		s.zone = time.UTC
	}
	for what, fallback := range map[string]string{
		"fallback not http": "ftp://example.com", "fallback on Penny": "https://LINKS.example.com/other", "fallback not an address": "offers",
	} {
		_, err := s.Create(t.Context(), ali, Input{Destination: page, Fallback: fallback})
		wantProblem(t, what, err, "fallback_url")
	}
	alone := create(t, s, ali, Input{Slug: "alone", Fallback: "https://example.com/offers"})
	if alone.FallbackURL == "" || alone.ExpiresAt != nil {
		t.Errorf("a fallback without an expiry was not kept: %+v", alone)
	}
	if to, err := s.Follow(t.Context(), "alone"); to != page || err != nil {
		t.Errorf("a fallback without an expiry had an effect: %q, %v", to, err)
	}
}

func TestExpiredLinks(t *testing.T) {
	s, _, ali, _ := start(t)
	atFixedTime(s)
	with := create(t, s, ali, Input{Slug: "with", Expires: "2027-01-03T18:01", Fallback: "https://example.com/offers?a=1#top",
		UTM: utm("news")})
	create(t, s, ali, Input{Slug: "without", Expires: "2027-01-03T18:01"})
	follow := func(what, slug, want string, wantErr error) {
		t.Helper()
		if to, err := s.Follow(t.Context(), slug); to != want || !errors.Is(err, wantErr) {
			t.Errorf("%s: %q, %v", what, to, err)
		}
	}
	follow("a minute before", "with", page+"?utm_source=news", nil)
	s.now = func() time.Time { return fixedNow.Add(time.Minute) }
	follow("at the moment, with a fallback", "with", "https://example.com/offers?a=1#top", nil)
	follow("at the moment, without one", "without", "", ErrExpired)

	// Editing other fields keeps a stored expiry that has passed.
	check(t, "title of an expired link", s.Edit(t.Context(), ali, with.ID, Input{Destination: page, Title: "New",
		Expires: "2027-01-03T18:01", Fallback: "https://example.com/offers?a=1#top", UTM: utm("news")}))
	got, _ := s.Get(t.Context(), ali, with.ID)
	if got.Title != "New" || got.ExpiresAt == nil || !got.ExpiresAt.Equal(fixedNow.Add(time.Minute)) {
		t.Errorf("after editing the title: %+v", got)
	}
	// So does a change of time zone, which only changes how the text looks.
	s.zone = zone(t, "Asia/Tehran")
	check(t, "after a change of zone", s.Edit(t.Context(), ali, with.ID, Input{Destination: page, Expires: "2027-01-03T21:31"}))
	if got, _ := s.Get(t.Context(), ali, with.ID); got.ExpiresAt == nil || !got.ExpiresAt.Equal(fixedNow.Add(time.Minute)) {
		t.Errorf("after a change of zone: %v", got.ExpiresAt)
	}
	s.zone = time.UTC
	wantProblem(t, "another past time", s.Edit(t.Context(), ali, with.ID, Input{Destination: page, Expires: "2027-01-03T17:00"}), "expires_at")
	var problems users.FieldErrors
	if err := s.Edit(t.Context(), ali, with.ID, Input{Destination: page, Expires: "2027-01-03T17:00", Fallback: "nope"}); !errors.As(err, &problems) ||
		problems["expires_at"] == "" || problems["fallback_url"] == "" {
		t.Errorf("a past expiry and a bad fallback: %v", err)
	}

	check(t, "moved later", s.Edit(t.Context(), ali, with.ID, Input{Destination: page, Expires: "2027-02-01T09:00"}))
	follow("moved later", "with", page, nil)
	check(t, "expiry removed", s.Edit(t.Context(), ali, with.ID, Input{Destination: page}))
	follow("expiry removed", "with", page, nil)
}

func TestExpiredStatusInTheList(t *testing.T) {
	s, _, ali, _ := start(t)
	atFixedTime(s)
	create(t, s, ali, Input{Slug: "active", Expires: "2027-01-03T18:01"})
	create(t, s, ali, Input{Slug: "expired", Expires: "2027-01-03T18:01"})
	both := create(t, s, ali, Input{Slug: "both", Expires: "2027-01-03T18:01"})
	check(t, "disable", s.Disable(t.Context(), ali, both.ID, ""))
	if _, err := s.pool.Exec(t.Context(), "UPDATE links SET expires_at = $1 WHERE slug IN ('expired', 'both')", fixedNow); err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		filter Filter
		want   []string
	}{
		"active":   {Filter{Status: StatusActive}, []string{"active"}},
		"expired":  {Filter{Status: StatusExpired}, []string{"expired"}},
		"disabled": {Filter{Status: StatusDisabled}, []string{"both"}},
		"any":      {Filter{}, []string{"both", "expired", "active"}},
	} {
		if got := slugs(t, s, ali, tc.filter); !slices.Equal(got, tc.want) {
			t.Errorf("%s: got %v, want %v", name, got, tc.want)
		}
	}
	if f := (Filter{Status: StatusExpired}).Clean(users.User{}); f.Status != StatusExpired {
		t.Error("the expired filter was dropped")
	}
}
