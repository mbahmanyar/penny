package users

import (
	"errors"
	"fmt"
	"net/netip"
	"testing"
	"time"

	"penny/internal/attempts"
)

var (
	here      = netip.MustParseAddr("203.0.113.1")
	elsewhere = netip.MustParseAddr("203.0.113.2")
)

// The limiter itself is tested in internal/attempts. These tests check the
// numbers and keys that sign-in uses.

func newTestLimiter() *attempts.Limiter {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	return attempts.New(limitWindow, func() time.Time { return now })
}

func fail(t *testing.T, l *attempts.Limiter, email string, from netip.Addr) {
	t.Helper()
	a, err := l.Reserve(signInRules(email, from)...)
	if err != nil {
		t.Fatalf("%s from %s: %v", email, from, err)
	}
	a.Failed()
}

func refused(l *attempts.Limiter, email string, from netip.Addr) bool {
	a, err := l.Reserve(signInRules(email, from)...)
	if err == nil {
		a.Cancelled()
	}
	return errors.As(err, &TooManyAttempts{})
}

func TestLimitPerEmailAndAddress(t *testing.T) {
	l := newTestLimiter()
	for range pairLimit {
		fail(t, l, "a", here)
	}
	if !refused(l, "a", here) {
		t.Error("a sixth attempt was allowed")
	}
	if refused(l, "a", elsewhere) {
		t.Error("the owner is locked out from another address")
	}
	if refused(l, "b", here) {
		t.Error("another email is locked out")
	}
}

func TestLimitPerAddress(t *testing.T) {
	l := newTestLimiter()
	for i := range addressLimit {
		fail(t, l, fmt.Sprint("user", i), here)
	}
	if !refused(l, "someone new", here) {
		t.Error("attempt 21 was allowed")
	}
	if refused(l, "someone new", elsewhere) {
		t.Error("another address is locked out")
	}
}

func TestSuccessClearsOnlyThePair(t *testing.T) {
	l := newTestLimiter()
	for range addressLimit / (pairLimit - 1) {
		for range pairLimit - 1 {
			fail(t, l, "own account", here)
		}
		rules := signInRules("own account", here)
		if a, err := l.Reserve(rules...); err == nil {
			a.Succeeded(rules[0].Key)
		}
	}
	if !refused(l, "victim", here) {
		t.Error("signing in to an own account reset the limit for the address")
	}
}

func TestIPv6BlockCountsAsOneAddress(t *testing.T) {
	l := newTestLimiter()
	for i := range pairLimit {
		fail(t, l, "a", netip.MustParseAddr(fmt.Sprintf("2001:db8:1:2::%x", i+1)))
	}
	if !refused(l, "a", netip.MustParseAddr("2001:db8:1:2::ffff")) {
		t.Error("another address in the same /64 was allowed")
	}
}

// inBlock is an address in one of the /64 blocks of 2001:db8:1::/48.
func inBlock(n int) netip.Addr {
	return netip.MustParseAddr(fmt.Sprintf("2001:db8:1:%x::1", n))
}

func TestLimitPerWideIPv6Block(t *testing.T) {
	l := newTestLimiter()
	for i := range wideLimit { // the first block is 2001:db8:1:0::/64
		fail(t, l, fmt.Sprint("user", i), inBlock(i))
	}
	if !refused(l, "someone new", inBlock(wideLimit)) {
		t.Error("attempt 61 from the same /48 was allowed")
	}
	if refused(l, "someone new", netip.MustParseAddr("2001:db8:2::1")) {
		t.Error("another /48 is locked out")
	}
	if refused(l, "someone new", here) {
		t.Error("an IPv4 address is locked out")
	}
}

func TestIPv4HasNoWiderLimit(t *testing.T) {
	for _, format := range []string{"203.0.113.%d", "::ffff:203.0.113.%d"} {
		l := newTestLimiter()
		for i := range 2 * wideLimit {
			fail(t, l, fmt.Sprint("user", i), netip.MustParseAddr(fmt.Sprintf(format, i)))
		}
	}
}

func TestSuccessKeepsTheWideCount(t *testing.T) {
	l := newTestLimiter()
	for i := range wideLimit - 1 {
		fail(t, l, "own account", inBlock(i))
	}
	rules := signInRules("own account", inBlock(0))
	a, err := l.Reserve(rules...)
	if err != nil {
		t.Fatal(err)
	}
	a.Succeeded(rules[0].Key)
	fail(t, l, "victim", inBlock(wideLimit))
	if !refused(l, "victim", inBlock(wideLimit+1)) {
		t.Error("signing in to an own account reset the limit for the /48")
	}
}
