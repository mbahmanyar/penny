package users

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

func asUser(u User) UserInput { return UserInput{Name: u.Name, Email: u.Email, Role: RoleUser} }

func TestLastActiveAdminIsProtected(t *testing.T) {
	s, admin := withAdmin(t)
	// Neither of these can manage users, so they do not count.
	if _, _, err := s.AddUser(t.Context(), admin, UserInput{Name: "Invited", Email: "invited@example.com", Role: RoleAdmin}); err != nil {
		t.Fatal(err)
	}
	gone := addUser(t, s, "gone@example.com", RoleAdmin)
	if err := s.Deactivate(t.Context(), admin, gone.ID); err != nil {
		t.Fatal(err)
	}

	change := UserInput{Name: "Changed", Email: "changed@example.com", Role: RoleUser}
	for action, err := range map[string]error{
		"demote":     s.EditUser(t.Context(), admin, admin.ID, change),
		"deactivate": s.Deactivate(t.Context(), admin, admin.ID),
		"remove":     s.RemoveUser(t.Context(), admin, admin.ID),
	} {
		if !errors.Is(err, ErrLastAdmin) {
			t.Errorf("%s: %v", action, err)
		}
	}
	if got, err := s.GetUser(t.Context(), admin, admin.ID); err != nil || got.Email != admin.Email || got.Name != admin.Name {
		t.Errorf("the refused change was partly saved: %+v, %v", got, err)
	}
}

func TestAdminsCannotRemoveThemselves(t *testing.T) {
	s, admin := withAdmin(t)
	addUser(t, s, "other@example.com", RoleAdmin)
	if err := s.RemoveUser(t.Context(), admin, admin.ID); !errors.Is(err, ErrOwnAccount) {
		t.Errorf("got %v", err)
	}
	if err := s.EditUser(t.Context(), admin, admin.ID, asUser(admin)); err != nil {
		t.Errorf("stepping down while another admin exists: %v", err)
	}
	if n := count(t, s, "SELECT count(*) FROM audit_log WHERE event = 'role_changed_to_user'"); n != 1 {
		t.Errorf("%d audit entries", n)
	}
}

func TestSimultaneousChangesLeaveAnAdmin(t *testing.T) {
	for name, change := range map[string]func(s *Service, actor, other User) error{
		"demote":     func(s *Service, a, b User) error { return s.EditUser(t.Context(), a, b.ID, asUser(b)) },
		"step down":  func(s *Service, a, _ User) error { return s.EditUser(t.Context(), a, a.ID, asUser(a)) },
		"deactivate": func(s *Service, a, b User) error { return s.Deactivate(t.Context(), a, b.ID) },
		"remove":     func(s *Service, a, b User) error { return s.RemoveUser(t.Context(), a, b.ID) },
	} {
		for range 5 {
			s, first := withAdmin(t)
			second := addUser(t, s, "second@example.com", RoleAdmin)
			var wg sync.WaitGroup
			wg.Go(func() { _ = change(s, first, second) })
			wg.Go(func() { _ = change(s, second, first) })
			wg.Wait()
			if n := count(t, s, `SELECT count(*) FROM users
				WHERE role = 'admin' AND deactivated_at IS NULL AND password_hash IS NOT NULL`); n != 1 {
				t.Errorf("%s: %d active admins, want 1", name, n)
			}
		}
	}
}

