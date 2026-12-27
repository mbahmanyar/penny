// Command loadtest measures how fast a Penny sends visitors on, and whether it
// counts their clicks. It is not part of Penny. loadtest/run.sh runs it against
// an installation of its own:
//
//	loadtest fill                   fill the empty database
//	loadtest measure                send LOAD_SECONDS of load and report
//	loadtest stop <passed|failed>   send the load while Penny is stopped and
//	                                started, report, and give the result
//
// It exits with 1 if a target was missed.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/http/httptrace"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	// pennyAddress is Penny on the network of the load test.
	pennyAddress = "http://app:8080"

	linkCount  = 10_000
	clickCount = 1_000_000

	perSecond   = 100
	interval    = time.Second / perSecond
	stopSeconds = 20
	// stopAfter is when run.sh stops Penny at the earliest, from the first request.
	stopAfter = 10 * time.Second
	// A shorter measurement does not count for the release.
	releaseSeconds = 600

	onTimeWithin = 10 * time.Millisecond
	timeTarget   = 20 * time.Millisecond
	// answerWait is how long a request waits before it counts as not answered.
	answerWait = 10 * time.Second
	// clickWait is the longest wait for the clicks to be written.
	clickWait = 30 * time.Second
	// settled is longer than Penny takes from one write of clicks to the next,
	// so a number that stayed the same this long is the last one.
	settled = 7 * time.Second
)

// browsers are the names of real browsers, none of which Penny takes for a bot.
var browsers = []string{
	"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.0.0 Safari/537.36",
	"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.0.0 Safari/537.36 Edg/140.0.0.0",
	"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.5 Safari/605.1.15",
	"Mozilla/5.0 (X11; Linux x86_64; rv:143.0) Gecko/20100101 Firefox/143.0",
	"Mozilla/5.0 (Linux; Android 10; K) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.0.0 Mobile Safari/537.36",
	"Mozilla/5.0 (iPhone; CPU iPhone OS 18_6 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.6 Mobile/15E148 Safari/604.1",
	"Mozilla/5.0 (iPad; CPU OS 18_6 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.6 Mobile/15E148 Safari/604.1",
}

// timings are the times within which shares of the requests were answered.
type timings struct{ p50, p95, p99, max time.Duration }

// summarize returns the percentiles of the times that the requests took.
func summarize(times []time.Duration) timings {
	if len(times) == 0 {
		return timings{}
	}
	sorted := slices.Sorted(slices.Values(times))
	// The nearest rank: the shortest time that p percent of all did not exceed.
	at := func(p int) time.Duration { return sorted[(p*len(sorted)+99)/100-1] }
	return timings{at(50), at(95), at(99), at(100)}
}

// measurement is what the first load showed.
type measurement struct {
	seconds, requests, onTime, failures int
	rate                                float64
	times                               timings
	firstFailure                        string
	// expected are the clicks of the right answers, recorded the clicks that
	// were stored, and counted how much click_count grew.
	expected, recorded, counted int64
}

// report returns the lines that show the measurement, and one for each target
// that it missed.
func (m measurement) report() (lines, misses []string) {
	lines = []string{
		line("rate", "%.1f per second (%d requests in %d s)", m.rate, m.requests, m.seconds),
		line("times", "p50 %s   p95 %s   p99 %s   max %s",
			millis(m.times.p50), millis(m.times.p95), millis(m.times.p99), millis(m.times.max)),
		line("failures", "%d", m.failures),
		line("clicks", "%d expected, %d recorded", m.expected, m.recorded),
	}
	miss := func(text string, args ...any) { misses = append(misses, line("missed", text, args...)) }
	if m.onTime*100 < m.requests*99 {
		miss("rate: the computer was too busy, only %d of %d requests started within %s of their time (at least 99.0%%)",
			m.onTime, m.requests, onTimeWithin)
	}
	if m.times.p95 >= timeTarget {
		miss("time: p95 was %s (under %d ms)", millis(m.times.p95), timeTarget.Milliseconds())
	}
	if m.failures > 0 {
		miss("failures: %d of %d requests did not get a 302 to the right destination, the first: %s",
			m.failures, m.requests, m.firstFailure)
	}
	if m.recorded*1000 < m.expected*999 || m.recorded > m.expected {
		miss("clicks: %d recorded of %d expected (at least 99.9%%, and never more)", m.recorded, m.expected)
	}
	if m.counted != m.recorded {
		miss("click_count: the links' totals grew by %d, not by the %d clicks recorded", m.counted, m.recorded)
	}
	return lines, misses
}

