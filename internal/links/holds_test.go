package links

import (
	"errors"
	"strings"
	"testing"
	"time"

	"penny/internal/users"
)

// addAdmin adds a second admin, Bita.
func addAdmin(t *testing.T, s *Service) users.User {
	t.Helper()
	u := users.User{Name: "Bita", Role: users.RoleAdmin}
	if err := s.pool.QueryRow(t.Context(),
		"INSERT INTO users (email, name, role) VALUES ('bita@example.com', 'Bita', 'admin') RETURNING id").Scan(&u.ID); err != nil {
		t.Fatal(err)
	}
	return u
}

func get(t *testing.T, s *Service, actor users.User, id int64) Link {
	t.Helper()
	link, err := s.Get(t.Context(), actor, id)
	if err != nil {
		t.Fatal(err)
	}
	return link
}

func TestAdminHoldsSomeoneElsesLink(t *testing.T) {
	s, admin, ali, _ := start(t)
	atFixedTime(s)
	bita := addAdmin(t, s)
	link := create(t, s, ali, Input{Slug: "sale"})

	const reason = "Leads to an old offer"
	check(t, "hold", s.Disable(t.Context(), admin, link.ID, "  "+reason+" "))
	held := get(t, s, ali, link.ID)
	if !held.Held() || !held.HeldAt.Equal(fixedNow) || !held.DisabledAt.Equal(fixedNow) || held.HeldBy != "Admin" ||
		held.HeldReason != reason {
		t.Fatalf("held link: %+v", held)
	}
	if _, err := s.Follow(t.Context(), "sale"); !errors.Is(err, ErrDisabled) {
		t.Errorf("visitors: %v", err)
	}
	if n := count(t, s, "SELECT count(*) FROM audit_log WHERE event = 'link_disabled' AND user_id = $1", admin.ID); n != 1 {
		t.Errorf("%d audit entries for the hold", n)
	}
	if n := count(t, s, "SELECT count(*) FROM audit_log a WHERE a::text LIKE '%old offer%'"); n != 0 {
		t.Error("the reason is in the audit log")
	}

	if err := s.Enable(t.Context(), ali, link.ID); !errors.Is(err, ErrHeld) {
		t.Errorf("enable by the owner: %v", err)
	}
	if got := get(t, s, ali, link.ID); !got.Held() || !got.Disabled() {
		t.Error("the owner switched a held link on")
	}
	check(t, "edit by the owner", s.Edit(t.Context(), ali, link.ID, Input{Destination: "https://example.com/new"}))
	if got := get(t, s, ali, link.ID); !got.Held() || got.Destination != "https://example.com/new" {
		t.Errorf("after the owner's edit: %+v", got)
	}

	check(t, "a second admin's disable", s.Disable(t.Context(), bita, link.ID, "Another reason"))
	if got := get(t, s, ali, link.ID); got.HeldBy != "Admin" || got.HeldReason != reason || !got.HeldAt.Equal(fixedNow) {
		t.Errorf("a second disable replaced the hold: %+v", got)
	}
	if n := count(t, s, "SELECT count(*) FROM audit_log WHERE user_id = $1", bita.ID); n != 0 {
		t.Error("a disable that changed nothing was written to the audit log")
	}

	check(t, "enable by another admin", s.Enable(t.Context(), bita, link.ID))
	if got := get(t, s, ali, link.ID); got.Held() || got.Disabled() || got.HeldBy != "" || got.HeldReason != "" {
		t.Errorf("after enabling: %+v", got)
	}
	if n := count(t, s, "SELECT count(*) FROM links WHERE held_by IS NOT NULL OR held_reason <> ''"); n != 0 {
		t.Error("enabling left hold details behind")
	}

	check(t, "hold again", s.Disable(t.Context(), admin, link.ID, ""))
	if got := get(t, s, ali, link.ID); !got.Held() || got.HeldReason != "" {
		t.Errorf("a later hold started with a reason: %+v", got)
	}
	check(t, "delete by the owner", s.Delete(t.Context(), ali, link.ID))
}

func TestHoldReasonRules(t *testing.T) {
	s, admin, ali, _ := start(t)
	link := create(t, s, ali, Input{})
	for what, reason := range map[string]string{
		"201 characters":    strings.Repeat("a", 201),
		"control character": "old\noffer",
		"invalid text":      "old \xff offer",
	} {
		wantProblem(t, what, s.Disable(t.Context(), admin, link.ID, reason), "reason")
		if get(t, s, ali, link.ID).Disabled() {
			t.Fatalf("%s: the link was switched off", what)
		}
	}
	check(t, "200 characters", s.Disable(t.Context(), admin, link.ID, " "+strings.Repeat("ä", 200)+" "))
	if got := get(t, s, ali, link.ID); got.HeldReason != strings.Repeat("ä", 200) {
		t.Errorf("reason = %q", got.HeldReason)
	}
}

