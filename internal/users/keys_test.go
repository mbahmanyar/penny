package users

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"

	"penny/internal/db/dbtest"
)

// These zones are as far ahead of and behind UTC as instance time zones get.
var (
	farAhead  = time.FixedZone("ahead", 14*60*60)
	farBehind = time.FixedZone("behind", -10*60*60)
)

func at(s *Service, moment string) {
	now, err := time.Parse(time.RFC3339, moment)
	if err != nil {
		panic(err)
	}
	s.now = func() time.Time { return now }
}

func createKey(t *testing.T, s *Service, u User, in KeyInput) (APIKey, string) {
	t.Helper()
	key, whole, err := s.CreateKey(t.Context(), u, in)
	if err != nil {
		t.Fatal(err)
	}
	return key, whole
}

func works(t *testing.T, s *Service, whole string) bool {
	t.Helper()
	_, _, err := s.UserByKey(t.Context(), whole)
	if err != nil && !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	return err == nil
}

func TestCreateKey(t *testing.T) {
	s := NewService(dbtest.Pool(t), time.UTC)
	at(s, "2026-03-10T12:00:00Z")
	u := addUser(t, s, "a@example.com", RoleUser)
	key, whole := createKey(t, s, u, KeyInput{Name: "  Shop script ", Scope: ScopeReadWrite, ExpiresOn: "2026-03-10"})
	if !regexp.MustCompile(`^penny_[A-Z2-7]{32}$`).MatchString(whole) {
		t.Error("the key does not have the form of FR-003")
	}
	last4 := whole[len(whole)-4:]
	if key.ID == 0 || key.Name != "Shop script" || key.Last4 != last4 || key.Scope != ScopeReadWrite || !key.CanWrite() ||
		key.ExpiresOn == nil || key.ExpiresOn.Format(time.DateOnly) != "2026-03-10" || key.Expired ||
		key.LastUsedAt != nil || key.CreatedAt.IsZero() {
		t.Errorf("key = %+v", key)
	}

	var hash []byte
	var name, scope, day, storedLast4 string
	if err := s.pool.QueryRow(t.Context(), "SELECT key_hash, name, scope, expires_on::text, last4 FROM api_keys WHERE id = $1 AND user_id = $2",
		key.ID, u.ID).Scan(&hash, &name, &scope, &day, &storedLast4); err != nil {
		t.Fatal(err)
	}
	if want := sha256.Sum256([]byte(whole)); !bytes.Equal(hash, want[:]) {
		t.Error("the stored hash is not the SHA-256 of the whole key")
	}
	if name != "Shop script" || scope != "read-write" || day != "2026-03-10" || storedLast4 != last4 {
		t.Errorf("stored %q, %q, %q, %q", name, scope, day, storedLast4)
	}
	secret := whole[len("penny_") : len(whole)-4]
	if n := count(t, s, `SELECT (SELECT count(*) FROM api_keys k WHERE strpos(k::text, $1) > 0)
		+ (SELECT count(*) FROM audit_log a WHERE strpos(a::text, $1) > 0)`, secret); n != 0 {
		t.Error("the key itself was stored")
	}
	if n := count(t, s, `SELECT count(*) FROM audit_log
		WHERE event = 'api_key_created' AND source = 'web' AND user_id = $1 AND target = $2`, u.ID, "Shop script "+last4); n != 1 {
		t.Errorf("%d audit entries", n)
	}

	other, second := createKey(t, s, u, KeyInput{Name: strings.Repeat("گ", 100), Scope: ScopeRead})
	if second == whole {
		t.Error("two keys are the same")
	}
	if other.CanWrite() || other.ExpiresOn != nil || other.Expired {
		t.Errorf("read-only key without a last day = %+v", other)
	}
}

