// Package analytics records visits to short links and works out the figures
// about them. It keeps nothing that names a visitor: addresses and browser names
// stay in memory, and only until the recorder has read them.
package analytics

import (
	"context"
	"crypto/rand"
	"errors"
	"log/slog"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"penny/internal/db/sqlc"
)

const (
	handOverSize = 1000
	maxWaiting   = 10_000
	batchSize    = 500

	writeInterval = 5 * time.Second
	writeTimeout  = 5 * time.Second
	// stopRetry is how long a failed write waits while Penny is stopping.
	stopRetry = time.Second
	// lostInterval is the least time between two log lines about lost clicks.
	lostInterval = time.Minute
)

const (
	lostMessage    = "Some clicks were lost and are missing from the figures"
	failedMessage  = "Clicks could not be written and will be tried again"
	refusedMessage = "The database refused some clicks"
)

// Visit is one visit that was sent to a link's destination.
type Visit struct {
	Time   time.Time
	LinkID int64
	// Address, BrowserName and Referrer never leave the recorder.
	Address     netip.Addr
	BrowserName string
	Referrer    string
	// Country is what the country header says, if a trusted proxy sent it. The
	// recorder believes it.
	Country string
	// Host is the one that the visitor opened.
	Host string
	// QR says that the visitor scanned the link's QR code.
	QR bool
}

// click is what is stored of a visit.
type click struct {
	// id is made once, so that a repeated write is recognised.
	id       pgtype.UUID
	linkID   int64
	time     time.Time
	country  string
	browser  string
	system   string
	device   string
	referrer string
	qr, bot  bool
	mark     []byte
}

// Recorder writes clicks to the database, away from the redirects that they
// come from. One goroutine does all the work.
type Recorder struct {
	pool     *pgxpool.Pool
	ownHost  string
	lookUp   CountryLookup // nil without a country database
	log      *slog.Logger
	interval time.Duration
	now      func() time.Time // for the log only

	visits chan Visit
	lost   atomic.Int64

	// mu makes sure that no visit is handed over once stopped is set. visits is
	// never closed, because a handler could still be sending.
	mu       sync.Mutex
	stopped  bool
	stopping chan struct{}
	done     chan struct{}
	// ctx ends when the recorder has to give up.
	ctx    context.Context
	giveUp context.CancelFunc

	// Only the goroutine uses these.
	marker   marker
	waiting  []click
	reported time.Time
}

// NewRecorder starts a recorder. ownHost is the host that Penny itself runs on,
// and days are those of zone. Countries that no header names come from lookUp,
// which may be nil. Call Stop before closing the pool.
func NewRecorder(pool *pgxpool.Pool, ownHost string, zone *time.Location, lookUp CountryLookup, log *slog.Logger) *Recorder {
	r := newRecorder(pool, ownHost, zone, lookUp, log)
	go r.run()
	return r
}

func newRecorder(pool *pgxpool.Pool, ownHost string, zone *time.Location, lookUp CountryLookup, log *slog.Logger) *Recorder {
	r := &Recorder{
		pool: pool, ownHost: ownHost, lookUp: lookUp, log: log, interval: writeInterval, now: time.Now,
		visits: make(chan Visit, handOverSize), stopping: make(chan struct{}), done: make(chan struct{}),
		marker: marker{zone: zone},
	}
	r.ctx, r.giveUp = context.WithCancel(context.Background())
	return r
}

// Record hands over a visit. It never waits: if the recorder cannot keep up, or
// was stopped, the click is lost.
func (r *Recorder) Record(v Visit) {
	v.BrowserName, v.Referrer, v.Country, v.Host = cut(v.BrowserName), cut(v.Referrer), cut(v.Country), cut(v.Host)
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.stopped {
		select {
		case r.visits <- v:
			return
		default:
		}
	}
	r.lost.Add(1)
}

// Stop writes every click that was handed over before it, and returns when that
// is done. If ctx ends first, the rest is lost. Clicks handed over after it are
// dropped, and no longer logged.
func (r *Recorder) Stop(ctx context.Context) {
	r.mu.Lock()
	if !r.stopped {
		r.stopped = true
		close(r.stopping)
	}
	r.mu.Unlock()

	select {
	case <-r.done:
	case <-ctx.Done():
	}
	r.giveUp()
	<-r.done
}

