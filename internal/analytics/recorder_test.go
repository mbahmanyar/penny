package analytics

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"net"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"penny/internal/db/dbtest"
	"penny/internal/db/sqlc"
	"penny/internal/users"
)

const (
	never = time.Hour // an interval that does not pass during a test

	privateAddress  = "203.0.113.77"
	privateBrowser  = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/143.0.0.0 Safari/537.36"
	privateReferrer = "https://news.example.org/private-page?q=1"
	botName         = "curl/8.17.0"
)

// logBuffer can be read while the recorder writes to it.
type logBuffer struct {
	mu   sync.Mutex
	text bytes.Buffer
}

func (b *logBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.text.Write(p)
}

func (b *logBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.text.String()
}

// testRecorder is a recorder with its database, log and clock.
type testRecorder struct {
	*Recorder
	t     *testing.T
	pool  *pgxpool.Pool // for the test itself
	logs  *logBuffer
	clock atomic.Int64 // seconds that have passed for the log
}

// record starts a recorder on links 1 to n of user 1.
func record(t *testing.T, n int, interval time.Duration) *testRecorder {
	t.Helper()
	pool := withLinks(t, n)
	return recordOn(t, pool, pool, interval)
}

// recordOn starts a recorder that writes through a pool of its own.
func recordOn(t *testing.T, pool, writes *pgxpool.Pool, interval time.Duration) *testRecorder {
	t.Helper()
	r := &testRecorder{t: t, pool: pool, logs: &logBuffer{}}
	r.Recorder = newRecorder(writes, "links.example.com", time.UTC, nil, slog.New(slog.NewJSONHandler(r.logs, nil)))
	r.interval = interval
	start := time.Now()
	r.now = func() time.Time { return start.Add(time.Duration(r.clock.Load()) * time.Second) }
	go r.run()
	t.Cleanup(func() {
		r.stop(time.Second)
		logs := r.logs.String()
		for _, private := range []string{privateAddress, "Mozilla", "Chrome", "example.org", "private-page", "link-1", "quoted"} {
			if strings.Contains(logs, private) {
				t.Errorf("the log contains %q:\n%s", private, logs)
			}
		}
	})
	return r
}

// withLinks returns a database with one user and links 1 to n.
func withLinks(t *testing.T, n int) *pgxpool.Pool {
	t.Helper()
	pool := dbtest.Pool(t)
	exec(t, pool, "INSERT INTO users (email, name, role) VALUES ('a@example.com', 'A', 'user')")
	exec(t, pool, `INSERT INTO links (user_id, slug, destination)
		SELECT 1, 'link-' || n, 'https://example.com' FROM generate_series(1, $1::int) n`, n)
	return pool
}

func exec(t *testing.T, pool *pgxpool.Pool, statement string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(t.Context(), statement, args...); err != nil {
		t.Fatal(err)
	}
}

func (r *testRecorder) stop(wait time.Duration) {
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	r.Stop(ctx)
}

// visit is a click by a person, on a link.
func visit(link int64) Visit {
	return Visit{Time: time.Now(), LinkID: link, Address: netip.MustParseAddr(privateAddress), BrowserName: "Acme/1.0",
		Referrer: privateReferrer, Host: "links.example.com"}
}

// record hands over n clicks on a link, without overfilling the hand-over.
func (r *testRecorder) record(n int, v Visit) {
	r.t.Helper()
	for range n {
		r.until("room in the hand-over", func() bool { return len(r.visits) < cap(r.visits) })
		r.Record(v)
	}
}

// until waits for something to become true.
func (r *testRecorder) until(what string, ok func() bool) {
	r.t.Helper()
	for deadline := time.Now().Add(20 * time.Second); !ok(); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			r.t.Fatalf("%s: did not happen. Log:\n%s", what, r.logs)
		}
	}
}

func (r *testRecorder) count(query string, args ...any) (n int) {
	r.t.Helper()
	if err := r.pool.QueryRow(r.t.Context(), query, args...).Scan(&n); err != nil {
		r.t.Fatal(err)
	}
	return n
}

func (r *testRecorder) stored() int { r.t.Helper(); return r.count("SELECT count(*) FROM clicks") }

