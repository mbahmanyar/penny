package users

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"penny/internal/db/dbtest"
	"penny/internal/password"
)

func TestSignIn(t *testing.T) {
	s := NewService(dbtest.Pool(t), time.UTC)
	u := addUser(t, s, "a@example.com", RoleUser)
	session, err := s.SignIn(t.Context(), "  A@Example.com ", goodPassword, here)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := s.UserBySession(t.Context(), session); err != nil || got.ID != u.ID {
		t.Errorf("signed in as %+v, %v", got, err)
	}
	if n := count(t, s, "SELECT count(*) FROM audit_log WHERE event = 'login' AND user_id = $1", u.ID); n != 1 {
		t.Errorf("%d audit entries", n)
	}
}

func TestFailedSignInsLookTheSame(t *testing.T) {
	s := NewService(dbtest.Pool(t), time.UTC)
	addUser(t, s, "a@example.com", RoleUser)
	addUser(t, s, "gone@example.com", RoleUser)
	addUser(t, s, "new@example.com", RoleUser)
	if _, err := s.pool.Exec(t.Context(), `UPDATE users SET
		deactivated_at = CASE WHEN email = 'gone@example.com' THEN now() END,
		password_hash = CASE WHEN email <> 'new@example.com' THEN password_hash END`); err != nil {
		t.Fatal(err)
	}
	var hashes atomic.Int32
	derive := s.hasher.Derive
	s.hasher.Derive = func(p, salt []byte, passes, memory uint32, threads uint8, size uint32) []byte {
		if passes != password.Passes || memory != password.Memory {
			t.Errorf("a cheaper hash was used: %d passes, %d KiB", passes, memory)
		}
		hashes.Add(1)
		return derive(p, salt, passes, memory, threads, size)
	}
	for name, in := range map[string][2]string{
		"wrong password": {"a@example.com", "wrong password"},
		"unknown email":  {"nobody@example.com", goodPassword},
		"deactivated":    {"gone@example.com", goodPassword},
		"not set up":     {"new@example.com", goodPassword},
		"not an email":   {"a\x00b", goodPassword},
	} {
		hashes.Store(0)
		if _, err := s.SignIn(t.Context(), in[0], in[1], here); !errors.Is(err, ErrWrongCredentials) {
			t.Errorf("%s: %v", name, err)
		}
		if n := hashes.Load(); n != 1 {
			t.Errorf("%s: %d hashes, want 1", name, n)
		}
	}
	if n := count(t, s, "SELECT count(*) FROM sessions") + count(t, s, "SELECT count(*) FROM audit_log"); n != 0 {
		t.Errorf("%d sessions and audit entries were written", n)
	}
}

func TestSignInLimitAndItsAuditEntry(t *testing.T) {
	s := NewService(dbtest.Pool(t), time.UTC)
	u := addUser(t, s, "a@example.com", RoleUser)
	for _, email := range []string{"a@example.com", "typed-secret@example.com"} {
		for range 8 {
			if _, err := s.SignIn(t.Context(), email, "wrong password", here); err == nil {
				t.Fatal("signed in")
			}
		}
	}
	if _, err := s.SignIn(t.Context(), "a@example.com", goodPassword, here); !errors.As(err, &TooManyAttempts{}) {
		t.Errorf("right password after the limit: %v", err)
	}
	if _, err := s.SignIn(t.Context(), "a@example.com", goodPassword, elsewhere); err != nil {
		t.Errorf("the owner, from another address: %v", err)
	}
	where := "SELECT count(*) FROM audit_log WHERE event = 'login_limit_reached' AND user_id IS NULL AND target "
	if n := count(t, s, where+"= $1", fmt.Sprintf("%d a@example.com", u.ID)); n != 1 {
		t.Errorf("%d entries name the account, want 1", n)
	}
	if n := count(t, s, where+"IS NULL"); n != 1 {
		t.Errorf("%d entries without an account, want 1", n)
	}
	if n := count(t, s, "SELECT count(*) FROM audit_log a WHERE a::text LIKE '%203.0.113%' OR a::text LIKE '%typed-secret%'"); n != 0 {
		t.Error("the audit log holds an address or the typed email")
	}
}

func TestWideLimitWritesOneAuditEntry(t *testing.T) {
	s := NewService(dbtest.Pool(t), time.UTC)
	s.hasher.Derive = func(_, _ []byte, _, _ uint32, _ uint8, size uint32) []byte { return make([]byte, size) }
	refused := 0
	for i := range wideLimit + 10 {
		_, err := s.SignIn(t.Context(), fmt.Sprintf("user%d@example.com", i), "wrong password", inBlock(i))
		if errors.As(err, &TooManyAttempts{}) {
			refused++
		} else if !errors.Is(err, ErrWrongCredentials) {
			t.Fatal(err)
		}
	}
	if refused != 10 {
		t.Errorf("%d sign-ins were refused, want 10", refused)
	}
	if n := count(t, s, "SELECT count(*) FROM audit_log WHERE event = 'login_limit_reached'"); n != 1 {
		t.Errorf("%d audit entries, want 1", n)
	}
}

