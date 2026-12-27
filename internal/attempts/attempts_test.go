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

func TestWideBlock(t *testing.T) {
	for in, want := range map[string]string{
		"203.0.113.1":                         "",
		"::ffff:203.0.113.1":                  "",
		"2001:db8:1:2::1":                     "2001:db8:1::/48",
		"2001:db8:1:ffff:ffff:ffff:ffff:ffff": "2001:db8:1::/48",
		"2001:db8:1::1":                       "2001:db8:1::/48",
		"2001:db8:2::1":                       "2001:db8:2::/48",
		"fe80::1%eth0":                        "fe80::/48",
	} {
		a := netip.MustParseAddr(in)
		got, ok := WideBlock(a)
		if got != want || ok != (want != "") {
			t.Errorf("%s: got %q, %v, want %q", in, got, ok, want)
		}
		if got == AddressBlock(a) {
			t.Errorf("%s: both blocks have the key %s", in, got)
		}
	}
}

func TestSweepForgetsOldEntries(t *testing.T) {
	l, c := newTestLimiter()
	for i := range 10 {
		fail(t, l, one(fmt.Sprint(i)))
	}
	c.advance(2 * window)
	fail(t, l, one("x"), one("y"))
	if n := len(l.entries); n != 2 {
		t.Errorf("%d entries are kept, want the 2 just used", n)
	}
}

func TestRefusedAttemptsStoreNothing(t *testing.T) {
	l, _ := newTestLimiter()
	wide := Rule{Key: "wide", Limit: 3}
	for range 3 {
		fail(t, l, one("a"), wide)
	}
	for i := range 100 {
		if !refused(l, one(fmt.Sprint("new", i)), wide, one(fmt.Sprint("other", i))) {
			t.Fatal("the wider rule did not apply")
		}
	}
	if n := len(l.entries); n != 2 {
		t.Errorf("%d entries are kept, want the 2 of the counted attempts", n)
	}
}

func TestAttemptsThatDoNotCountLeaveNothing(t *testing.T) {
	l, _ := newTestLimiter()
	for name, end := range map[string]func(*Attempt){
		"cancelled":         func(a *Attempt) { a.Cancelled() },
		"succeeded":         func(a *Attempt) { a.Succeeded() },
		"succeeded, forgot": func(a *Attempt) { a.Succeeded("a") },
	} {
		a, err := l.Reserve(one("a"), one("b"))
		if err != nil {
			t.Fatal(err)
		}
		end(a)
		if n := len(l.entries); n != 0 {
			t.Errorf("%s: %d entries are kept", name, n)
		}
	}
}

func TestUnfinishedAttemptsAreNeverForgotten(t *testing.T) {
	l, c := newTestLimiter()
	var unfinished []*Attempt
	for range 5 {
		a, err := l.Reserve(one("a"))
		if err != nil {
			t.Fatal(err)
		}
		unfinished = append(unfinished, a)
	}
	// Neither a sweep nor the end of another attempt may drop the four others.
	c.advance(2 * window)
	fail(t, l, one("b"))
	unfinished[0].Cancelled()
	if refused(l, one("a")) {
		t.Error("the cancelled attempt still counts")
	}
	for _, a := range unfinished[1:] {
		a.Failed()
	}
	fail(t, l, one("a"))
	if !refused(l, one("a")) {
		t.Error("attempts that took long were not counted")
	}
}

func TestReportedLimitIsRememberedAfterASuccess(t *testing.T) {
	l, c := newTestLimiter()
	fail(t, l, one("a"))
	c.advance(time.Minute)
	for range 4 {
		fail(t, l, one("a"))
	}
	c.advance(window - time.Minute) // room for one attempt
	a, err := l.Reserve(one("a"))
	if err != nil {
		t.Fatal(err)
	}
	a.Succeeded("a")
	for range 5 {
		if fail(t, l, one("a")) != 0 {
			t.Error("the same limit was reported twice within one window")
		}
	}
}

// newRequestLimiter is a limiter as for requests, with a window of a minute.
func newRequestLimiter() (*Limiter, *clock) {
	_, c := newTestLimiter()
	return New(time.Minute, c.now), c
}