// untilStored waits for n clicks in the database.
func (r *testRecorder) untilStored(n int) {
	r.t.Helper()
	r.until(fmt.Sprintf("%d stored clicks", n), func() bool { return r.stored() >= n })
	r.wantStored(n)
}

// wantStored checks the number of clicks, and that every total fits them.
func (r *testRecorder) wantStored(n int) {
	r.t.Helper()
	if got := r.stored(); got != n {
		r.t.Errorf("%d clicks are stored, want %d", got, n)
	}
	if wrong := r.count(`SELECT count(*) FROM links l WHERE click_count <>
		(SELECT count(*) FROM clicks c WHERE c.link_id = l.id AND NOT c.is_bot)`); wrong != 0 {
		r.t.Errorf("%d links have a total that does not fit their clicks", wrong)
	}
}

type logLine struct {
	Time   time.Time
	Msg    string
	Code   string
	Clicks int
}

func (r *testRecorder) lines(message string) (found []logLine) {
	r.t.Helper()
	for text := range strings.Lines(r.logs.String()) {
		var line logLine
		if err := json.Unmarshal([]byte(text), &line); err != nil {
			r.t.Fatalf("%v: %s", err, text)
		}
		if line.Msg == message {
			found = append(found, line)
		}
	}
	return found
}

// lostClicks is every click counted as lost, logged or not.
func (r *testRecorder) lostClicks() int {
	n := int(r.lost.Load())
	for _, line := range r.lines(lostMessage) {
		n += line.Clicks
	}
	return n
}

// failWrites makes Postgres refuse the next n writes with an error code, and
// lists the size of every batch that it accepts in the table batches.
func failWrites(t *testing.T, pool *pgxpool.Pool, n int, code string) {
	t.Helper()
	exec(t, pool, "CREATE SEQUENCE tries")
	exec(t, pool, "CREATE TABLE batches (id serial, clicks int, at timestamptz DEFAULT clock_timestamp())")
	exec(t, pool, fmt.Sprintf(`CREATE FUNCTION on_write() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
		-- A sequence keeps its number when the write is rolled back.
		IF nextval('tries') <= %d THEN
			RAISE EXCEPTION 'quoted %%', (SELECT string_agg(referrer_domain, ' ') FROM added) USING ERRCODE = '%s', DETAIL = 'quoted';
		END IF;
		INSERT INTO batches (clicks) SELECT count(*) FROM added;
		RETURN NULL;
	END $$`, n, code))
	exec(t, pool, "CREATE TRIGGER on_write AFTER INSERT ON clicks REFERENCING NEW TABLE AS added FOR EACH STATEMENT EXECUTE FUNCTION on_write()")
	t.Cleanup(func() {
		if _, err := pool.Exec(context.Background(), "DROP TRIGGER on_write ON clicks; DROP FUNCTION on_write; DROP TABLE batches; DROP SEQUENCE tries"); err != nil {
			t.Error(err)
		}
	})
}

func (r *testRecorder) tries() int {
	r.t.Helper()
	return r.count("SELECT CASE WHEN is_called THEN last_value ELSE 0 END FROM tries")
}

func (r *testRecorder) batches() []int {
	r.t.Helper()
	rows, err := r.pool.Query(r.t.Context(), "SELECT clicks FROM batches ORDER BY id")
	if err != nil {
		r.t.Fatal(err)
	}
	sizes, err := pgx.CollectRows(rows, pgx.RowTo[int])
	if err != nil {
		r.t.Fatal(err)
	}
	return sizes
}

// blockWrites keeps the recorder waiting inside a write. Call the result to let
// it go on.
func (r *testRecorder) blockWrites() (release func()) {
	r.t.Helper()
	tx, err := r.pool.Begin(r.t.Context())
	if err != nil {
		r.t.Fatal(err)
	}
	if _, err := tx.Exec(r.t.Context(), "LOCK TABLE clicks IN ACCESS EXCLUSIVE MODE"); err != nil {
		r.t.Fatal(err)
	}
	release = sync.OnceFunc(func() { _ = tx.Rollback(context.Background()) })
	r.t.Cleanup(release)
	return release
}

