package links

import (
	"errors"
	"fmt"
	"slices"
	"testing"

	"penny/internal/users"
)

func TestOtherPeoplesLinksAreHidden(t *testing.T) {
	s, _, ali, sara := start(t)
	link := create(t, s, ali, Input{Slug: "sale", Tags: "secret"})
	_, getErr := s.Get(t.Context(), sara, link.ID)
	for what, err := range map[string]error{
		"get":      getErr,
		"edit":     s.Edit(t.Context(), sara, link.ID, Input{Destination: "https://example.com/other"}),
		"bad edit": s.Edit(t.Context(), sara, link.ID, Input{}),
		"disable":  s.Disable(t.Context(), sara, link.ID),
		"enable":   s.Enable(t.Context(), sara, link.ID),
		"delete":   s.Delete(t.Context(), sara, link.ID),
		"nobody":   s.Delete(t.Context(), users.User{}, link.ID),
	} {
		if !errors.Is(err, users.ErrNotFound) {
			t.Errorf("%s: %v", what, err)
		}
	}
	if to, err := s.Follow(t.Context(), "sale"); err != nil || to != page {
		t.Errorf("the link changed: %q, %v", to, err)
	}
	for _, f := range []Filter{{Everyone: true}, {OwnerID: ali.ID}, {Search: "sale"}} {
		if got := slugs(t, s, sara, f); len(got) != 0 {
			t.Errorf("%+v: sees %v", f, got)
		}
	}
	if _, err := s.CountOwned(t.Context(), sara, ali.ID); !errors.Is(err, users.ErrNotFound) {
		t.Errorf("count: %v", err)
	}
}

func TestAdminsManageEveryLink(t *testing.T) {
	s, admin, ali, sara := start(t)
	create(t, s, admin, Input{Slug: "mine"})
	link := create(t, s, ali, Input{Slug: "alis", Destination: "https://example.com/private"})
	create(t, s, sara, Input{Slug: "saras"})
	for name, tc := range map[string]struct {
		filter Filter
		want   []string
	}{
		"own by default": {Filter{}, []string{"mine"}},
		"everyone":       {Filter{Everyone: true}, []string{"saras", "alis", "mine"}},
		"one owner":      {Filter{OwnerID: ali.ID}, []string{"alis"}},
		"unknown owner":  {Filter{OwnerID: 99}, []string{}},
		"with a search":  {Filter{Everyone: true, Search: "ALI"}, []string{"alis"}},
	} {
		if got := slugs(t, s, admin, tc.filter); !slices.Equal(got, tc.want) {
			t.Errorf("%s: %v", name, got)
		}
	}

	check(t, "edit", s.Edit(t.Context(), admin, link.ID, Input{Destination: "https://example.com/private2"}))
	for range 2 {
		check(t, "disable", s.Disable(t.Context(), admin, link.ID))
	}
	if got, err := s.Get(t.Context(), admin, link.ID); err != nil || got.OwnerID != ali.ID || got.OwnerName != "Ali" || !got.Disabled() {
		t.Errorf("got %+v, %v", got, err)
	}
	check(t, "enable by the owner", s.Enable(t.Context(), ali, link.ID))
	check(t, "disable by the owner", s.Disable(t.Context(), ali, link.ID))
	for range 2 {
		check(t, "enable", s.Enable(t.Context(), admin, link.ID))
	}
	check(t, "delete", s.Delete(t.Context(), admin, link.ID))

	own := create(t, s, admin, Input{})
	check(t, "own link", s.Delete(t.Context(), admin, own.ID))

	var events []string
	if err := s.pool.QueryRow(t.Context(), `SELECT array_agg(event ORDER BY id) FROM audit_log
		WHERE user_id = $1 AND target = '2 alis' AND source = 'web'`, admin.ID).Scan(&events); err != nil {
		t.Fatal(err)
	}
	if want := []string{eventEdited, eventDisabled, eventEnabled, eventDeleted}; !slices.Equal(events, want) {
		t.Errorf("audit log: %v", events)
	}
	if n := count(t, s, "SELECT count(*) FROM audit_log"); n != 4 {
		t.Errorf("%d audit entries, want 4", n)
	}
}

func TestOtherPeoplesExpiryAndPassword(t *testing.T) {
	s, admin, ali, sara := start(t)
	link := create(t, s, ali, Input{Slug: "sale"})
	const fallback = "https://example.com/private-fallback"
	change := Input{Destination: page, Expires: "2099-01-01T12:00", Fallback: fallback, Password: "open sesame"}
	check(t, "admin", s.Edit(t.Context(), admin, link.ID, change))
	got, err := s.Get(t.Context(), ali, link.ID)
	if err != nil || got.ExpiresAt == nil || got.FallbackURL != fallback || !got.HasPassword {
		t.Fatalf("after the admin's change: %+v, %v", got, err)
	}
	if n := count(t, s, "SELECT count(*) FROM audit_log WHERE event = 'link_edited' AND user_id = $1 AND target = $2",
		admin.ID, fmt.Sprintf("%d sale", link.ID)); n != 1 {
		t.Errorf("%d audit entries", n)
	}
	if n := count(t, s, "SELECT count(*) FROM audit_log a WHERE a::text LIKE '%sesame%' OR a::text LIKE '%private-fallback%'"); n != 0 {
		t.Error("the audit log holds the password or the fallback address")
	}

	hash := *storedHash(t, s, link.ID)
	entries := count(t, s, "SELECT count(*) FROM audit_log")
	for what, in := range map[string]Input{
		"expiry":          {Destination: page},
		"fallback":        {Destination: page, Expires: "2099-01-01T12:00", Fallback: "https://example.com/other"},
		"password":        {Destination: page, Expires: "2099-01-01T12:00", Fallback: fallback, Password: "other one"},
		"remove password": {Destination: page, Expires: "2099-01-01T12:00", Fallback: fallback, RemovePassword: true},
	} {
		if err := s.Edit(t.Context(), sara, link.ID, in); !errors.Is(err, users.ErrNotFound) {
			t.Errorf("%s: %v", what, err)
		}
	}
	after, _ := s.Get(t.Context(), ali, link.ID)
	if !after.ExpiresAt.Equal(*got.ExpiresAt) || after.FallbackURL != fallback || *storedHash(t, s, link.ID) != hash ||
		count(t, s, "SELECT count(*) FROM audit_log") != entries {
		t.Error("someone without access changed the link")
	}
}