func TestKeyRules(t *testing.T) {
	s := NewService(dbtest.Pool(t), farAhead)
	at(s, "2026-03-10T12:00:00Z") // already 11 March in the instance time zone
	u := addUser(t, s, "a@example.com", RoleUser)
	good := KeyInput{Name: "Script", Scope: ScopeRead, ExpiresOn: "2026-03-11"}
	with := func(change func(*KeyInput)) KeyInput {
		in := good
		change(&in)
		return in
	}
	for what, tc := range map[string]struct {
		in     KeyInput
		fields []string
	}{
		"no name":            {with(func(in *KeyInput) { in.Name = " " }), []string{"name"}},
		"101 characters":     {with(func(in *KeyInput) { in.Name = strings.Repeat("a", 101) }), []string{"name"}},
		"new line":           {with(func(in *KeyInput) { in.Name = "a\nb" }), []string{"name"}},
		"null character":     {with(func(in *KeyInput) { in.Name = "a\x00b" }), []string{"name"}},
		"invalid text":       {with(func(in *KeyInput) { in.Name = "a\xffb" }), []string{"name"}},
		"no scope":           {with(func(in *KeyInput) { in.Scope = "" }), []string{"scope"}},
		"unknown scope":      {with(func(in *KeyInput) { in.Scope = "write" }), []string{"scope"}},
		"no such day":        {with(func(in *KeyInput) { in.ExpiresOn = "2027-02-29" }), []string{"expires_on"}},
		"not a day":          {with(func(in *KeyInput) { in.ExpiresOn = "tomorrow" }), []string{"expires_on"}},
		"yesterday":          {with(func(in *KeyInput) { in.ExpiresOn = "2026-03-10" }), []string{"expires_on"}},
		"everything at once": {KeyInput{ExpiresOn: "2020-01-01"}, []string{"name", "scope", "expires_on"}},
	} {
		_, whole, err := s.CreateKey(t.Context(), u, tc.in)
		var problems FieldErrors
		if !errors.As(err, &problems) || len(problems) != len(tc.fields) || whole != "" {
			t.Errorf("%s: %v", what, err)
			continue
		}
		for _, field := range tc.fields {
			if problems[field] == "" {
				t.Errorf("%s: nothing about %s", what, field)
			}
		}
	}
	if n := count(t, s, "SELECT (SELECT count(*) FROM api_keys) + (SELECT count(*) FROM audit_log)"); n != 0 {
		t.Error("a refused input was stored")
	}

	createKey(t, s, u, good) // today is accepted

	s.zone = farBehind // still 10 March
	createKey(t, s, u, with(func(in *KeyInput) { in.ExpiresOn = "2026-03-10" }))
	at(s, "2026-03-10T09:00:00Z") // still 9 March
	createKey(t, s, u, with(func(in *KeyInput) { in.ExpiresOn = "2026-03-09" }))
}

func TestCreateKeyForARemovedPerson(t *testing.T) {
	s, admin := withAdmin(t)
	u := addUser(t, s, "a@example.com", RoleUser)
	if err := s.RemoveUser(t.Context(), admin, u.ID); err != nil {
		t.Fatal(err)
	}
	if _, whole, err := s.CreateKey(t.Context(), u, KeyInput{Name: "Script", Scope: ScopeRead}); !errors.Is(err, ErrNotFound) || whole != "" {
		t.Errorf("got %v", err)
	}
	if n := count(t, s, "SELECT count(*) FROM audit_log WHERE event = 'api_key_created'"); n != 0 {
		t.Error("written to the audit log")
	}
}

func TestUserByKey(t *testing.T) {
	s, admin := withAdmin(t)
	ali := addUser(t, s, "ali@example.com", RoleUser)
	adminKey, adminWhole := createKey(t, s, admin, KeyInput{Name: "Admin's", Scope: ScopeReadWrite})
	aliKey, aliWhole := createKey(t, s, ali, KeyInput{Name: "Ali's", Scope: ScopeRead})
	for whole, want := range map[string]struct {
		owner User
		key   APIKey
	}{adminWhole: {admin, adminKey}, aliWhole: {ali, aliKey}} {
		u, key, err := s.UserByKey(t.Context(), whole)
		if err != nil {
			t.Fatal(err)
		}
		if u.ID != want.owner.ID || u.Email != want.owner.Email || u.Role != want.owner.Role || !u.OwnLinksOnly || u.SeesAllLinks() {
			t.Errorf("%s: owner = %d %s %s, own links only: %t", key.Name, u.ID, u.Email, u.Role, u.OwnLinksOnly)
		}
		if key.ID != want.key.ID || key.Scope != want.key.Scope || key.CanWrite() != want.key.CanWrite() {
			t.Errorf("key = %+v, want %+v", key, want.key)
		}
	}

	if works(t, s, "penny_"+strings.Repeat("A", 32)) {
		t.Error("an unknown key works")
	}
	if _, err := s.pool.Exec(t.Context(), "UPDATE api_keys SET revoked_at = now() WHERE id = $1", adminKey.ID); err != nil {
		t.Fatal(err)
	}
	if works(t, s, adminWhole) || !works(t, s, aliWhole) {
		t.Error("revoking must stop the revoked key and no other")
	}

	if err := s.Deactivate(t.Context(), admin, ali.ID); err != nil {
		t.Fatal(err)
	}
	if works(t, s, aliWhole) {
		t.Error("the key of a deactivated person works")
	}
	if err := s.Reactivate(t.Context(), admin, ali.ID); err != nil {
		t.Fatal(err)
	}
	if !works(t, s, aliWhole) {
		t.Error("the key does not work again after reactivation")
	}
	if err := s.RemoveUser(t.Context(), admin, ali.ID); err != nil {
		t.Fatal(err)
	}
	if works(t, s, aliWhole) {
		t.Error("the key of a removed person works")
	}
}