func TestDeactivateAndReactivate(t *testing.T) {
	s, admin := withAdmin(t)
	u := addUser(t, s, "a@example.com", RoleUser)
	session, err := s.SignIn(t.Context(), u.Email, goodPassword, here)
	if err != nil {
		t.Fatal(err)
	}
	token := link(t, s, admin, u.ID)
	for range 2 { // the second time changes nothing
		if err := s.Deactivate(t.Context(), admin, u.ID); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.UserBySession(t.Context(), session); !errors.Is(err, ErrNotFound) {
		t.Errorf("session: %v", err)
	}
	for range 2 {
		if err := s.Reactivate(t.Context(), admin, u.ID); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.UserBySession(t.Context(), session); !errors.Is(err, ErrNotFound) {
		t.Errorf("the old session came back: %v", err)
	}
	if _, err := s.LinkUser(t.Context(), token); !errors.Is(err, ErrNotFound) {
		t.Errorf("the old link came back: %v", err)
	}
	if _, err := s.SignIn(t.Context(), u.Email, goodPassword, here); err != nil {
		t.Errorf("the old password should work again: %v", err)
	}
	if n := count(t, s, "SELECT count(*) FROM audit_log WHERE event IN ('user_deactivated', 'user_reactivated')"); n != 2 {
		t.Errorf("%d audit entries, want 2", n)
	}
}

func TestRemoveUser(t *testing.T) {
	s, admin := withAdmin(t)
	u := addUser(t, s, "a@example.com", RoleUser)
	session, err := s.SignIn(t.Context(), u.Email, goodPassword, here)
	if err != nil {
		t.Fatal(err)
	}
	token := link(t, s, admin, u.ID)
	if err := s.RemoveUser(t.Context(), admin, u.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UserBySession(t.Context(), session); !errors.Is(err, ErrNotFound) {
		t.Errorf("session: %v", err)
	}
	if _, err := s.LinkUser(t.Context(), token); !errors.Is(err, ErrNotFound) {
		t.Errorf("link: %v", err)
	}
	if err := s.RemoveUser(t.Context(), admin, u.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("second removal: %v", err)
	}
	if n := count(t, s, "SELECT count(*) FROM audit_log WHERE event = 'login' AND user_id = $1", u.ID); n != 1 {
		t.Error("the removed user's audit entries are gone")
	}
	if n := count(t, s, "SELECT count(*) FROM audit_log WHERE event = 'user_removed' AND target LIKE '%a@example.com'"); n != 1 {
		t.Error("the removal is not in the audit log")
	}
	if _, _, err := s.AddUser(t.Context(), admin, UserInput{Name: "Again", Email: u.Email, Role: RoleUser}); err != nil {
		t.Errorf("the email cannot be used again: %v", err)
	}
}

// addLink adds a short link straight to the database.
func addLink(t *testing.T, s *Service, owner User, slug string) {
	t.Helper()
	if _, err := s.pool.Exec(t.Context(), `INSERT INTO links (user_id, slug, destination, title, tags, utm)
		VALUES ($1, $2, 'https://example.com', 'Title', '{a,b}', '{"source": "x"}')`, owner.ID, slug); err != nil {
		t.Fatal(err)
	}
}

func TestLinksOutliveTheirOwner(t *testing.T) {
	s, admin := withAdmin(t)
	u := addUser(t, s, "a@example.com", RoleUser)
	for _, slug := range []string{"active", "disabled", "deleted"} {
		addLink(t, s, u, slug)
	}
	if _, err := s.pool.Exec(t.Context(), `UPDATE links SET disabled_at = CASE slug WHEN 'disabled' THEN now() END,
		deleted_at = CASE slug WHEN 'deleted' THEN now() END,
		expires_at = '2099-01-01 12:00:00+00', fallback_url = 'https://example.com/fallback',
		password_hash = '$argon2id$v=19$m=19456,t=2,p=1$c2FsdA$a2V5'`); err != nil {
		t.Fatal(err)
	}
	// The disabled link is held by the admin who removes the owner.
	if _, err := s.pool.Exec(t.Context(), `UPDATE links SET held_at = disabled_at, held_by = $1, held_reason = 'Old offer'
		WHERE slug = 'disabled'`, admin.ID); err != nil {
		t.Fatal(err)
	}
	const everything = `SELECT string_agg(concat_ws('|', id, slug, destination, title, tags, utm, disabled_at, created_at, deleted_at,
		expires_at, fallback_url, password_hash, held_at, held_by, held_reason), ' ' ORDER BY id) FROM links`
	read := func() (all string) {
		t.Helper()
		if err := s.pool.QueryRow(t.Context(), everything).Scan(&all); err != nil {
			t.Fatal(err)
		}
		return all
	}
	before := read()

	if err := s.Deactivate(t.Context(), admin, u.ID); err != nil {
		t.Fatal(err)
	}
	if n := count(t, s, "SELECT count(*) FROM links WHERE user_id = $1", u.ID); n != 3 || read() != before {
		t.Error("deactivating changed the links")
	}
	if err := s.RemoveUser(t.Context(), u, u.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("refused removal: %v", err)
	}
	if n := count(t, s, "SELECT count(*) FROM links WHERE user_id = $1", u.ID); n != 3 {
		t.Error("a refused removal moved links")
	}
	if err := s.RemoveUser(t.Context(), admin, u.ID); err != nil {
		t.Fatal(err)
	}
	if n := count(t, s, "SELECT count(*) FROM links WHERE user_id = $1", admin.ID); n != 3 || read() != before {
		t.Errorf("%d links moved; before and after:\n%s\n%s", n, before, read())
	}
}

func TestLinkCreatedDuringRemoval(t *testing.T) {
	for i := range 10 {
		s, admin := withAdmin(t)
		u := addUser(t, s, "a@example.com", RoleUser)
		var wg sync.WaitGroup
		var createErr, removeErr error
		wg.Go(func() {
			_, createErr = s.pool.Exec(t.Context(), "INSERT INTO links (user_id, slug, destination) VALUES ($1, 'race', 'https://example.com')", u.ID)
		})
		wg.Go(func() { removeErr = s.RemoveUser(t.Context(), admin, u.ID) })
		wg.Wait()
		if removeErr != nil {
			t.Fatalf("run %d: %v", i, removeErr)
		}
		want := 1
		if createErr != nil {
			want = 0
		}
		if n := count(t, s, "SELECT count(*) FROM links WHERE user_id = $1", admin.ID); n != want {
			t.Errorf("run %d: the admin has %d links, want %d", i, n, want)
		}
	}
}

// Batches of clicks lock links in the order of their IDs. Removal must do the
// same with every link it changes, or the two could block each other for good.
func TestRemovalLocksLinksInOrder(t *testing.T) {
	s, admin := withAdmin(t)
	u := addUser(t, s, "a@example.com", RoleAdmin)
	addLink(t, s, admin, "held")   // link 1
	addLink(t, s, u, "owned")      // link 2
	addLink(t, s, admin, "others") // link 3
	// The update also puts link 1 behind link 2 in the table.
	if _, err := s.pool.Exec(t.Context(), `UPDATE links SET disabled_at = now(), held_at = now(), held_by = $1
		WHERE id = 1`, u.ID); err != nil {
		t.Fatal(err)
	}
	locked := func(id int) bool {
		return count(t, s, `SELECT count(*) FROM (SELECT 1 FROM links WHERE id = $1 FOR NO KEY UPDATE SKIP LOCKED) free`, id) == 0
	}

	tx, err := s.pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := tx.Exec(t.Context(), "SELECT id FROM links WHERE id = 2 FOR NO KEY UPDATE"); err != nil {
		t.Fatal(err)
	}
	removed := make(chan error, 1)
	go func() { removed <- s.RemoveUser(t.Context(), admin, u.ID) }()

	// While it waits for link 2, it must already have link 1.
	const waiting = `SELECT count(*) FROM pg_stat_activity
		WHERE datname = current_database() AND wait_event_type = 'Lock'`
	for deadline := time.Now().Add(10 * time.Second); count(t, s, waiting) == 0; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the removal does not wait for link 2")
		}
	}
	if !locked(1) {
		t.Error("the removal waits for link 2 without having locked link 1, which the user held")
	}
	if locked(3) {
		t.Error("the removal locked a link that it does not change")
	}
	if err := tx.Rollback(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := <-removed; err != nil {
		t.Fatal(err)
	}
	if n := count(t, s, "SELECT count(*) FROM links WHERE user_id = $1 AND held_by IS NULL", admin.ID); n != 3 {
		t.Errorf("%d links belong to the admin without a holder, want 3", n)
	}
}
