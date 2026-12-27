package links

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"penny/internal/attempts"
	"penny/internal/users"
)

var (
	visitorHere      = netip.MustParseAddr("203.0.113.1")
	visitorElsewhere = netip.MustParseAddr("203.0.113.2")
)

func TestProofs(t *testing.T) {
	now := time.Date(2027, 1, 3, 18, 0, 0, 0, time.UTC)
	hash := "$argon2id$v=19$m=19456,t=2,p=1$c2FsdHNhbHRzYWx0c2FsdA$a2V5a2V5a2V5a2V5a2V5a2V5a2V5a2V5a2V5a2V5a2U"
	p := newProof(hash, "sale", now)
	if !p.Expires.Equal(now.Add(UnlockLength)) || UnlockLength != 24*time.Hour {
		t.Errorf("valid until %v", p.Expires)
	}
	if !validProof(hash, "sale", p.Value, now) || !validProof(hash, "sale", p.Value, now.Add(UnlockLength-time.Second)) {
		t.Error("a fresh proof was refused")
	}
	if strings.Contains(p.Value, hash) || strings.Contains(p.Value, "sale") {
		t.Errorf("the proof shows what it is made of: %s", p.Value)
	}
	stamp, mac, _ := strings.Cut(p.Value, ".")
	for what, value := range map[string]string{
		"after 24 hours":       "",
		"for another link":     newProof(hash, "other", now).Value,
		"with another hash":    newProof(strings.Replace(hash, "c2Fsd", "c2Fse", 1), "sale", now).Value,
		"with a later expiry":  "9999999999." + mac,
		"with an altered mark": stamp + "." + strings.ToUpper(mac),
		"empty":                ".",
		"malformed":            "nonsense",
	} {
		at := now
		if what == "after 24 hours" {
			value, at = p.Value, now.Add(UnlockLength)
		}
		if validProof(hash, "sale", value, at) {
			t.Errorf("a proof %s was accepted", what)
		}
	}
}

func TestUnlock(t *testing.T) {
	s, _, ali, _ := start(t)
	atFixedTime(s)
	sale := create(t, s, ali, Input{Slug: "sale", Password: "open sesame", UTM: utm("news")})
	create(t, s, ali, Input{Slug: "other", Password: "open sesame"})
	open := create(t, s, ali, Input{Slug: "open"})

	if _, err := s.Visit(t.Context(), "sale", ""); !errors.Is(err, ErrLocked) {
		t.Errorf("without a proof: %v", err)
	}
	to, proof, err := s.Unlock(t.Context(), "SALE", "open sesame", visitorHere)
	if err != nil || to != (Arrival{Address: page + "?utm_source=news", LinkID: sale.ID}) || proof.Value == "" {
		t.Fatalf("right password: %+v, %+v, %v", to, proof, err)
	}
	if to, err := s.Visit(t.Context(), "Sale", proof.Value); err != nil || to != (Arrival{Address: page + "?utm_source=news", LinkID: sale.ID}) {
		t.Errorf("with the proof: %+v, %v", to, err)
	}
	if _, err := s.Visit(t.Context(), "other", proof.Value); !errors.Is(err, ErrLocked) {
		t.Errorf("the proof opened another link: %v", err)
	}
	s.now = func() time.Time { return fixedNow.Add(UnlockLength) }
	if _, err := s.Visit(t.Context(), "sale", proof.Value); !errors.Is(err, ErrLocked) {
		t.Errorf("after 24 hours: %v", err)
	}
	atFixedTime(s)

	for what, password := range map[string]string{"wrong": "open sesame!", "other case": "Open Sesame", "trimmed": "open sesame "} {
		if _, _, err := s.Unlock(t.Context(), "sale", password, visitorHere); !errors.Is(err, ErrWrongPassword) {
			t.Errorf("%s: %v", what, err)
		}
	}
	if _, _, err := s.Unlock(t.Context(), "sale", "", visitorHere); !errors.Is(err, ErrEmptyPassword) {
		t.Errorf("empty: %v", err)
	}
	if to, proof, err := s.Unlock(t.Context(), "open", "anything", visitorHere); err != nil || to != (Arrival{Address: page, LinkID: open.ID}) || proof.Value != "" {
		t.Errorf("a link without a password: %+v, %+v, %v", to, proof, err)
	}
	if _, _, err := s.Unlock(t.Context(), "unknown", "open sesame", visitorHere); !errors.Is(err, users.ErrNotFound) {
		t.Errorf("unknown: %v", err)
	}
}

func TestChangedPasswordEndsUnlocks(t *testing.T) {
	s, _, ali, _ := start(t)
	link := create(t, s, ali, Input{Slug: "sale", Password: "open sesame"})
	_, proof, err := s.Unlock(t.Context(), "sale", "open sesame", visitorHere)
	check(t, "unlock", err)
	check(t, "same password again", s.Edit(t.Context(), ali, link.ID, Input{Destination: page, Password: "open sesame"}))
	if _, err := s.Visit(t.Context(), "sale", proof.Value); !errors.Is(err, ErrLocked) {
		t.Errorf("after setting the password again: %v", err)
	}
	_, proof, err = s.Unlock(t.Context(), "sale", "open sesame", visitorHere)
	check(t, "unlock again", err)
	check(t, "remove", s.Edit(t.Context(), ali, link.ID, Input{Destination: page, RemovePassword: true}))
	if to, err := s.Visit(t.Context(), "sale", ""); err != nil || to.Address != page {
		t.Errorf("after removing it: %+v, %v", to, err)
	}
	check(t, "set again", s.Edit(t.Context(), ali, link.ID, Input{Destination: page, Password: "open sesame"}))
	if _, err := s.Visit(t.Context(), "sale", proof.Value); !errors.Is(err, ErrLocked) {
		t.Errorf("an old proof works after removing and setting the password: %v", err)
	}
}