func TestOwnersOwnStopIsNoHold(t *testing.T) {
	s, admin, ali, _ := start(t)
	atFixedTime(s)
	link := create(t, s, ali, Input{})

	check(t, "owner", s.Disable(t.Context(), ali, link.ID, "ignored, also when too long "+strings.Repeat("a", 300)))
	if got := get(t, s, ali, link.ID); !got.Disabled() || got.Held() || got.HeldReason != "" {
		t.Fatalf("the owner's stop: %+v", got)
	}
	ownStop := *get(t, s, ali, link.ID).DisabledAt

	s.now = func() time.Time { return fixedNow.Add(time.Hour) }
	check(t, "admin on a link that is off", s.Disable(t.Context(), admin, link.ID, "Still wrong"))
	got := get(t, s, ali, link.ID)
	if !got.Held() || !got.HeldAt.Equal(fixedNow.Add(time.Hour)) || !got.DisabledAt.Equal(ownStop) {
		t.Errorf("held after the owner's stop: %+v", got)
	}
	if n := count(t, s, "SELECT count(*) FROM audit_log WHERE event = 'link_disabled' AND user_id = $1", admin.ID); n != 1 {
		t.Errorf("%d audit entries for holding a link that was off", n)
	}
	if err := s.Enable(t.Context(), ali, link.ID); !errors.Is(err, ErrHeld) {
		t.Errorf("the owner got around the hold: %v", err)
	}

	mine := create(t, s, ali, Input{})
	check(t, "owner off", s.Disable(t.Context(), ali, mine.ID, ""))
	check(t, "owner on", s.Enable(t.Context(), ali, mine.ID))
	if get(t, s, ali, mine.ID).Disabled() {
		t.Error("the owner could not switch their own stop off")
	}
}

func TestAdminOwnerCanLiftAnotherAdminsHold(t *testing.T) {
	s, admin, _, _ := start(t)
	bita := addAdmin(t, s)
	link := create(t, s, admin, Input{})
	check(t, "hold", s.Disable(t.Context(), bita, link.ID, "Check this"))
	if got := get(t, s, admin, link.ID); !got.Held() || got.HeldBy != "Bita" {
		t.Fatalf("held: %+v", got)
	}
	check(t, "enable by the owner who is an admin", s.Enable(t.Context(), admin, link.ID))
	if get(t, s, admin, link.ID).Disabled() {
		t.Error("still off")
	}
}

func TestHeldAndExpiredListsAsDisabled(t *testing.T) {
	s, admin, ali, _ := start(t)
	atFixedTime(s)
	link := create(t, s, ali, Input{Expires: fixedNow.Add(time.Hour).Format(ExpiryLayout)})
	check(t, "hold", s.Disable(t.Context(), admin, link.ID, ""))
	s.now = func() time.Time { return fixedNow.Add(2 * time.Hour) }
	page, err := s.List(t.Context(), ali, Filter{Status: StatusDisabled})
	if err != nil || len(page.Links) != 1 || !page.Links[0].Held() || page.Links[0].Status(s.now()) != StatusDisabled {
		t.Errorf("list: %+v, %v", page.Links, err)
	}
}

func TestHeldLinksAfterRemovals(t *testing.T) {
	s, admin, ali, sara := start(t)
	bita := addAdmin(t, s)
	link := create(t, s, ali, Input{Slug: "alis"})
	check(t, "hold", s.Disable(t.Context(), bita, link.ID, "Old offer"))

	// Removing Ali moves the link, hold included, to the admin who removes them.
	if _, err := s.pool.Exec(t.Context(), "UPDATE links SET user_id = $1 WHERE user_id = $2", admin.ID, ali.ID); err != nil {
		t.Fatal(err)
	}
	moved := get(t, s, admin, link.ID)
	if !moved.MayChange(admin) || !moved.Held() || moved.HeldBy != "Bita" {
		t.Fatalf("moved link: %+v", moved)
	}
	check(t, "edit", s.Edit(t.Context(), admin, link.ID, Input{Destination: "https://example.com/new"}))
	check(t, "enable", s.Enable(t.Context(), admin, link.ID))
	check(t, "delete", s.Delete(t.Context(), admin, link.ID))

	// Removing the admin who held a link keeps the hold, without a name.
	other := create(t, s, sara, Input{Slug: "saras"})
	check(t, "hold", s.Disable(t.Context(), bita, other.ID, "Old offer"))
	if _, err := s.pool.Exec(t.Context(), "DELETE FROM users WHERE id = $1", bita.ID); err != nil {
		t.Fatal(err)
	}
	got := get(t, s, sara, other.ID)
	if !got.Held() || got.HeldBy != "" || got.HeldReason != "Old offer" {
		t.Errorf("after removing the holder: %+v", got)
	}
	if err := s.Enable(t.Context(), sara, other.ID); !errors.Is(err, ErrHeld) {
		t.Errorf("the owner got around a hold whose admin was removed: %v", err)
	}
}