// stopping is what the load showed during which Penny was stopped and started.
// answered are the right answers, and early and last those of them that came
// before the stop and to the requests of the last second. wrong are the other
// answers.
type stopping struct {
	answered, early, last int64
	wrong, unanswered     int64
	firstWrong            string
	// resent is how often a request was sent once more, because its connection
	// broke. Penny may have counted it each time.
	resent   int64
	recorded int64
}

// sortStop counts what became of each request, in the order that they were sent.
func sortStop(answers []answer) (s stopping) {
	for i, a := range answers {
		s.resent += int64(max(a.sends-1, 0))
		switch {
		case a.problem == "":
			s.answered++
			if time.Duration(i)*interval+a.took < stopAfter {
				s.early++
			}
			if i >= len(answers)-perSecond {
				s.last++
			}
		case a.answered:
			s.wrong++
			if s.firstWrong == "" {
				s.firstWrong = a.problem
			}
		default:
			s.unanswered++
		}
	}
	return s
}

func (s stopping) report() (lines, misses []string) {
	lines = []string{line("stop", "%d answered, %d recorded, %d not answered, %d wrong answers, %d sent again",
		s.answered, s.recorded, s.unanswered, s.wrong, s.resent)}
	miss := func(text string, args ...any) { misses = append(misses, line("missed", text, args...)) }
	if most := s.answered + s.unanswered + s.resent; s.recorded < s.answered || s.recorded > most {
		miss("stop: %d recorded, but %d to %d expected", s.recorded, s.answered, most)
	}
	if s.wrong > 0 {
		miss("stop answers: %d were not a 302 to the right destination, the first: %s", s.wrong, s.firstWrong)
	}
	if s.early == 0 {
		miss("before the stop: no request was answered rightly")
	}
	if s.last < perSecond {
		miss("after the start: only %d of the last %d requests were answered rightly", s.last, perSecond)
	}
	return lines, misses
}

// result returns the last line of the test.
func result(seconds int, passed bool) string {
	verdict := "FAILED"
	if passed {
		verdict = "PASSED"
	}
	if seconds < releaseSeconds {
		verdict += fmt.Sprintf(", but does not count for the release: the measurement took %d s, under %d s", seconds, releaseSeconds)
	}
	return line("result", "%s", verdict)
}

func line(name, text string, args ...any) string {
	return fmt.Sprintf("%-12s", name) + fmt.Sprintf(text, args...)
}

func millis(d time.Duration) string {
	return fmt.Sprintf("%.1f ms", float64(d)/float64(time.Millisecond))
}

func main() {
	passed, err := run(context.Background(), os.Args[1:], os.Getenv)
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "loadtest:", err)
	}
	if !passed || err != nil {
		os.Exit(1)
	}
}

// run does one step of the load test and reports whether its targets were met.
func run(ctx context.Context, args []string, getenv func(string) string) (bool, error) {
	command := strings.Join(args, " ")
	if !slices.Contains([]string{"fill", "measure", "stop passed", "stop failed"}, command) {
		return false, errors.New("usage: loadtest fill | measure | stop <passed|failed>")
	}
	seconds, err := loadSeconds(getenv("LOAD_SECONDS"))
	if err != nil {
		return false, err
	}
	pool, err := pgxpool.New(ctx, getenv("DATABASE_URL"))
	if err != nil {
		return false, fmt.Errorf("connect to the database: %w", err)
	}
	defer pool.Close()

	switch command {
	case "fill":
		return true, fill(ctx, pool)
	case "measure":
		return measure(ctx, pool, seconds)
	default:
		passed, err := measureStop(ctx, pool)
		fmt.Println(result(seconds, passed && err == nil && command == "stop passed"))
		return passed && command == "stop passed", err
	}
}

// loadSeconds reads LOAD_SECONDS, the length of the measurement.
func loadSeconds(value string) (int, error) {
	if value == "" {
		return releaseSeconds, nil
	}
	seconds, err := strconv.Atoi(value)
	if err != nil || seconds < 1 {
		return 0, errors.New("LOAD_SECONDS must be a whole number of seconds from 1 up")
	}
	return seconds, nil
}

// progress says what is going on. It goes to standard error, apart from the
// figures.
func progress(text string, args ...any) {
	_, _ = fmt.Fprintf(os.Stderr, text+"\n", args...)
}

