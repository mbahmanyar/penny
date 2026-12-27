package analytics

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"penny/internal/links"
)

// startOn is start with n database connections. The returned pool is another one,
// for the test itself.
func startOn(t *testing.T, connections int32) (*Service, *pgxpool.Pool) {
	t.Helper()
	pool := start(t, 1, tuesday, time.UTC).pool
	config := pool.Config()
	config.MaxConns = connections
	few, err := pgxpool.NewWithConfig(t.Context(), config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(few.Close)
	return serviceOn(few, tuesday, time.UTC), pool
}

// blockReads keeps everything that reads clicks waiting. Call the result to let
// it go on.
func blockReads(t *testing.T, pool *pgxpool.Pool) (release func()) {
	t.Helper()
	tx, err := pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	release = sync.OnceFunc(func() { _ = tx.Rollback(context.Background()) })
	t.Cleanup(release)
	if _, err := tx.Exec(t.Context(), "LOCK TABLE clicks IN ACCESS EXCLUSIVE MODE"); err != nil {
		t.Fatal(err)
	}
	return release
}

// reading is how many reads are inside a blocked query.
func reading(t *testing.T, pool *pgxpool.Pool) (n int) {
	t.Helper()
	if err := pool.QueryRow(t.Context(),
		"SELECT count(*) FROM pg_locks WHERE relation = 'clicks'::regclass AND NOT granted").Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// untilReading waits until at least n reads are inside a blocked query.
func untilReading(t *testing.T, pool *pgxpool.Pool, n int) {
	t.Helper()
	for deadline := time.Now().Add(20 * time.Second); reading(t, pool) < n; time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("no %d reads are inside a query", n)
		}
	}
}

// ways are all the ways to read clicks.
var ways = map[string]func(context.Context, *Service) error{
	"link": func(ctx context.Context, s *Service) error {
		_, err := s.OfLink(ctx, ali, 1, Range{})
		return err
	},
	"overview": func(ctx context.Context, s *Service) error {
		_, err := s.Overview(ctx, ali, links.Filter{}, Range{})
		return err
	},
	"file of a link": func(ctx context.Context, s *Service) error {
		_, err := s.LinkFile(ctx, ali, 1, Range{}, short)
		return err
	},
	"file of the overview": func(ctx context.Context, s *Service) error {
		_, err := s.OverviewFile(ctx, ali, links.Filter{}, Range{}, short)
		return err
	},
}

// readAll starts every way n times, and returns where the results arrive.
func readAll(ctx context.Context, s *Service, n int) (results chan error, count int) {
	results = make(chan error, n*len(ways))
	for range n {
		for _, read := range ways {
			go func() { results <- read(ctx, s) }()
		}
	}
	return results, cap(results)
}

func TestFiguresLeaveConnectionsFree(t *testing.T) {
	s, pool := startOn(t, 4)
	release := blockReads(t, pool)
	results, count := readAll(t.Context(), s, 3)
	untilReading(t, pool, 2)

	// What else needs the database finds connections, however many wait for figures.
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	for i := range 2 {
		conn, err := s.pool.Acquire(ctx)
		if err != nil {
			t.Fatalf("connection %d of 2 for something else: %v", i+1, err)
		}
		defer conn.Release()
	}
	if n := reading(t, pool); n != 2 {
		t.Errorf("%d reads at one time, want 2", n)
	}

	release()
	wantAll(t, "after their turn", results, count, nil)
	wantFree(t, s)
}

// wantAll takes in the results of n reads.
func wantAll(t *testing.T, what string, results chan error, n int, want error) {
	t.Helper()
	for range n {
		if err := <-results; !errors.Is(err, want) {
			t.Errorf("%s: got %v, want %v", what, err, want)
		}
	}
}

// wantFree checks that no place is taken once every read has returned.
func wantFree(t *testing.T, s *Service) {
	t.Helper()
	if n := len(s.places); n != 0 {
		t.Errorf("%d places are still taken", n)
	}
}

func TestLeavingWhileFiguresAreRead(t *testing.T) {
	s, pool := startOn(t, 4)
	for _, who := range []string{"those who wait", "those who read"} {
		release := blockReads(t, pool)
		reads, stopReading := context.WithCancel(t.Context())
		defer stopReading()
		readers := make(chan error, 2)
		for range 2 {
			go func() { readers <- ways["overview"](reads, s) }()
		}
		untilReading(t, pool, 2)

		waits, stopWaiting := context.WithCancel(t.Context())
		defer stopWaiting()
		waiting, count := readAll(waits, s, 3)
		if who == "those who read" {
			stopReading()
			wantAll(t, who, readers, 2, context.Canceled)
			// Two others take their places.
			untilReading(t, pool, 2)
			release()
			wantAll(t, "those who came after", waiting, count, nil)
		} else {
			stopWaiting()
			wantAll(t, who, waiting, count, context.Canceled)
			if n := len(s.places); n != 2 {
				t.Errorf("%d places are taken after others left, want 2", n)
			}
			release()
			wantAll(t, "those who read on", readers, 2, nil)
		}
		wantFree(t, s)
	}
}

// The connection of a cancelled query is in use until Postgres has stopped it. A
// place that was free before that would let others take up more connections.
func TestLeavingFreesTheConnectionBeforeThePlace(t *testing.T) {
	s, pool := startOn(t, 4)
	release := blockReads(t, pool)
	for range 20 {
		ctx, leave := context.WithCancel(t.Context())
		results, count := make(chan error, 2), 2
		for range count {
			go func() { results <- ways["overview"](ctx, s) }()
		}
		untilReading(t, pool, 2)
		leave()
		wantAll(t, "those who left", results, count, context.Canceled)
		if n := reading(t, pool); n != 0 {
			t.Fatalf("%d queries still run for those who left", n)
		}
	}
	release()
	wantFree(t, s)
}

func TestFiguresDoNotWaitForever(t *testing.T) {
	s, pool := startOn(t, 4)
	if s.wait != turnWait {
		t.Errorf("figures wait for %s, want %s", s.wait, turnWait)
	}
	release := blockReads(t, pool)
	first := make(chan error, 2)
	for range 2 {
		go func() { first <- ways["overview"](t.Context(), s) }()
	}
	untilReading(t, pool, 2)

	late := *s // shares the places
	late.wait = 50 * time.Millisecond
	results, count := readAll(t.Context(), &late, 2)
	wantAll(t, "too late", results, count, ErrBusy)

	release()
	wantAll(t, "first", first, 2, nil)
	wantFree(t, s)
	results, count = readAll(t.Context(), s, 1)
	wantAll(t, "afterwards", results, count, nil)
}

func TestPlaces(t *testing.T) {
	for connections, want := range map[int32]int32{1: 1, 2: 1, 3: 1, 4: 2, 5: 2, 6: 3, 7: 3, 16: 8} {
		if got := placesIn(connections); got != want {
			t.Errorf("%d connections: %d places, want %d", connections, got, want)
		}
	}
	// With the fewest connections, everyone still gets their turn.
	for _, connections := range []int32{1, 2, 3} {
		s, _ := startOn(t, connections)
		results, count := readAll(t.Context(), s, 3)
		wantAll(t, "few connections", results, count, nil)
		wantFree(t, s)
	}
}