func TestTextsThatAreNoEmailShareACount(t *testing.T) {
	s := NewService(dbtest.Pool(t), time.UTC)
	addUser(t, s, "a@example.com", RoleUser)
	for i, email := range []string{"", "nobody", "a b@example.com", "a\x00b", strings.Repeat("a", 255) + "@example.com"} {
		if _, err := s.SignIn(t.Context(), email, "wrong password", here); !errors.Is(err, ErrWrongCredentials) {
			t.Fatalf("text %d: %v", i+1, err)
		}
	}
	if _, err := s.SignIn(t.Context(), "another", "wrong password", here); !errors.As(err, &TooManyAttempts{}) {
		t.Errorf("a sixth text: %v", err)
	}
	if _, err := s.SignIn(t.Context(), "a@example.com", goodPassword, here); err != nil {
		t.Errorf("an account from the same address: %v", err)
	}
}

func TestSignInStopsWhenTheVisitorLeaves(t *testing.T) {
	s := NewService(dbtest.Pool(t), time.UTC)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	for range pairLimit + 1 {
		if _, err := s.SignIn(ctx, "a@example.com", goodPassword, here); !errors.Is(err, context.Canceled) {
			t.Fatalf("got %v", err)
		}
	}
}

func TestWaitingForASlotDoesNotCount(t *testing.T) {
	s := NewService(dbtest.Pool(t), time.UTC)
	u := addUser(t, s, "a@example.com", RoleUser)
	derive, started, release := s.hasher.Derive, make(chan bool), make(chan bool)
	s.hasher.Derive = func(p, salt []byte, passes, memory uint32, threads uint8, size uint32) []byte {
		started <- true
		<-release
		return derive(p, salt, passes, memory, threads, size)
	}
	var busy sync.WaitGroup
	for range s.hasher.Slots() {
		busy.Go(func() { _, _ = s.hasher.Hash(context.Background(), goodPassword) })
		<-started
	}
	for i := range 2 * (pairLimit + 1) {
		ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
		var err error
		if i%2 == 0 {
			_, err = s.SignIn(ctx, u.Email, "wrong password", here)
		} else {
			err = s.ChangePassword(ctx, u, "", "wrong password", newPassword, here)
		}
		cancel()
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("try %d: %v", i+1, err)
		}
	}
	close(release)
	busy.Wait()
	s.hasher.Derive = derive
	if n := count(t, s, "SELECT count(*) FROM audit_log"); n != 0 {
		t.Errorf("%d audit entries", n)
	}
	for range pairLimit { // all of them are still free
		if _, err := s.SignIn(t.Context(), u.Email, "wrong password", here); !errors.Is(err, ErrWrongCredentials) {
			t.Fatalf("afterwards: %v", err)
		}
	}
}

func TestAuditEntryDoesNotHoldUpTheAnswer(t *testing.T) {
	s := NewService(dbtest.Pool(t), time.UTC)
	tx, err := s.pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := tx.Exec(t.Context(), "LOCK TABLE audit_log"); err != nil {
		t.Fatal(err)
	}
	result := make(chan error, 1)
	go func() {
		for range pairLimit - 1 {
			_, _ = s.SignIn(t.Context(), "a@example.com", "wrong password", here)
		}
		_, err := s.SignIn(t.Context(), "a@example.com", "wrong password", here) // reaches the limit
		result <- err
	}()
	select {
	case err := <-result:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("got %v", err)
		}
	case <-time.After(auditWait + 10*time.Second):
		_ = tx.Rollback(context.Background())
		t.Errorf("the answer waited for the audit log, and then was %v", <-result)
	}
}

func TestSignInLimitEnds(t *testing.T) {
	s := NewService(dbtest.Pool(t), time.UTC)
	addUser(t, s, "a@example.com", RoleUser)
	start := time.Now()
	s.now = func() time.Time { return start }
	for range pairLimit {
		_, _ = s.SignIn(t.Context(), "a@example.com", "wrong password", here)
	}
	s.now = func() time.Time { return start.Add(limitWindow) }
	if _, err := s.SignIn(t.Context(), "a@example.com", goodPassword, here); err != nil {
		t.Error(err)
	}
}

func TestPasswordResetDuringSignIn(t *testing.T) {
	s := NewService(dbtest.Pool(t), time.UTC)
	u := addUser(t, s, "a@example.com", RoleUser)
	derive, reset := s.hasher.Derive, false
	s.hasher.Derive = func(p, salt []byte, passes, memory uint32, threads uint8, size uint32) []byte {
		key := derive(p, salt, passes, memory, threads, size)
		if !reset { // the old password is right, but it is replaced before the session starts
			reset = true
			if _, err := s.pool.Exec(context.Background(), "UPDATE users SET password_hash = 'new' WHERE id = $1", u.ID); err != nil {
				t.Error(err)
			}
		}
		return key
	}
	if _, err := s.SignIn(t.Context(), u.Email, goodPassword, here); !errors.Is(err, ErrWrongCredentials) {
		t.Errorf("got %v", err)
	}
	if n := count(t, s, "SELECT count(*) FROM sessions"); n != 0 {
		t.Error("the old password opened a session")
	}
}
