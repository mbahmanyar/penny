package links

import (
	"errors"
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
		"disable":  s.Disable(t.Context(), sara, link.ID, ""),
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

	for range 2 {
		check(t, "disable", s.Disable(t.Context(), admin, link.ID, ""))
	}
	if got, err := s.Get(t.Context(), admin, link.ID); err != nil || got.OwnerID != ali.ID || got.OwnerName != "Ali" || !got.Disabled() {
		t.Errorf("got %+v, %v", got, err)
	}
	for range 2 {
		check(t, "enable", s.Enable(t.Context(), admin, link.ID))
	}
	check(t, "disable by the owner", s.Disable(t.Context(), ali, link.ID, ""))
	check(t, "enable after the owner", s.Enable(t.Context(), admin, link.ID))

	own := create(t, s, admin, Input{})
	check(t, "edit own link", s.Edit(t.Context(), admin, own.ID, Input{Destination: "https://example.com/mine"}))
	check(t, "delete own link", s.Delete(t.Context(), admin, own.ID))

	var events []string
	if err := s.pool.QueryRow(t.Context(), `SELECT array_agg(event ORDER BY id) FROM audit_log
		WHERE user_id = $1 AND target = '2 alis' AND source = 'web'`, admin.ID).Scan(&events); err != nil {
		t.Fatal(err)
	}
	if want := []string{eventDisabled, eventEnabled, eventEnabled}; !slices.Equal(events, want) {
		t.Errorf("audit log: %v", events)
	}
	if n := count(t, s, "SELECT count(*) FROM audit_log"); n != 3 {
		t.Errorf("%d audit entries, want 3", n)
	}
}

// snapshot is everything about a link row that a refused change must leave alone.
func snapshot(t *testing.T, s *Service, id int64) string {
	t.Helper()
	var row string
	if err := s.pool.QueryRow(t.Context(), "SELECT l::text FROM links l WHERE id = $1", id).Scan(&row); err != nil {
		t.Fatal(err)
	}
	return row
}

func TestAdminsCannotChangeOtherPeoplesLinks(t *testing.T) {
	s, admin, ali, _ := start(t)
	other := users.User{Name: "Bita", Role: users.RoleAdmin}
	if err := s.pool.QueryRow(t.Context(), "INSERT INTO users (email, name, role) VALUES ('bita@example.com', 'Bita', 'admin') RETURNING id").
		Scan(&other.ID); err != nil {
		t.Fatal(err)
	}
	const fallback = "https://example.com/fallback"
	for owner, link := range map[string]Link{
		"a user's link":        create(t, s, ali, Input{Slug: "alis", Password: "open sesame"}),
		"another admin's link": create(t, s, other, Input{Slug: "bitas", Password: "open sesame"}),
	} {
		before := snapshot(t, s, link.ID)
		entries := count(t, s, "SELECT count(*) FROM audit_log")
		for what, err := range map[string]error{
			"valid edit":      s.Edit(t.Context(), admin, link.ID, Input{Destination: "https://example.com/other", Title: "Mine now"}),
			"invalid edit":    s.Edit(t.Context(), admin, link.ID, Input{Destination: "not an address"}),
			"expiry":          s.Edit(t.Context(), admin, link.ID, Input{Destination: page, Expires: "2099-01-01T12:00", Fallback: fallback}),
			"new password":    s.Edit(t.Context(), admin, link.ID, Input{Destination: page, Password: "other one"}),
			"remove password": s.Edit(t.Context(), admin, link.ID, Input{Destination: page, RemovePassword: true}),
			"delete":          s.Delete(t.Context(), admin, link.ID),
		} {
			if !errors.Is(err, ErrOwnerOnly) {
				t.Errorf("%s, %s: %v", owner, what, err)
			}
		}
		if after := snapshot(t, s, link.ID); after != before {
			t.Errorf("%s changed:\n%s\n%s", owner, before, after)
		}
		if n := count(t, s, "SELECT count(*) FROM audit_log"); n != entries {
			t.Errorf("%s: a refused change was written to the audit log", owner)
		}
	}
}