// fill adds one user, the links and their earlier clicks. It refuses a database
// that someone uses.
func fill(ctx context.Context, pool *pgxpool.Pool) error {
	progress("filling the database with %d links and %d clicks", linkCount, clickCount)
	added, err := pool.Exec(ctx, `INSERT INTO users (email, name, role)
		SELECT 'load@example.com', 'Load test', 'admin' WHERE NOT EXISTS (SELECT FROM users)`)
	if err != nil {
		return fmt.Errorf("add the user: %w", err)
	}
	if added.RowsAffected() != 1 {
		return errors.New("this database already has users: the load test only fills an installation of its own")
	}
	for _, statement := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO links (user_id, slug, destination, title, created_at)
			SELECT u.id, 'load-' || n, 'https://www.example.com/load/' || n, 'Load test ' || n, now() - interval '91 days'
			FROM users u, generate_series(1, $1::int) n`, []any{linkCount}},
		// Spread over the last 90 days, with every breakdown in use. Every
		// twentieth is a bot's, which click_count leaves out.
		{`INSERT INTO clicks (id, link_id, ts, country, device, os, browser, referrer_domain, is_qr, is_bot, visitor_hash)
			SELECT gen_random_uuid(), l.id, now() - random() * interval '90 days',
				(ARRAY['DE', 'GB', 'US', 'FR', ''])[1 + n % 5],
				(ARRAY['mobile', 'desktop', 'tablet'])[1 + n % 3],
				(ARRAY['Android', 'Windows', 'iOS'])[1 + n % 3],
				(ARRAY['Chrome', 'Safari', 'Firefox', 'Edge'])[1 + n % 4],
				(ARRAY['', 'www.example.com', 'news.example.org'])[1 + n % 3],
				n % 7 = 0, n % 20 = 0, decode(md5((n / 3)::text), 'hex')
			FROM generate_series(1, $2::int) n
			JOIN links l ON l.slug = 'load-' || (1 + n % $1::int)`, []any{linkCount, clickCount}},
		{`UPDATE links l SET click_count = c.clicks
			FROM (SELECT link_id, count(*) AS clicks FROM clicks WHERE NOT is_bot GROUP BY link_id) c
			WHERE l.id = c.link_id`, nil},
		// What Postgres would otherwise do by itself during the measurement, as
		// a consequence of adding everything at once.
		{`VACUUM ANALYZE`, nil},
		{`CHECKPOINT`, nil},
	} {
		if _, err := pool.Exec(ctx, statement.sql, statement.args...); err != nil {
			return fmt.Errorf("fill the database: %w", err)
		}
	}
	return nil
}

// tally is how many clicks are stored, and what the links' totals add up to.
type tally struct{ recorded, counted int64 }

func count(ctx context.Context, pool *pgxpool.Pool) (t tally, err error) {
	err = pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM clicks), (SELECT sum(click_count)::bigint FROM links)`).
		Scan(&t.recorded, &t.counted)
	if err != nil {
		return t, fmt.Errorf("count the clicks: %w", err)
	}
	return t, nil
}

// awaitClicks waits until the expected clicks are written and no more follow,
// for at most clickWait, and returns how much the tally grew.
func awaitClicks(ctx context.Context, pool *pgxpool.Pool, before tally, expected int64) (tally, error) {
	start := time.Now()
	var last tally
	changed := start
	for {
		now, err := count(ctx, pool)
		if err != nil {
			return tally{}, err
		}
		grown := tally{now.recorded - before.recorded, now.counted - before.counted}
		if grown != last {
			last, changed = grown, time.Now()
		}
		if grown.recorded >= expected && time.Since(changed) >= settled || time.Since(start) >= clickWait {
			return grown, nil
		}
		time.Sleep(time.Second)
	}
}

// answer is what became of one request.
type answer struct {
	late time.Duration // from the planned start to the actual one
	took time.Duration // from the planned start to the whole answer
	// problem is empty for a 302 to the right destination.
	problem string
	// answered says that an answer came, right or wrong.
	answered bool
	// sends is how often the request was sent. Go's client does it again by
	// itself when a connection that was used before breaks without an answer.
	sends int
}

// failure is what was wrong while nothing should break, or empty.
func (a answer) failure() string {
	if a.problem == "" && a.sends > 1 {
		return "the connection broke, and the request was sent again"
	}
	return a.problem
}