func (r *testRecorder) untilBlocked() {
	r.t.Helper()
	r.until("a blocked write", func() bool {
		return r.count("SELECT count(*) FROM pg_locks WHERE relation = 'clicks'::regclass AND NOT granted") > 0
	})
}

func TestStoredClick(t *testing.T) {
	r := record(t, 2, never)
	at := time.Date(2026, 12, 22, 9, 30, 0, 123456000, time.UTC)
	r.Record(Visit{Time: at, LinkID: 2, Address: netip.MustParseAddr(privateAddress), BrowserName: privateBrowser,
		Referrer: privateReferrer, Country: "DE", Host: "links.example.com", QR: true})
	r.Record(Visit{Time: at.Add(time.Second), LinkID: 1, Address: netip.MustParseAddr(privateAddress), BrowserName: botName,
		Referrer: "https://old.example.net/x", Host: "old.example.net:443"})
	// Nothing that a visitor sends may make Postgres refuse a batch.
	r.Record(Visit{Time: at.Add(2 * time.Second), LinkID: 1, BrowserName: "Mozilla/5.0 (\x00\xff) \x00/1.0 \xff\xfe",
		Referrer: "https://\x00\xff.example.org/\x00", Country: "\x00\xff", Host: "\x00\xff"})
	r.stop(5 * time.Second)
	r.wantStored(3)

	rows, err := r.pool.Query(t.Context(), "SELECT * FROM clicks ORDER BY ts")
	if err != nil {
		t.Fatal(err)
	}
	got, err := pgx.CollectRows(rows, pgx.RowToStructByPos[sqlc.Click])
	if err != nil || len(got) != 3 {
		t.Fatalf("%d clicks, %v", len(got), err)
	}
	for i, want := range []sqlc.Click{
		{LinkID: 2, Ts: at, Country: "DE", Device: "desktop", Os: "Windows", Browser: "Chrome", ReferrerDomain: "news.example.org", IsQr: true},
		{LinkID: 1, Ts: at.Add(time.Second), IsBot: true},
		{LinkID: 1, Ts: at.Add(2 * time.Second)},
	} {
		c := got[i]
		if len(c.VisitorHash) != 16 || !c.ID.Valid || !c.Ts.Equal(want.Ts) {
			t.Errorf("click %d: %+v", i, c)
		}
		if c.LinkID != want.LinkID || c.Country != want.Country || c.Device != want.Device || c.Os != want.Os || c.Browser != want.Browser ||
			c.ReferrerDomain != want.ReferrerDomain || c.IsQr != want.IsQr || c.IsBot != want.IsBot {
			t.Errorf("click %d is stored as %+v, want %+v", i, c, want)
		}
	}
}

func TestHandOverCutsLongText(t *testing.T) {
	// Without its goroutine, the visit stays in the hand-over. The country is not
	// looked up while the visitor waits.
	lookUp := func(netip.Addr) string { t.Error("the country is looked up during the hand-over"); return "" }
	r := newRecorder(nil, "links.example.com", time.UTC, lookUp, slog.New(slog.DiscardHandler))
	long := strings.Repeat("a", 100_000)
	r.Record(Visit{BrowserName: long, Referrer: long, Country: long, Host: long})
	v := <-r.visits
	if len(v.BrowserName) != 512 || len(v.Referrer) != 512 || len(v.Country) != 512 || len(v.Host) != 512 {
		t.Errorf("browser name of %d bytes, referrer of %d, country of %d, host of %d, want 512",
			len(v.BrowserName), len(v.Referrer), len(v.Country), len(v.Host))
	}
}

func TestWritesAtFiveHundred(t *testing.T) {
	r := record(t, 1, never)
	r.record(499, visit(1))
	r.until("taking in", func() bool { return len(r.visits) == 0 })
	time.Sleep(50 * time.Millisecond)
	r.wantStored(0)
	r.record(1, visit(1))
	r.untilStored(500)
}

