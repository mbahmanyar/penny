// Package attempts limits in memory how often something may happen: failed
// password checks, and requests with an API key. Each of them counts towards one
// or more keys, such as an address, and each key has its limit.
package attempts

import (
	"fmt"
	"net/netip"
	"sync"
	"time"
)

// TooManyAttempts means that a limit was reached.
type TooManyAttempts struct{ RetryAfter time.Duration }

func (e TooManyAttempts) Error() string {
	return fmt.Sprintf("too many failed attempts, try again in %s", e.RetryAfter)
}

// Rule is one key that an attempt or a request counts towards, and how many of
// them, at least 1, it may have within the window: failed attempts, or all
// requests.
type Rule struct {
	Key   string
	Limit int
}

// Limiter counts per key within a sliding window.
type Limiter struct {
	window time.Duration
	now    func() time.Time

	mu      sync.Mutex
	entries map[string]*entry
	swept   time.Time
}

type entry struct {
	limit    int
	failures []time.Time // or the requests that Take counted
	pending  int         // attempts whose password is being checked
	reported time.Time
}

// New returns a limiter that forgets what it counted after window.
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
// guesses sent at once would all pass before the first one is counted. A refused
// attempt stores nothing.
func (l *Limiter) Reserve(rules ...Rule) (*Attempt, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	l.sweep(now)

	var wait time.Duration
	for _, r := range rules {
		e := l.entries[r.Key]
		if e == nil {
			continue
		}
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
	a := &Attempt{limiter: l}
	for _, r := range rules {
		e := l.entry(r.Key, r.Limit)
		e.pending++
		a.keys, a.entries = append(a.keys, r.Key), append(a.entries, e)
	}
	return a, nil
}

// Take counts a request at once, unless the rule's limit is reached within the
// window. A refused request is not counted. Use a key either with Take or with
// Reserve, not both.
func (l *Limiter) Take(r Rule) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	l.sweep(now)

	e := l.entry(r.Key, r.Limit)
	e.prune(now, l.window)
	if len(e.failures) >= e.limit {
		return TooManyAttempts{RetryAfter: e.failures[0].Add(l.window).Sub(now)}
	}
	e.failures = append(e.failures, now)
	return nil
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
	a.forgetUnused()
}

// Cancelled gives the attempt back, because no password was checked.
func (a *Attempt) Cancelled() {
	a.limiter.mu.Lock()
	defer a.limiter.mu.Unlock()
	for _, e := range a.entries {
		e.pending--
	}
	a.forgetUnused()
}

// forgetUnused drops the entries that are empty after an attempt that did not
// count, so that they do not pile up until the next sweep.
func (a *Attempt) forgetUnused() {
	now := a.limiter.now()
	for i, e := range a.entries {
		a.limiter.forgetIfUnused(a.keys[i], e, now)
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
		l.forgetIfUnused(key, e, now)
	}
}

// forgetIfUnused keeps the entry of an unfinished attempt, which would otherwise
// not be counted.
func (l *Limiter) forgetIfUnused(key string, e *entry, now time.Time) {
	e.prune(now, l.window)
	if len(e.failures) == 0 && e.pending == 0 && now.Sub(e.reported) >= l.window {
		delete(l.entries, key)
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

// WideBlock is the IPv6 /48 around an address, which one person often controls
// as a whole. Limits count it in addition to AddressBlock, and its text is never
// the same as one from there. IPv4 addresses have none.
func WideBlock(a netip.Addr) (string, bool) {
	a = a.Unmap().WithZone("")
	if !a.Is6() {
		return "", false
	}
	return netip.PrefixFrom(a, 48).Masked().String(), true
}
