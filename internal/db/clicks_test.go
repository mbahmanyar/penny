package db_test

import (
	"context"
	"crypto/rand"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"penny/internal/db/dbtest"
	"penny/internal/db/sqlc"
)

// withLinks returns a database with one user and links 1 to n.
func withLinks(t *testing.T, n int) *pgxpool.Pool {
	t.Helper()
	pool := dbtest.Pool(t)
	if _, err := pool.Exec(t.Context(), "INSERT INTO users (email, name, role) VALUES ('a@example.com', 'A', 'user')"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(t.Context(), `INSERT INTO links (user_id, slug, destination)
		SELECT 1, 'link-' || n, 'https://example.com' FROM generate_series(1, $1::int) n`, n); err != nil {
		t.Fatal(err)
	}
	return pool
}

// addClick adds one click with an ID of its own to a batch.
func addClick(batch *sqlc.AddClicksParams, link int64, bot bool) {
	id := pgtype.UUID{Valid: true}
	_, _ = rand.Read(id.Bytes[:]) // never fails
	batch.Ids = append(batch.Ids, id)
	batch.LinkIds = append(batch.LinkIds, link)
	batch.Times = append(batch.Times, time.Date(2026, 12, 22, 9, 30, 0, len(batch.Ids)*1000, time.UTC))
	batch.Countries = append(batch.Countries, "DE")
	batch.Devices = append(batch.Devices, "mobile")
	batch.Systems = append(batch.Systems, "Android")
	batch.Browsers = append(batch.Browsers, "Chrome")
	batch.ReferrerDomains = append(batch.ReferrerDomains, "example.org")
	batch.AreQr = append(batch.AreQr, !bot)
	batch.AreBots = append(batch.AreBots, bot)
	batch.VisitorHashes = append(batch.VisitorHashes, id.Bytes[:])
}

func write(ctx context.Context, pool *pgxpool.Pool, batch sqlc.AddClicksParams) error {
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		q := sqlc.New(tx)
		if err := q.LockLinks(ctx, batch.LinkIds); err != nil {
			return err
		}
		return q.AddClicks(ctx, batch)
	})
}

// wantClicks checks the total of each link, from link 1 on, and that it equals
// the stored clicks that are not bots.
func wantClicks(t *testing.T, pool *pgxpool.Pool, what string, stored int, totals ...int64) {
	t.Helper()
	rows, err := pool.Query(t.Context(), `SELECT l.click_count, count(c.id) FILTER (WHERE NOT c.is_bot)
		FROM links l LEFT JOIN clicks c ON c.link_id = l.id GROUP BY l.id ORDER BY l.id`)
	if err != nil {
		t.Fatal(err)
	}
	type pair struct{ Total, Stored int64 }
	got, err := pgx.CollectRows(rows, pgx.RowToStructByPos[pair])
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(totals) {
		t.Fatalf("%s: %d links, want %d", what, len(got), len(totals))
	}
	for i, want := range totals {
		if got[i].Total != want || got[i].Stored != want {
			t.Errorf("%s: link %d has a total of %d and %d clicks, want %d", what, i+1, got[i].Total, got[i].Stored, want)
		}
	}
	var n int
	if err := pool.QueryRow(t.Context(), "SELECT count(*) FROM clicks").Scan(&n); err != nil || n != stored {
		t.Errorf("%s: %d clicks with bots, want %d, %v", what, n, stored, err)
	}
}

func TestAddClicks(t *testing.T) {
	pool := withLinks(t, 4)
	if _, err := pool.Exec(t.Context(), "UPDATE links SET deleted_at = now() WHERE id = 2"); err != nil {
		t.Fatal(err)
	}
	var batch sqlc.AddClicksParams
	for _, link := range []int64{3, 1, 3, 2, 3} { // link 2 was deleted after the visit
		addClick(&batch, link, false)
	}
	addClick(&batch, 3, true)
	addClick(&batch, 4, true) // only a bot
	for _, what := range []string{"first write", "same batch again"} {
		if err := write(t.Context(), pool, batch); err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		wantClicks(t, pool, what, 7, 1, 1, 3, 0)
	}

	// A batch with some old and some new clicks counts only the new ones.
	addClick(&batch, 1, false)
	addClick(&batch, 4, false)
	addClick(&batch, 4, true)
	if err := write(t.Context(), pool, batch); err != nil {
		t.Fatal(err)
	}
	wantClicks(t, pool, "partly new batch", 10, 2, 1, 3, 1)

	// The same click twice in one batch is one click.
	var twice sqlc.AddClicksParams
	addClick(&twice, 1, false)
	addClick(&twice, 1, false)
	twice.Ids[1] = twice.Ids[0]
	if err := write(t.Context(), pool, twice); err != nil {
		t.Fatal(err)
	}
	wantClicks(t, pool, "same click twice", 11, 3, 1, 3, 1)
}

func TestAddClicksStoresEveryField(t *testing.T) {
	pool := withLinks(t, 1)
	var batch sqlc.AddClicksParams
	addClick(&batch, 1, false)
	addClick(&batch, 1, true)
	batch.Countries[1], batch.Devices[1], batch.Systems[1], batch.Browsers[1], batch.ReferrerDomains[1] = "", "", "", "", ""
	if err := write(t.Context(), pool, batch); err != nil {
		t.Fatal(err)
	}
	rows, err := pool.Query(t.Context(), "SELECT * FROM clicks ORDER BY ts")
	if err != nil {
		t.Fatal(err)
	}
	got, err := pgx.CollectRows(rows, pgx.RowToStructByPos[sqlc.Click])
	if err != nil || len(got) != 2 {
		t.Fatalf("%d clicks, %v", len(got), err)
	}
	for i, c := range got {
		if c.ID != batch.Ids[i] || c.LinkID != 1 || !c.Ts.Equal(batch.Times[i]) || c.Country != batch.Countries[i] ||
			c.Device != batch.Devices[i] || c.Os != batch.Systems[i] || c.Browser != batch.Browsers[i] ||
			c.ReferrerDomain != batch.ReferrerDomains[i] || c.IsQr != batch.AreQr[i] || c.IsBot != batch.AreBots[i] ||
			string(c.VisitorHash) != string(batch.VisitorHashes[i]) {
			t.Errorf("click %d is stored as %+v", i, c)
		}
	}
}

func TestRefusedBatchAddsNothing(t *testing.T) {
	pool := withLinks(t, 2)
	var batch sqlc.AddClicksParams
	addClick(&batch, 1, false)
	addClick(&batch, 2, false)
	batch.Countries[1] = "de"
	if err := write(t.Context(), pool, batch); err == nil {
		t.Error("a batch with a wrong country was accepted")
	}
	wantClicks(t, pool, "refused batch", 0, 0, 0)
}
