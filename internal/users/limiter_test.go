package users

import (
	"errors"
	"fmt"
	"net/netip"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

var (
	here      = netip.MustParseAddr("203.0.113.1")
	elsewhere = netip.MustParseAddr("203.0.113.2")
)

type clock struct{ t time.Time }

func (c *clock) now() time.Time          { return c.t }
func (c *clock) advance(d time.Duration) { c.t = c.t.Add(d) }

func newTestLimiter() (*limiter, *clock) {
	c := &clock{t: time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)}
	return newLimiter(c.now), c
}

// fail makes one failed attempt and returns how many limits it reached.
func fail(t *testing.T, l *limiter, email string, from netip.Addr) int {
	t.Helper()
	a, err := l.reserve(email, from)
	if err != nil {
		t.Fatalf("%s from %s: %v", email, from, err)
	}
	return a.failed()
}

func refused(l *limiter, email string, from netip.Addr) bool {
	a, err := l.reserve(email, from)
	if err == nil {
		a.cancelled()
	}
	return errors.As(err, &TooManyAttempts{})
}

func TestLimitPerEmailAndAddress(t *testing.T) {
	l, _ := newTestLimiter()
	for i := range pairLimit {
		want := 0
		if i == pairLimit-1 {
			want = 1
		}
		if got := fail(t, l, "a", here); got != want {
			t.Errorf("failure %d reported %d limits, want %d", i+1, got, want)
		}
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
	l, _ := newTestLimiter()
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

func TestLimitWindowSlides(t *testing.T) {
	l, c := newTestLimiter()
	fail(t, l, "a", here)
	c.advance(14 * time.Minute)
	for range 4 {
		fail(t, l, "a", here)
	}
	_, err := l.reserve("a", here)
	var limit TooManyAttempts
	if !errors.As(err, &limit) || limit.RetryAfter != time.Minute {
		t.Fatalf("got %v, want a wait of one minute", err)
	}
	c.advance(time.Minute)
	if got := fail(t, l, "a", here); got != 0 {
		t.Error("the same limit was reported twice within 15 minutes")
	}
	if !refused(l, "a", here) {
		t.Error("only the oldest failure should be forgotten")
	}
	c.advance(limitWindow)
	for i := range pairLimit {
		if got := fail(t, l, "a", here); i == pairLimit-1 && got != 1 {
			t.Error("a limit reached later was not reported")
		}
	}
}

func TestParallelGuessesCannotPassTheLimit(t *testing.T) {
	l, _ := newTestLimiter()
	var checked atomic.Int32
	var wg sync.WaitGroup
	for range 50 {
		wg.Go(func() {
			if a, err := l.reserve("a", here); err == nil {
				checked.Add(1)
				time.Sleep(10 * time.Millisecond)
				a.failed()
			}
		})
	}
	wg.Wait()
	if n := checked.Load(); n > pairLimit {
		t.Errorf("%d passwords were checked", n)
	}
}

func TestSuccessClearsOnlyThePair(t *testing.T) {
	l, _ := newTestLimiter()
	for range addressLimit / (pairLimit - 1) {
		for range pairLimit - 1 {
			fail(t, l, "own account", here)
		}
		if a, err := l.reserve("own account", here); err == nil {
			a.succeeded()
		}
	}
	if !refused(l, "victim", here) {
		t.Error("signing in to an own account reset the limit for the address")
	}
}

func TestCancelledAttemptsDoNotCount(t *testing.T) {
	l, _ := newTestLimiter()
	for range 30 {
		if refused(l, "a", here) {
			t.Fatal("refused")
		}
	}
}

func TestAddressBlock(t *testing.T) {
	for in, want := range map[string]string{
		"203.0.113.1":                      "203.0.113.1",
		"::ffff:203.0.113.1":               "203.0.113.1",
		"2001:db8:1:2::1":                  "2001:db8:1:2::/64",
		"2001:db8:1:2:ffff:ffff:ffff:ffff": "2001:db8:1:2::/64",
		"fe80::1%eth0":                     "fe80::/64",
	} {
		if got := addressBlock(netip.MustParseAddr(in)); got != want {
			t.Errorf("%s: got %s, want %s", in, got, want)
		}
	}
}

func TestSweepForgetsOldEntries(t *testing.T) {
	l, c := newTestLimiter()
	for i := range 10 {
		fail(t, l, fmt.Sprint(i), here)
	}
	c.advance(2 * limitWindow)
	refused(l, "x", elsewhere)
	if n := len(l.entries); n != 2 {
		t.Errorf("%d entries are kept, want the 2 just used", n)
	}
}