func TestWritesAfterTheInterval(t *testing.T) {
	const interval = 200 * time.Millisecond
	r := record(t, 1, interval)
	for n := 1; n <= 3; n++ {
		r.Record(visit(1))
		handedOver := time.Now()
		r.untilStored(n)
		if waited := time.Since(handedOver); waited > 10*interval {
			t.Errorf("click %d waited for %s", n, waited)
		}
	}
	bot := visit(1)
	bot.BrowserName = botName
	r.Record(bot)
	r.untilStored(4)
	if n := r.count("SELECT click_count FROM links"); n != 3 {
		t.Errorf("the total is %d, want 3 without the bot", n)
	}
}

func TestSameBatchTwice(t *testing.T) {
	r := record(t, 2, never)
	r.stop(time.Second) // from here on, the test does the worker's part
	for i := range 6 {
		v := visit(int64(i%2 + 1))
		if i == 5 {
			v.BrowserName = botName
		}
		r.takeIn(v)
	}
	for range 2 {
		if err := r.write(t.Context(), r.waiting); err != nil {
			t.Fatal(err)
		}
		r.wantStored(6)
	}
}

func TestFailedWriteIsTriedAgain(t *testing.T) {
	const interval = 200 * time.Millisecond
	for _, code := range []string{"40P01", "57P01", "53300", "XX000"} {
		t.Run(code, func(t *testing.T) {
			pool := withLinks(t, 3)
			failWrites(t, pool, 3, code)
			r := recordOn(t, pool, pool, interval)
			for i := range 30 {
				r.Record(visit(int64(i%3 + 1)))
			}
			r.untilStored(30)
			r.stop(time.Second)
			r.wantStored(30)
			failures := r.lines(failedMessage)
			if len(failures) != 3 || r.lostClicks() != 0 {
				t.Fatalf("%d failures and %d lost clicks in the log:\n%s", len(failures), r.lostClicks(), r.logs)
			}
			for i, f := range failures {
				if f.Code != code {
					t.Errorf("the log names the code %q", f.Code)
				}
				if i > 0 && f.Time.Sub(failures[i-1].Time) < interval {
					t.Errorf("try %d came after %s", i+1, f.Time.Sub(failures[i-1].Time))
				}
			}
		})
	}
}

func TestFailureWaitsForTheIntervalHoweverManyWait(t *testing.T) {
	pool := withLinks(t, 1)
	failWrites(t, pool, 1, "57P01")
	r := recordOn(t, pool, pool, never)
	r.record(1200, visit(1))
	r.until("taking in", func() bool { return len(r.visits) == 0 })
	time.Sleep(100 * time.Millisecond)
	if n := r.tries(); n != 1 {
		t.Errorf("%d tries before the interval passed, want 1", n)
	}
	r.stop(5 * time.Second)
	r.wantStored(1200)
	if got := r.batches(); !slices.Equal(got, []int{500, 500, 200}) {
		t.Errorf("batches of %v", got)
	}
}

func TestBacklogIsWrittenWithoutWaiting(t *testing.T) {
	pool := withLinks(t, 1)
	failWrites(t, pool, 0, "57P01")
	r := recordOn(t, pool, pool, never)
	release := r.blockWrites()
	r.record(500, visit(1))
	r.untilBlocked()
	r.record(900, visit(1)) // all of these stay in the hand-over
	release()
	r.untilStored(1000)
	time.Sleep(50 * time.Millisecond)
	if got := r.batches(); !slices.Equal(got, []int{500, 500}) {
		t.Errorf("batches of %v, and the other 400 clicks should wait", got)
	}
	r.record(100, visit(1))
	r.untilStored(1500)
}

