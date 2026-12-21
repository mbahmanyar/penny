package users

import (
	"fmt"
	"net/netip"
	"sync"
	"time"
)

const (
	limitWindow  = 15 * time.Minute
	pairLimit    = 5
	addressLimit = 20
)

// TooManyAttempts means that a limit on failed passwords was reached.
type TooManyAttempts struct{ RetryAfter time.Duration }

func (e TooManyAttempts) Error() string {
	return fmt.Sprintf("too many failed attempts, try again in %s", e.RetryAfter)
}

// limiter counts failed passwords in memory, per address and per email and
// address together. It is not per email alone, so a stranger cannot lock
// someone out of their own account.
type limiter struct {
	now func() time.Time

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

func newLimiter(now func() time.Time) *limiter {
	return &limiter{now: now, entries: make(map[string]*entry)}
}

// attempt is one password check. Exactly one of its methods must be called.
type attempt struct {
	limiter       *limiter
	pair, address *entry
}

// reserve counts an attempt before the password is checked. Without that, many
// guesses sent at once would all pass before the first one is counted.
func (l *limiter) reserve(email string, from netip.Addr) (*attempt, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	l.sweep(now)

	block := addressBlock(from)
	a := &attempt{limiter: l, pair: l.entry(block+" "+email, pairLimit), address: l.entry(block, addressLimit)}
	var wait time.Duration
	for _, e := range []*entry{a.pair, a.address} {
		e.prune(now)
		if len(e.failures)+e.pending >= e.limit {
			retry := time.Minute // only unfinished attempts are in the way
			if len(e.failures) > 0 {
				retry = e.failures[0].Add(limitWindow).Sub(now)
			}
			wait = max(wait, retry)
		}
	}
	if wait > 0 {
		return nil, TooManyAttempts{RetryAfter: wait}
	}
	a.pair.pending++
	a.address.pending++
	return a, nil
}

// failed counts the attempt, and returns how many limits it reached that were
// not reported in the last 15 minutes.
func (a *attempt) failed() int {
	a.limiter.mu.Lock()
	defer a.limiter.mu.Unlock()
	now := a.limiter.now()
	reached := 0
	for _, e := range []*entry{a.pair, a.address} {
		e.pending--
		e.prune(now)
		e.failures = append(e.failures, now)
		if len(e.failures) >= e.limit && (e.reported.IsZero() || now.Sub(e.reported) >= limitWindow) {
			e.reported = now
			reached++
		}
	}
	return reached
}

// succeeded forgets earlier failures for this email and address. The address
// keeps its own count, so that a valid account cannot be used to reset it.
func (a *attempt) succeeded() {
	a.limiter.mu.Lock()
	defer a.limiter.mu.Unlock()
	a.pair.pending--
	a.address.pending--
	a.pair.failures = nil
}

// cancelled gives the attempt back, because no password was checked.
func (a *attempt) cancelled() {
	a.limiter.mu.Lock()
	defer a.limiter.mu.Unlock()
	a.pair.pending--
	a.address.pending--
}

func (l *limiter) entry(key string, limit int) *entry {
	e := l.entries[key]
	if e == nil {
		e = &entry{limit: limit}
		l.entries[key] = e
	}
	return e
}

// sweep forgets entries that no longer matter, at most once per window.
func (l *limiter) sweep(now time.Time) {
	if now.Sub(l.swept) < limitWindow {
		return
	}
	l.swept = now
	for key, e := range l.entries {
		e.prune(now)
		if len(e.failures) == 0 && e.pending == 0 && now.Sub(e.reported) >= limitWindow {
			delete(l.entries, key)
		}
	}
}

func (e *entry) prune(now time.Time) {
	for len(e.failures) > 0 && now.Sub(e.failures[0]) >= limitWindow {
		e.failures = e.failures[1:]
	}
}

// addressBlock is the unit that limits count. One connection usually controls a
// whole IPv6 /64, so that block counts as one address.
func addressBlock(a netip.Addr) string {
	a = a.Unmap().WithZone("")
	if a.Is6() {
		return netip.PrefixFrom(a, 64).Masked().String()
	}
	return a.String()
}