// send starts perSecond requests each second on a fixed schedule, whether or not
// earlier ones were answered, and returns what became of each.
func send(ctx context.Context, seconds int) []answer {
	client := &http.Client{
		Timeout: answerWait,
		// Connections are used again, as many as are busy at one time.
		// Penny closes unused ones after a minute, so this side does it earlier:
		// otherwise a request could be sent at that same moment.
		Transport:     &http.Transport{MaxIdleConnsPerHost: 100, IdleConnTimeout: 30 * time.Second},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	defer client.CloseIdleConnections()
	answers := make([]answer, seconds*perSecond)
	var wg sync.WaitGroup
	start := time.Now()
	for i := range answers {
		planned := start.Add(time.Duration(i) * interval)
		time.Sleep(time.Until(planned))
		wg.Go(func() { answers[i] = visit(ctx, client, planned) })
	}
	wg.Wait()
	return answers
}

// visit opens one of the links, chosen at random, as some visitor. The time
// counts from when the request was planned, so that a pause in Penny or here
// cannot hide itself.
func visit(ctx context.Context, client *http.Client, planned time.Time) answer {
	late := time.Since(planned)
	a := follow(ctx, client, pennyAddress, 1+rand.IntN(linkCount)) //nolint:gosec // a spread of load, nothing secret
	a.late, a.took = late, time.Since(planned)
	return a
}

// follow opens link n of the Penny at an address.
func follow(ctx context.Context, client *http.Client, address string, n int) (a answer) {
	var sends atomic.Int64
	defer func() { a.sends = int(sends.Load()) }()
	ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{WroteRequest: func(info httptrace.WroteRequestInfo) {
		if info.Err == nil { // otherwise Penny did not get the whole request
			sends.Add(1)
		}
	}})
	slug := "load-" + strconv.Itoa(n)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address+"/"+slug, nil)
	if err != nil {
		return answer{problem: err.Error()}
	}
	req.Header.Set("User-Agent", browsers[rand.IntN(len(browsers))]) //nolint:gosec // as above
	req.Header.Set("X-Forwarded-For", visitorAddress())
	res, err := client.Do(req)
	if err != nil {
		return answer{problem: err.Error()}
	}
	defer func() { _ = res.Body.Close() }()
	// The connection can only be used again once the answer is read.
	_, err = io.Copy(io.Discard, res.Body)
	switch {
	case res.StatusCode != http.StatusFound:
		return answer{answered: true, problem: "status " + strconv.Itoa(res.StatusCode)}
	case res.Header.Get("Location") != "https://www.example.com/load/"+strconv.Itoa(n):
		return answer{answered: true, problem: "another destination than the link's"}
	case err != nil:
		return answer{problem: err.Error()}
	}
	return answer{answered: true}
}

// visitorAddress returns an address from the ranges for documentation:
// 192.0.2.0/24, 198.51.100.0/24, 203.0.113.0/24 and 2001:db8::/32.
func visitorAddress() string {
	ranges := []string{"192.0.2.", "198.51.100.", "203.0.113."}
	i := rand.IntN(len(ranges) + 1) //nolint:gosec // as above
	if i == len(ranges) {
		return fmt.Sprintf("2001:db8:%x:%x::1", rand.IntN(1<<16), rand.IntN(1<<16)) //nolint:gosec // as above
	}
	return ranges[i] + strconv.Itoa(1+rand.IntN(254)) //nolint:gosec // as above
}

// measure sends the load, waits for the clicks and prints what became of both.
func measure(ctx context.Context, pool *pgxpool.Pool, seconds int) (bool, error) {
	before, err := count(ctx, pool)
	if err != nil {
		return false, err
	}
	progress("measuring for %d s", seconds)
	answers := send(ctx, seconds)

	m := measurement{seconds: seconds, requests: len(answers)}
	times := make([]time.Duration, len(answers))
	var lastStart time.Duration
	for i, a := range answers {
		times[i] = a.took
		lastStart = max(lastStart, time.Duration(i)*interval+a.late)
		if a.late <= onTimeWithin {
			m.onTime++
		}
		failure := a.failure()
		if failure == "" {
			m.expected++
			continue
		}
		m.failures++
		if m.firstFailure == "" {
			m.firstFailure = failure
		}
	}
	m.rate = float64(m.requests) / (lastStart + interval).Seconds()
	m.times = summarize(times)

	progress("waiting for the clicks to be written")
	grown, err := awaitClicks(ctx, pool, before, m.expected)
	if err != nil {
		return false, err
	}
	m.recorded, m.counted = grown.recorded, grown.counted
	lines, misses := m.report()
	printLines(lines, misses)
	return len(misses) == 0, nil
}

// measureStop sends the load while the script stops and starts Penny, and
// compares the clicks.
func measureStop(ctx context.Context, pool *pgxpool.Pool) (bool, error) {
	before, err := count(ctx, pool)
	if err != nil {
		return false, err
	}
	// run.sh waits for these first words before it stops Penny.
	progress("stop phase: sending for %d s", stopSeconds)
	s := sortStop(send(ctx, stopSeconds))
	grown, err := awaitClicks(ctx, pool, before, s.answered)
	if err != nil {
		return false, err
	}
	s.recorded = grown.recorded
	lines, misses := s.report()
	printLines(lines, misses)
	return len(misses) == 0, nil
}

func printLines(lines, misses []string) {
	for _, l := range append(lines, misses...) {
		fmt.Println(l)
	}
}