func TestRefusedBatchIsDropped(t *testing.T) {
	for _, code := range []string{"22021", "23514"} {
		t.Run(code, func(t *testing.T) {
			pool := withLinks(t, 1)
			failWrites(t, pool, 1, code)
			r := recordOn(t, pool, pool, never)
			release := r.blockWrites()
			r.record(500, visit(1))
			r.untilBlocked()
			r.record(500, visit(1))
			release()
			// The next batch does not wait for the interval.
			r.untilStored(500)
			r.stop(time.Second)
			r.wantStored(500)
			if refused := r.lines(refusedMessage); len(refused) != 1 || refused[0].Code != code || r.lostClicks() != 500 {
				t.Errorf("%d lost clicks, log:\n%s", r.lostClicks(), r.logs)
			}
		})
	}
	t.Run("one bad click", func(t *testing.T) {
		r := record(t, 1, never)
		r.record(499, visit(1))
		r.record(1, visit(99)) // never existed
		r.record(300, visit(1))
		r.stop(5 * time.Second)
		r.wantStored(300)
		if refused := r.lines(refusedMessage); len(refused) != 1 || refused[0].Code != "23503" || r.lostClicks() != 500 {
			t.Errorf("%d lost clicks, log:\n%s", r.lostClicks(), r.logs)
		}
	})
}

// breakingConn loses the connection just after Postgres has committed.
type breakingConn struct {
	net.Conn
	breakOnce *atomic.Bool
	committed bool
}

func (c *breakingConn) Write(p []byte) (int, error) {
	c.committed = c.committed || bytes.Contains(p, []byte("commit"))
	return c.Conn.Write(p)
}

func (c *breakingConn) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	if err == nil && c.committed && c.breakOnce.CompareAndSwap(true, false) {
		return 0, io.ErrUnexpectedEOF
	}
	c.committed = false
	return n, err
}