// wait returns how long a refused request has to wait, or 0 if it was counted.
func wait(t *testing.T, l *Limiter, r Rule) time.Duration {
	t.Helper()
	err := l.Take(r)
	if err == nil {
		return 0
	}
	var limit TooManyAttempts
	if !errors.As(err, &limit) || limit.RetryAfter <= 0 {
		t.Fatalf("%v: %v", r, err)
	}
	return limit.RetryAfter
}

func TestTakeCountsAtOnce(t *testing.T) {
	l, c := newRequestLimiter()
	for i := range 5 {
		if d := wait(t, l, one("a")); d != 0 {
			t.Fatalf("call %d was refused", i+1)
		}
		c.advance(10 * time.Second)
	}
	// The five calls came after 0, 10, 20, 30 and 40 seconds; now it is 50.
	if d := wait(t, l, one("a")); d != 10*time.Second {
		t.Errorf("the sixth call has to wait %s, want 10s", d)
	}
	if d := wait(t, l, one("b")); d != 0 {
		t.Error("another key is limited")
	}
	c.advance(10*time.Second - time.Millisecond)
	if d := wait(t, l, one("a")); d != time.Millisecond {
		t.Errorf("just before the oldest call is a window old: a wait of %s, want 1ms", d)
	}
	c.advance(time.Millisecond)
	if d := wait(t, l, one("a")); d != 0 {
		t.Fatalf("still refused after the wait, for %s", d)
	}
	if d := wait(t, l, one("a")); d != 10*time.Second {
		t.Errorf("only the oldest call should be forgotten: a wait of %s, want 10s", d)
	}
}

func TestTakeDoesNotCountRefusedCalls(t *testing.T) {
	l, c := newRequestLimiter()
	for range 5 {
		wait(t, l, one("a"))
	}
	for range 59 {
		c.advance(time.Second)
		if wait(t, l, one("a")) == 0 {
			t.Fatal("a call within the window was allowed")
		}
	}
	c.advance(time.Second)
	for i := range 5 {
		if d := wait(t, l, one("a")); d != 0 {
			t.Fatalf("call %d after a minute of refused calls has to wait %s", i+1, d)
		}
	}
}

// Many calls at once, at moments a few seconds apart: no window of a minute may
// hold more than the limit, and each moment uses all that the limit leaves.
func TestParallelTakesCannotPassTheLimit(t *testing.T) {
	l, c := newRequestLimiter()
	var taken []time.Time
	for moment := range 100 {
		now := c.now()
		recent := 0
		for _, at := range taken {
			if now.Sub(at) < time.Minute {
				recent++
			}
		}
		var allowed atomic.Int32
		var wg sync.WaitGroup
		for range 1 + moment%8 {
			wg.Go(func() {
				if l.Take(one("a")) == nil {
					allowed.Add(1)
				}
			})
		}
		wg.Wait()
		if want := min(1+moment%8, 5-recent); int(allowed.Load()) != want {
			t.Fatalf("at %s: %d calls were allowed, want %d", now.Format(time.TimeOnly), allowed.Load(), want)
		}
		for range allowed.Load() {
			taken = append(taken, now)
		}
		c.advance(7 * time.Second)
	}
	for i := 5; i < len(taken); i++ {
		if d := taken[i].Sub(taken[i-5]); d < time.Minute {
			t.Fatalf("6 calls within %s", d)
		}
	}

	// All at once, far more than the limit.
	var allowed atomic.Int32
	var wg sync.WaitGroup
	for range 500 {
		wg.Go(func() {
			if l.Take(Rule{Key: "b", Limit: 120}) == nil {
				allowed.Add(1)
			}
		})
	}
	wg.Wait()
	if n := allowed.Load(); n != 120 {
		t.Errorf("%d of 500 calls were allowed, want 120", n)
	}
}

func TestSweepForgetsTakenCalls(t *testing.T) {
	l, c := newRequestLimiter()
	for i := range 10 {
		wait(t, l, one(fmt.Sprint(i)))
	}
	c.advance(2 * time.Minute)
	wait(t, l, one("x"))
	if n := len(l.entries); n != 1 {
		t.Errorf("%d entries are kept, want the 1 just used", n)
	}
}