func TestWrongPasswordLimit(t *testing.T) {
	s, _, ali, _ := start(t)
	clock := fixedNow
	s.now = func() time.Time { return clock }
	create(t, s, ali, Input{Slug: "sale", Password: "open sesame"})
	create(t, s, ali, Input{Slug: "other", Password: "open sesame"})
	for range 5 {
		if _, _, err := s.Unlock(t.Context(), "sale", "wrong", visitorHere); !errors.Is(err, ErrWrongPassword) {
			t.Fatal(err)
		}
	}
	var limit attempts.TooManyAttempts
	if _, _, err := s.Unlock(t.Context(), "sale", "open sesame", visitorHere); !errors.As(err, &limit) || limit.RetryAfter != 10*time.Minute {
		t.Errorf("sixth try: %v", err)
	}
	if _, _, err := s.Unlock(t.Context(), "sale", "open sesame", visitorElsewhere); err != nil {
		t.Errorf("another address: %v", err)
	}
	if _, _, err := s.Unlock(t.Context(), "other", "open sesame", visitorHere); err != nil {
		t.Errorf("another link: %v", err)
	}
	if _, _, err := s.Unlock(t.Context(), "sale", "open sesame", netip.MustParseAddr("2001:db8:1:2::1")); err != nil {
		t.Fatal(err)
	}
	clock = clock.Add(10 * time.Minute)
	if _, _, err := s.Unlock(t.Context(), "sale", "open sesame", visitorHere); err != nil {
		t.Errorf("after 10 minutes: %v", err)
	}
}

func TestWrongPasswordLimitPerWideIPv6Block(t *testing.T) {
	s, _, ali, _ := start(t)
	atFixedTime(s)
	create(t, s, ali, Input{Slug: "sale", Password: "open sesame"})
	create(t, s, ali, Input{Slug: "other", Password: "open sesame"})
	inBlock := func(n int) netip.Addr { return netip.MustParseAddr(fmt.Sprintf("2001:db8:1:%x::1", n)) }
	// 4 tries from each of 5 blocks, so that none reaches its own limit. A right
	// password in between clears nothing.
	for i := range unlockWideLimit {
		if i == unlockWideLimit-1 {
			if _, _, err := s.Unlock(t.Context(), "sale", "open sesame", inBlock(0)); err != nil {
				t.Fatalf("right password: %v", err)
			}
		}
		if _, _, err := s.Unlock(t.Context(), "sale", "wrong", inBlock(i/4)); !errors.Is(err, ErrWrongPassword) {
			t.Fatalf("try %d: %v", i+1, err)
		}
	}
	var limit attempts.TooManyAttempts
	if _, _, err := s.Unlock(t.Context(), "sale", "open sesame", inBlock(99)); !errors.As(err, &limit) || limit.RetryAfter != 10*time.Minute {
		t.Errorf("try 21 from the same /48: %v", err)
	}
	if _, _, err := s.Unlock(t.Context(), "sale", "open sesame", netip.MustParseAddr("2001:db8:2::1")); err != nil {
		t.Errorf("another /48: %v", err)
	}
	if _, _, err := s.Unlock(t.Context(), "sale", "open sesame", visitorHere); err != nil {
		t.Errorf("an IPv4 address: %v", err)
	}
	if _, _, err := s.Unlock(t.Context(), "other", "open sesame", inBlock(99)); err != nil {
		t.Errorf("another link: %v", err)
	}
}

func TestEmptyPasswordsAndFailuresDoNotCount(t *testing.T) {
	s, _, ali, _ := start(t)
	create(t, s, ali, Input{Slug: "sale", Password: "open sesame"})
	for range 10 {
		if _, _, err := s.Unlock(t.Context(), "sale", "", visitorHere); !errors.Is(err, ErrEmptyPassword) {
			t.Fatalf("empty: %v", err)
		}
	}
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	for range 10 {
		if _, _, err := s.Unlock(cancelled, "sale", "wrong", visitorHere); err == nil || errors.Is(err, ErrWrongPassword) {
			t.Fatalf("with a failing database: %v", err)
		}
	}
	if _, _, err := s.Unlock(t.Context(), "sale", "open sesame", visitorHere); err != nil {
		t.Errorf("tries were counted: %v", err)
	}
}

func TestParallelGuessesAreLimited(t *testing.T) {
	s, _, ali, _ := start(t)
	create(t, s, ali, Input{Slug: "sale", Password: "open sesame"})
	var checks atomic.Int32
	derive := s.hasher.Derive
	s.hasher.Derive = func(p, salt []byte, passes, memory uint32, threads uint8, size uint32) []byte {
		checks.Add(1)
		return derive(p, salt, passes, memory, threads, size)
	}
	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() { _, _, _ = s.Unlock(context.Background(), "sale", "wrong", visitorHere) })
	}
	wg.Wait()
	if n := checks.Load(); n > 5 {
		t.Errorf("%d passwords were checked", n)
	}
	if s.hasher.Slots() != 2 {
		t.Errorf("link passwords have %d slots, want 2", s.hasher.Slots())
	}
}