func TestLostConnectionDuringCommit(t *testing.T) {
	pool := withLinks(t, 2)
	var breakOnce atomic.Bool
	breakOnce.Store(true)
	config := pool.Config()
	dial := config.ConnConfig.DialFunc
	config.ConnConfig.DialFunc = func(ctx context.Context, network, address string) (net.Conn, error) {
		conn, err := dial(ctx, network, address)
		return &breakingConn{Conn: conn, breakOnce: &breakOnce}, err
	}
	writes, err := pgxpool.NewWithConfig(t.Context(), config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(writes.Close)

	r := recordOn(t, pool, writes, 300*time.Millisecond)
	for i := range 10 {
		r.Record(visit(int64(i%2 + 1)))
	}
	r.until("a failure", func() bool { return len(r.lines(failedMessage)) == 1 })
	r.wantStored(10) // although Penny was told otherwise
	r.Record(visit(1))
	r.untilStored(11)
	r.stop(time.Second)
	r.wantStored(11)
	if r.lostClicks() != 0 {
		t.Errorf("%d lost clicks", r.lostClicks())
	}
}

func TestFullHandOver(t *testing.T) {
	r := record(t, 1, never)
	fill := func(extra int) {
		t.Helper()
		release := r.blockWrites()
		defer release()
		r.record(500, visit(1))
		r.untilBlocked()
		start := time.Now()
		for range handOverSize + extra {
			r.Record(visit(1))
		}
		if took := time.Since(start); took > time.Second {
			t.Errorf("handing over to a full recorder took %s", took)
		}
	}
	fill(7)
	r.untilStored(1500)
	r.until("a line in the log", func() bool { return len(r.lines(lostMessage)) == 1 })
	if got := r.lines(lostMessage)[0].Clicks; got != 7 {
		t.Errorf("the log says %d clicks, want 7", got)
	}

	fill(5) // within the same minute
	r.untilStored(3000)
	r.record(1, visit(1))
	time.Sleep(50 * time.Millisecond)
	if n := len(r.lines(lostMessage)); n != 1 {
		t.Errorf("%d lines within a minute", n)
	}
	r.clock.Add(61)
	r.record(1, visit(1))
	r.until("a second line", func() bool { return len(r.lines(lostMessage)) == 2 })
	if got := r.lines(lostMessage)[1].Clicks; got != 5 {
		t.Errorf("the log says %d clicks, want 5", got)
	}
}

func TestAtMostTenThousandWait(t *testing.T) {
	pool := withLinks(t, 1)
	failWrites(t, pool, 1, "57P01")
	r := recordOn(t, pool, pool, never)
	v := visit(1)
	v.BrowserName, v.Referrer = "", ""
	r.record(maxWaiting+25, v)
	r.stop(20 * time.Second)
	r.wantStored(maxWaiting)
	if r.lostClicks() != 25 {
		t.Errorf("%d lost clicks, want 25", r.lostClicks())
	}
	if sizes := r.batches(); slices.Max(sizes) > batchSize {
		t.Errorf("batches of %v", sizes)
	}
}

func TestStopWritesEverything(t *testing.T) {
	r := record(t, 3, never)
	for i := range 990 { // fits into the hand-over
		r.Record(visit(int64(i%3 + 1)))
	}
	r.stop(10 * time.Second)
	r.wantStored(990)
	if r.lostClicks() != 0 {
		t.Errorf("%d lost clicks", r.lostClicks())
	}
}

func TestStopTriesAgain(t *testing.T) {
	pool := withLinks(t, 1)
	failWrites(t, pool, 2, "57P01")
	r := recordOn(t, pool, pool, never)
	r.record(10, visit(1))
	start := time.Now()
	r.stop(10 * time.Second)
	r.wantStored(10)
	if took := time.Since(start); took < 2*time.Second || r.tries() != 3 {
		t.Errorf("%d tries in %s, want one a second", r.tries(), took)
	}
}

func TestStopGivesUp(t *testing.T) {
	for name, prepare := range map[string]func(r *testRecorder){
		"failing":  func(r *testRecorder) { failWrites(t, r.pool, 1000, "57P01") },
		"blocked":  func(r *testRecorder) { r.blockWrites() },
		"unneeded": nil,
	} {
		t.Run(name, func(t *testing.T) {
			r := record(t, 1, never)
			want := 0
			if prepare != nil {
				r.t = t
				prepare(r)
				want = 700
			}
			r.record(want, visit(1))
			start := time.Now()
			r.stop(300 * time.Millisecond)
			if took := time.Since(start); took > 2*time.Second {
				t.Errorf("stopping took %s", took)
			}
			lines := r.lines(lostMessage)
			if want > 0 && (len(lines) != 1 || lines[0].Clicks != want) || want == 0 && len(lines) != 0 {
				t.Errorf("want %d lost clicks in one line, log:\n%s", want, r.logs)
			}
			// A handler that is still running can hand over a click. It is lost.
			for range 2 * handOverSize {
				r.Record(visit(1))
			}
			if got := r.lostClicks(); got != want+2*handOverSize {
				t.Errorf("%d lost clicks after the stop, want %d", got, want+2*handOverSize)
			}
			r.stop(time.Second) // stopping twice is harmless
		})
	}
}

func TestRecordingWhileStopping(t *testing.T) {
	for range 10 {
		r := record(t, 1, time.Millisecond)
		const each, handlers = 300, 8
		r.record(200, visit(1))
		var wg sync.WaitGroup
		begun := make(chan struct{}, handlers)
		for range handlers {
			wg.Go(func() {
				for i := range each {
					r.Record(visit(1))
					if i == 20 {
						begun <- struct{}{}
					}
				}
			})
		}
		<-begun
		r.stop(10 * time.Second)
		wg.Wait()
		// Every click is either stored or counted as lost.
		stored, lost := r.stored(), r.lostClicks()
		if stored+lost != 200+each*handlers || stored < 220 {
			t.Errorf("%d clicks stored and %d lost, of %d", stored, lost, 200+each*handlers)
		}
		r.wantStored(stored)
	}
}

func TestClickOnADeletedLink(t *testing.T) {
	r := record(t, 1, never)
	r.Record(visit(1))
	exec(t, r.pool, "UPDATE links SET deleted_at = now()")
	r.stop(5 * time.Second)
	r.wantStored(1)
	if logs := r.logs.String(); logs != "" {
		t.Errorf("log:\n%s", logs)
	}
}

// Reading a browser name is the work of other people's code. If it ever fails,
// one click is lost, and not Penny.
func TestUnreadableClick(t *testing.T) {
	r := record(t, 1, never)
	r.stop(time.Second)
	r.marker.zone = nil // makes reading the time panic
	r.takeIn(visit(1))
	if r.lostClicks() != 1 || len(r.waiting) != 0 {
		t.Errorf("%d lost and %d waiting clicks", r.lostClicks(), len(r.waiting))
	}
}

func TestRemovalBesideBatches(t *testing.T) {
	pool := dbtest.Pool(t)
	exec(t, pool, "INSERT INTO users (email, name, role, password_hash) VALUES ('admin@example.com', 'Admin', 'admin', 'x')")
	service := users.NewService(pool)
	admin := users.User{ID: 1, Role: users.RoleAdmin}
	r := recordOn(t, pool, pool, time.Millisecond)
	const each = 2000 // many, so that locking them takes a while
	for round := range 10 {
		var leaver int64
		if err := pool.QueryRow(t.Context(), `INSERT INTO users (email, name, role, password_hash)
			VALUES ('leaver@example.com', 'Leaver', 'admin', 'x') RETURNING id`).Scan(&leaver); err != nil {
			t.Fatal(err)
		}
		// The one who leaves owns every second link and holds the others. The
		// links lie in the table in a random order.
		first := int64(round*each + 1)
		exec(t, pool, `INSERT INTO links (id, user_id, slug, destination, held_by, held_at, disabled_at) OVERRIDING SYSTEM VALUE
			SELECT n, CASE WHEN owned THEN $1::bigint ELSE 1 END, 'link-' || n, 'https://example.com',
				CASE WHEN NOT owned THEN $1::bigint END, CASE WHEN NOT owned THEN now() END, CASE WHEN NOT owned THEN now() END
			FROM (SELECT n, n % 2 = 0 AS owned FROM generate_series($2::bigint, $3::bigint) n) numbers ORDER BY random()`,
			leaver, first, first+each-1)

		send := func() {
			v := visit(first + rand.Int64N(each))
			v.BrowserName, v.Referrer = "", ""
			r.record(1, v)
		}
		written := r.stored()
		for range 2 * batchSize {
			send()
		}
		r.until("a batch on the new links", func() bool { return r.stored() > written })
		removed := make(chan error, 1)
		go func() { removed <- service.RemoveUser(t.Context(), admin, leaver) }()
		for running := true; running; send() {
			select {
			case err := <-removed:
				if err != nil {
					t.Fatalf("round %d: %v", round, err)
				}
				running = false
			default:
			}
		}
	}
	r.stop(10 * time.Second)
	if failures := r.lines(failedMessage); len(failures) != 0 {
		t.Errorf("batches failed:\n%s", r.logs)
	}
	r.wantStored(r.stored())
	if n := r.count("SELECT count(*) FROM links WHERE user_id <> 1 OR held_by IS NOT NULL"); n != 0 {
		t.Errorf("%d links were not moved", n)
	}
}

// A batch locks its links in the order of their IDs before it writes anything,
// whatever the order of the clicks.
func TestBatchLocksLinksInOrder(t *testing.T) {
	const links = 40
	r := record(t, links, never)
	tx, err := r.pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := tx.Exec(t.Context(), "SELECT id FROM links WHERE id = $1 FOR NO KEY UPDATE", links/2); err != nil {
		t.Fatal(err)
	}
	for i := range batchSize {
		r.Record(visit(int64(links - i%links)))
	}
	r.until("waiting for a link", func() bool {
		return r.count(`SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`) > 0
	})
	if r.count("SELECT count(*) FROM pg_locks WHERE relation = 'clicks'::regclass AND mode = 'RowExclusiveLock'") != 0 {
		t.Error("the batch started writing before it had locked its links")
	}
	const free = `SELECT count(*) FROM (SELECT 1 FROM links WHERE id BETWEEN $1 AND $2 FOR NO KEY UPDATE SKIP LOCKED) free`
	if n := r.count(free, 1, links/2-1); n != 0 {
		t.Errorf("%d links before the one it waits for are not locked", n)
	}
	if n := r.count(free, links/2+1, links); n != links/2 {
		t.Errorf("%d links after the one it waits for are free, want %d", n, links/2)
	}
	if err := tx.Rollback(t.Context()); err != nil {
		t.Fatal(err)
	}
	r.untilStored(batchSize)
}

func TestErrorCodes(t *testing.T) {
	if got := errorCode(errors.New("quoted")); got != "none" {
		t.Errorf("got %q", got)
	}
}