func TestMalformedKeysNeedNoQuery(t *testing.T) {
	s := NewService(dbtest.Pool(t), time.UTC)
	ended, cancel := context.WithCancel(t.Context())
	cancel() // makes every query fail
	form := strings.Repeat("A", 32)
	if _, _, err := s.UserByKey(ended, "penny_"+form); err == nil || errors.Is(err, ErrNotFound) {
		t.Fatalf("a well-formed key was not looked up: %v", err)
	}
	for _, text := range []string{
		"", "penny_", form, "penny_" + form[1:], "penny_" + form + "A", "Penny_" + form, "penny_" + strings.ToLower(form),
		"penny_" + form[1:] + "1", "penny_" + form + "\n", " penny_" + form, "penny_" + form[1:] + "\x00",
	} {
		if _, _, err := s.UserByKey(ended, text); !errors.Is(err, ErrNotFound) {
			t.Errorf("%q: %v", text, err)
		}
	}
}

func TestLastDayOfAKey(t *testing.T) {
	pool := dbtest.Pool(t)
	s := NewService(pool, time.UTC)
	at(s, "2026-03-01T12:00:00Z")
	u := addUser(t, s, "a@example.com", RoleUser)
	_, whole := createKey(t, s, u, KeyInput{Name: "Script", Scope: ScopeRead, ExpiresOn: "2026-03-10"})
	_, forever := createKey(t, s, u, KeyInput{Name: "Script", Scope: ScopeRead})
	for _, tc := range []struct {
		zone       *time.Location
		last, over string
	}{
		{time.UTC, "2026-03-10T23:59:59Z", "2026-03-11T00:00:00Z"},
		{farAhead, "2026-03-10T09:59:59Z", "2026-03-10T10:00:00Z"},
		{farBehind, "2026-03-11T09:59:59Z", "2026-03-11T10:00:00Z"},
	} {
		s := NewService(pool, tc.zone) // as after a restart with a new TIMEZONE
		if at(s, tc.last); !works(t, s, whole) {
			t.Errorf("%s: stopped before its last day was over", tc.zone)
		}
		if at(s, tc.over); works(t, s, whole) {
			t.Errorf("%s: works after its last day", tc.zone)
		}
		if !works(t, s, forever) {
			t.Errorf("%s: a key without a last day stopped", tc.zone)
		}
	}
}

func TestNoteKeyUse(t *testing.T) {
	s := NewService(dbtest.Pool(t), time.UTC)
	u := addUser(t, s, "a@example.com", RoleUser)
	key, whole := createKey(t, s, u, KeyInput{Name: "Used", Scope: ScopeRead})
	other, _ := createKey(t, s, u, KeyInput{Name: "Unused", Scope: ScopeRead})
	for _, tc := range []struct{ now, want string }{
		{"2026-03-10T12:00:00Z", "2026-03-10T12:00:00Z"}, // there is none yet
		{"2026-03-10T12:00:59Z", "2026-03-10T12:00:00Z"},
		{"2026-03-10T12:01:00Z", "2026-03-10T12:00:00Z"},
		{"2026-03-10T12:01:01Z", "2026-03-10T12:01:01Z"}, // more than a minute old
	} {
		at(s, tc.now)
		if err := s.NoteKeyUse(t.Context(), key.ID); err != nil {
			t.Fatal(err)
		}
		_, got, err := s.UserByKey(t.Context(), whole)
		if err != nil {
			t.Fatal(err)
		}
		if got.LastUsedAt == nil || got.LastUsedAt.UTC().Format(time.RFC3339) != tc.want {
			t.Errorf("at %s: last use %v, want %s", tc.now, got.LastUsedAt, tc.want)
		}
	}
	if n := count(t, s, "SELECT count(*) FROM api_keys WHERE id = $1 AND last_used_at IS NULL", other.ID); n != 1 {
		t.Error("another key counts as used")
	}
}
