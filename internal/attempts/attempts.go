// Package attempts limits failed password checks in memory. Each check counts
// towards one or more keys, such as an address, and each key has its limit.
package attempts

import (
	"fmt"
	"net/netip"
	"sync"
	"time"
)

// TooManyAttempts means that a limit on failed passwords was reached.
type TooManyAttempts struct{ RetryAfter time.Duration }

func (e TooManyAttempts) Error() string {
	return fmt.Sprintf("too many failed attempts, try again in %s", e.RetryAfter)
}

// Rule is one key that an attempt counts towards, and how many failures it may
// have within the window.
type Rule struct {
	Key   string
	Limit int
}

// Limiter counts failures per key within a sliding window.
type Limiter struct {
	window time.Duration
	now    func() time.Time

	mu      sync.Mutex
	entries map[string]*entry
	swept   time.Time
}

type entry struct {
	limit    int
	failures []time.Time
	pending  int // attempts whose password is being checked
	reported time.Time
}

// New returns a limiter that forgets failures after window.
func New(window time.Duration, now func() time.Time) *Limiter {
	return &Limiter{window: window, now: now, entries: make(map[string]*entry)}
}

// Attempt is one password check. Exactly one of its methods must be called.
type Attempt struct {
	limiter *Limiter
	keys    []string
	entries []*entry
}

// Reserve counts an attempt before the password is checked. Without that, many
// guesses sent at once would all pass before the first one is counted.
func (l *Limiter) Reserve(rules ...Rule) (*Attempt, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	l.sweep(now)

	a := &Attempt{limiter: l}
	var wait time.Duration
	for _, r := range rules {
		e := l.entry(r.Key, r.Limit)
		a.keys, a.entries = append(a.keys, r.Key), append(a.entries, e)
		e.prune(now, l.window)
		if len(e.failures)+e.pending >= e.limit {
			retry := time.Minute // only unfinished attempts are in the way
			if len(e.failures) > 0 {
				retry = e.failures[0].Add(l.window).Sub(now)
			}
			wait = max(wait, retry)
		}
	}
	if wait > 0 {
		return nil, TooManyAttempts{RetryAfter: wait}
	}
	for _, e := range a.entries {
		e.pending++
	}
	return a, nil
}

// Failed counts the attempt, and returns how many limits it reached that were
// not reported within the last window.
func (a *Attempt) Failed() int {
	l := a.limiter
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	reached := 0
	for _, e := range a.entries {
		e.pending--
		e.prune(now, l.window)
		e.failures = append(e.failures, now)
		if len(e.failures) >= e.limit && (e.reported.IsZero() || now.Sub(e.reported) >= l.window) {
			e.reported = now
			reached++
		}
	}
	return reached
}

// Succeeded ends the attempt without counting it, and forgets the earlier
// failures of the keys named in forget. The other keys keep their count.
func (a *Attempt) Succeeded(forget ...string) {
	l := a.limiter
	l.mu.Lock()
	defer l.mu.Unlock()
	for i, e := range a.entries {
		e.pending--
		for _, key := range forget {
			if a.keys[i] == key {
				e.failures = nil
			}
		}
	}
}

// Cancelled gives the attempt back, because no password was checked.
func (a *Attempt) Cancelled() {
	a.limiter.mu.Lock()
	defer a.limiter.mu.Unlock()
	for _, e := range a.entries {
		e.pending--
	}
}

func (l *Limiter) entry(key string, limit int) *entry {
	e := l.entries[key]
	if e == nil {
		e = &entry{limit: limit}
		l.entries[key] = e
	}
	return e
}

// sweep forgets entries that no longer matter, at most once per window.
func (l *Limiter) sweep(now time.Time) {
	if now.Sub(l.swept) < l.window {
		return
	}
	l.swept = now
	for key, e := range l.entries {
		e.prune(now, l.window)
		if len(e.failures) == 0 && e.pending == 0 && now.Sub(e.reported) >= l.window {
			delete(l.entries, key)
		}
	}
}

func (e *entry) prune(now time.Time, window time.Duration) {
	for len(e.failures) > 0 && now.Sub(e.failures[0]) >= window {
		e.failures = e.failures[1:]
	}
}

// AddressBlock is the unit that limits count. One connection usually controls a
// whole IPv6 /64, so that block counts as one address.
func AddressBlock(a netip.Addr) string {
	a = a.Unmap().WithZone("")
	if a.Is6() {
		return netip.PrefixFrom(a, 64).Masked().String()
	}
	return a.String()
}