func (r *Recorder) run() {
	defer close(r.done)
	timer := time.NewTimer(r.interval)
	defer timer.Stop()
	failed := false
	for {
		r.reportLost(false)
		// After a failure, only the timer brings the next try.
		if failed || len(r.waiting) < batchSize {
			select {
			case v := <-r.visits:
				r.takeIn(v)
				continue
			case <-timer.C:
			case <-r.stopping:
				r.finish()
				return
			}
		}
		failed = !r.writeBatch()
		timer.Reset(r.interval)
		// Many batches in a row must not leave the hand-over full.
		r.takeInAll()
	}
}

// finish writes what is left, until Stop gives up.
func (r *Recorder) finish() {
	r.takeInAll()
	for len(r.waiting) > 0 && r.ctx.Err() == nil {
		if !r.writeBatch() {
			select {
			case <-time.After(stopRetry):
			case <-r.ctx.Done():
			}
		}
	}
	r.lost.Add(int64(len(r.waiting)))
	r.waiting = nil
	r.reportLost(true)
}

// takeInAll takes in the visits that are in the hand-over right now.
func (r *Recorder) takeInAll() {
	for range len(r.visits) {
		r.takeIn(<-r.visits)
	}
}

// takeIn turns a visit into a click that waits to be written. The address and
// the browser name are gone afterwards.
func (r *Recorder) takeIn(v Visit) {
	if len(r.waiting) >= maxWaiting {
		r.lost.Add(1)
		return
	}
	// A panic here would stop Penny as a whole, and any visitor can send any
	// browser name to the parsers.
	defer func() {
		if recover() != nil {
			r.lost.Add(1)
		}
	}()
	c := click{
		id: pgtype.UUID{Valid: true}, linkID: v.LinkID, time: v.Time, qr: v.QR,
		referrer: referringSite(v.Referrer, r.ownHost, v.Host), mark: r.marker.mark(v),
		country: r.country(v),
	}
	_, _ = rand.Read(c.id.Bytes[:]) // never fails
	c.browser, c.system, c.device, c.bot = identify(v.BrowserName)
	r.waiting = append(r.waiting, c)
}

// writeBatch writes the clicks that have waited longest. It returns false if
// they have to be tried again.
func (r *Recorder) writeBatch() bool {
	n := min(len(r.waiting), batchSize)
	if n == 0 {
		return true
	}
	if err := r.write(r.ctx, r.waiting[:n]); err != nil {
		// The text of an error can quote data, so only its code is logged.
		code := errorCode(err)
		if !refused(code) {
			r.log.Warn(failedMessage, "code", code, "waiting", len(r.waiting))
			return false
		}
		// Postgres would refuse the same data every time.
		r.log.Error(refusedMessage, "code", code)
		r.lost.Add(int64(n))
	}
	r.waiting = slices.Delete(r.waiting, 0, n)
	return true
}

// write stores clicks and raises the totals of their links. Clicks that are
// already stored change nothing: when the connection breaks during a commit,
// nobody can know whether it succeeded.
func (r *Recorder) write(ctx context.Context, clicks []click) error {
	var batch sqlc.AddClicksParams
	for _, c := range clicks {
		batch.Ids = append(batch.Ids, c.id)
		batch.LinkIds = append(batch.LinkIds, c.linkID)
		batch.Times = append(batch.Times, c.time)
		batch.Countries = append(batch.Countries, c.country)
		batch.Devices = append(batch.Devices, c.device)
		batch.Systems = append(batch.Systems, c.system)
		batch.Browsers = append(batch.Browsers, c.browser)
		batch.ReferrerDomains = append(batch.ReferrerDomains, c.referrer)
		batch.AreQr = append(batch.AreQr, c.qr)
		batch.AreBots = append(batch.AreBots, c.bot)
		batch.VisitorHashes = append(batch.VisitorHashes, c.mark)
	}
	ctx, cancel := context.WithTimeout(ctx, writeTimeout)
	defer cancel()
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		q := sqlc.New(tx)
		if err := q.LockLinks(ctx, batch.LinkIds); err != nil {
			return err
		}
		return q.AddClicks(ctx, batch)
	})
}

// errorCode returns the SQLSTATE of an error, or "none" if it did not come from
// Postgres, for example because the connection broke or took too long.
func errorCode(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code
	}
	return "none"
}

// refused reports whether the data itself was refused: class 22 is a wrong
// value, and class 23 a broken rule of the table.
func refused(code string) bool { return strings.HasPrefix(code, "22") || strings.HasPrefix(code, "23") }

// reportLost logs how many clicks were lost since the last time, at most once a
// minute unless it is the last time.
func (r *Recorder) reportLost(last bool) {
	if r.lost.Load() == 0 || !last && r.now().Sub(r.reported) < lostInterval {
		return
	}
	r.reported = r.now()
	r.log.Error(lostMessage, "clicks", r.lost.Swap(0))
}