func TestOtherPeoplesExpiryAndPassword(t *testing.T) {
	s, admin, ali, sara := start(t)
	link := create(t, s, ali, Input{Slug: "sale"})
	const fallback = "https://example.com/private-fallback"
	change := Input{Destination: page, Expires: "2099-01-01T12:00", Fallback: fallback, Password: "open sesame"}
	before := snapshot(t, s, link.ID)
	if err := s.Edit(t.Context(), admin, link.ID, change); !errors.Is(err, ErrOwnerOnly) {
		t.Errorf("admin: %v", err)
	}
	if snapshot(t, s, link.ID) != before || count(t, s, "SELECT count(*) FROM audit_log") != 0 {
		t.Error("the admin's refused change touched the link or the audit log")
	}
	check(t, "owner", s.Edit(t.Context(), ali, link.ID, change))
	got, err := s.Get(t.Context(), ali, link.ID)
	if err != nil || got.ExpiresAt == nil || got.FallbackURL != fallback || !got.HasPassword {
		t.Fatalf("after the owner's change: %+v, %v", got, err)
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

// ownOnly is the same person as an API key lets them act.
func ownOnly(u users.User) users.User {
	u.OwnLinksOnly = true
	return u
}

func TestOwnLinksOnlyHidesOtherPeoplesLinks(t *testing.T) {
	s, admin, ali, _ := start(t)
	create(t, s, admin, Input{Slug: "mine", Tags: "own"})
	link := create(t, s, ali, Input{Slug: "alis", Tags: "secret"})
	held := create(t, s, ali, Input{Slug: "held"})
	check(t, "hold", s.Disable(t.Context(), admin, held.ID, "Old offer"))
	limited := ownOnly(admin)

	entries := count(t, s, "SELECT count(*) FROM audit_log")
	for _, id := range []int64{link.ID, held.ID, 999999} {
		var before string
		if id != 999999 {
			before = snapshot(t, s, id)
		}
		_, getErr := s.Get(t.Context(), limited, id)
		for what, err := range map[string]error{
			"get":         getErr,
			"edit":        s.Edit(t.Context(), limited, id, Input{Destination: "https://example.com/other"}),
			"bad edit":    s.Edit(t.Context(), limited, id, Input{}),
			"disable":     s.Disable(t.Context(), limited, id, ""),
			"bad disable": s.Disable(t.Context(), limited, id, "a\nb"),
			"enable":      s.Enable(t.Context(), limited, id),
			"delete":      s.Delete(t.Context(), limited, id),
		} {
			if !errors.Is(err, users.ErrNotFound) {
				t.Errorf("link %d, %s: %v", id, what, err)
			}
		}
		if id != 999999 && snapshot(t, s, id) != before {
			t.Errorf("link %d changed", id)
		}
	}
	if n := count(t, s, "SELECT count(*) FROM audit_log"); n != entries {
		t.Error("a refused change was written to the audit log")
	}

	for _, f := range []Filter{{}, {Everyone: true}, {OwnerID: ali.ID}, {Everyone: true, OwnerID: ali.ID}} {
		list, err := s.List(t.Context(), limited, f)
		if err != nil || len(list.Links) != 1 || list.Links[0].Slug != "mine" || list.Total != 1 {
			t.Errorf("%+v: lists %+v, %v", f, list, err)
		}
		if owner := f.Owner(limited); owner == nil || *owner != admin.ID {
			t.Errorf("%+v: covers the links of %v", f, owner)
		}
		if tags, err := s.Tags(t.Context(), limited, f); err != nil || !slices.Equal(tags, []string{"own"}) {
			t.Errorf("%+v: tags %v, %v", f, tags, err)
		}
	}
	if got := slugs(t, s, limited, Filter{Everyone: true, Search: "alis"}); len(got) != 0 {
		t.Errorf("found %v", got)
	}
	if n, err := s.CountOwned(t.Context(), limited, ali.ID); !errors.Is(err, users.ErrNotFound) || n != 0 {
		t.Errorf("count: %d, %v", n, err)
	}

	// Without the mark, the same admin still reaches all of it.
	if got := slugs(t, s, admin, Filter{Everyone: true}); !slices.Equal(got, []string{"held", "alis", "mine"}) {
		t.Errorf("without the mark: %v", got)
	}
	if tags, err := s.Tags(t.Context(), admin, Filter{OwnerID: ali.ID}); err != nil || !slices.Equal(tags, []string{"secret"}) {
		t.Errorf("tags without the mark: %v, %v", tags, err)
	}
	if n, err := s.CountOwned(t.Context(), admin, ali.ID); err != nil || n != 2 {
		t.Errorf("count without the mark: %d, %v", n, err)
	}
	if err := s.Edit(t.Context(), admin, link.ID, Input{Destination: page}); !errors.Is(err, ErrOwnerOnly) {
		t.Errorf("edit without the mark: %v", err)
	}
	check(t, "enable without the mark", s.Enable(t.Context(), admin, held.ID))
}

func TestOwnLinksOnlyManagesOwnLinks(t *testing.T) {
	s, admin, ali, _ := start(t)
	link := create(t, s, ali, Input{Slug: "sale"})
	check(t, "hold", s.Disable(t.Context(), admin, link.ID, "Old offer"))
	// Removing Ali moves the link, hold included, to the admin.
	if _, err := s.pool.Exec(t.Context(), "UPDATE links SET user_id = $1 WHERE id = $2", admin.ID, link.ID); err != nil {
		t.Fatal(err)
	}

	limited := ownOnly(admin)
	if moved := get(t, s, limited, link.ID); !moved.Held() || !moved.MayEnable(limited) || !moved.MayChange(limited) {
		t.Errorf("moved link: %+v", moved)
	}
	check(t, "enable a held link", s.Enable(t.Context(), limited, link.ID))
	if got := get(t, s, limited, link.ID); got.Held() || got.Disabled() {
		t.Errorf("still off: %+v", got)
	}
	check(t, "disable", s.Disable(t.Context(), limited, link.ID, ""))
	if get(t, s, limited, link.ID).Held() {
		t.Error("switching off one's own link held it")
	}
	check(t, "edit", s.Edit(t.Context(), limited, link.ID, Input{Destination: "https://example.com/new"}))
	check(t, "delete", s.Delete(t.Context(), limited, link.ID))

	// The mark gives a user nothing: a hold stays closed to them.
	held := create(t, s, ali, Input{})
	check(t, "hold", s.Disable(t.Context(), admin, held.ID, ""))
	if err := s.Enable(t.Context(), ownOnly(ali), held.ID); !errors.Is(err, ErrHeld) {
		t.Errorf("enable by a user: %v", err)
	}
}
