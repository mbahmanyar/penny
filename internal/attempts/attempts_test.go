package attempts

import (
	"errors"
	"fmt"
	"net/netip"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const window = 10 * time.Minute

type clock struct{ t time.Time }

func (c *clock) now() time.Time          { return c.t }
func (c *clock) advance(d time.Duration) { c.t = c.t.Add(d) }

func newTestLimiter() (*Limiter, *clock) {
	c := &clock{t: time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)}
	return New(window, c.now), c
}

func one(key string) Rule { return Rule{Key: key, Limit: 5} }

// fail makes one failed attempt and returns how many limits it reached.
func fail(t *testing.T, l *Limiter, rules ...Rule) int {
	t.Helper()
	a, err := l.Reserve(rules...)
	if err != nil {
		t.Fatalf("%v: %v", rules, err)
	}
	return a.Failed()
}

func refused(l *Limiter, rules ...Rule) bool {
	a, err := l.Reserve(rules...)
	if err == nil {
		a.Cancelled()
	}
	return errors.As(err, &TooManyAttempts{})
}

func TestLimitPerKey(t *testing.T) {
	l, _ := newTestLimiter()
	for i := range 5 {
		want := 0
		if i == 4 {
			want = 1
		}
		if got := fail(t, l, one("a")); got != want {
			t.Errorf("failure %d reported %d limits, want %d", i+1, got, want)
		}
	}
	if !refused(l, one("a")) {
		t.Error("a sixth attempt was allowed")
	}
	if refused(l, one("b")) {
		t.Error("another key is limited")
	}
}

func TestEveryRuleMustAllow(t *testing.T) {
	l, _ := newTestLimiter()
	wide := Rule{Key: "wide", Limit: 3}
	for i := range 3 {
		fail(t, l, one(fmt.Sprint(i)), wide)
	}
	if !refused(l, one("new"), wide) {
		t.Error("the wider rule did not apply")
	}
	if refused(l, one("new")) {
		t.Error("the narrow rule alone should allow it")
	}
}

func TestWindowSlides(t *testing.T) {
	l, c := newTestLimiter()
	fail(t, l, one("a"))
	c.advance(window - time.Minute)
	for range 4 {
		fail(t, l, one("a"))
	}
	_, err := l.Reserve(one("a"))
	var limit TooManyAttempts
	if !errors.As(err, &limit) || limit.RetryAfter != time.Minute {
		t.Fatalf("got %v, want a wait of one minute", err)
	}
	c.advance(time.Minute)
	if got := fail(t, l, one("a")); got != 0 {
		t.Error("the same limit was reported twice within one window")
	}
	if !refused(l, one("a")) {
		t.Error("only the oldest failure should be forgotten")
	}
	c.advance(window)
	for i := range 5 {
		if got := fail(t, l, one("a")); i == 4 && got != 1 {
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
			if a, err := l.Reserve(one("a")); err == nil {
				checked.Add(1)
				time.Sleep(10 * time.Millisecond)
				a.Failed()
			}
		})
	}
	wg.Wait()
	if n := checked.Load(); n > 5 {
		t.Errorf("%d passwords were checked", n)
	}
}

func TestSucceededForgetsOnlyTheNamedKeys(t *testing.T) {
	l, _ := newTestLimiter()
	for range 4 {
		fail(t, l, one("pair"), one("address"))
	}
	a, err := l.Reserve(one("pair"), one("address"))
	if err != nil {
		t.Fatal(err)
	}
	a.Succeeded("pair")
	if refused(l, one("pair")) {
		t.Error("the named key kept its failures")
	}
	fail(t, l, one("address"))
	if !refused(l, one("address")) {
		t.Error("a key that was not named lost its failures")
	}
}

func TestSucceededWithoutKeysForgetsNothing(t *testing.T) {
	l, _ := newTestLimiter()
	for range 4 {
		fail(t, l, one("a"))
	}
	a, _ := l.Reserve(one("a"))
	a.Succeeded()
	fail(t, l, one("a"))
	if !refused(l, one("a")) {
		t.Error("a success cleared the count")
	}
}

func TestCancelledAttemptsDoNotCount(t *testing.T) {
	l, _ := newTestLimiter()
	for range 30 {
		if refused(l, one("a")) {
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
		if got := AddressBlock(netip.MustParseAddr(in)); got != want {
			t.Errorf("%s: got %s, want %s", in, got, want)
		}
	}
}

func TestSweepForgetsOldEntries(t *testing.T) {
	l, c := newTestLimiter()
	for i := range 10 {
		fail(t, l, one(fmt.Sprint(i)))
	}
	c.advance(2 * window)
	refused(l, one("x"), one("y"))
	if n := len(l.entries); n != 2 {
		t.Errorf("%d entries are kept, want the 2 just used", n)
	}
}
