package analytics

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// turnWait is how long figures wait for their turn. The server gives up on an
// answer after 30 seconds, so this leaves most of that time for reading them.
const turnWait = 10 * time.Second

// ErrBusy means that others were reading figures the whole time.
var ErrBusy = errors.New("too many figures are being read")

// turns decides how many read figures at one time. It is the only way from this
// package's figures to the database. With many clicks, reading them takes
// seconds, and redirects, logins and the writing of clicks must find a connection
// at once.
type turns struct {
	pool   *pgxpool.Pool
	places chan struct{} // holds one entry for each read in progress
	wait   time.Duration // tests make it shorter
}

func newTurns(pool *pgxpool.Pool) turns {
	return turns{pool: pool, places: make(chan struct{}, placesIn(pool.Config().MaxConns)), wait: turnWait}
}

// placesIn is how many of a pool's connections figures may use: at most half, and
// always leaving two. A pool of one or two connections cannot leave two, and
// figures get one there.
func placesIn(connections int32) int32 { return max(1, min(connections/2, connections-2)) }

// take runs all queries of one page or file in one transaction, which sees one
// moment, once it is their turn. It gives ErrBusy if that takes too long.
//
// The place is for the whole page and not for each query, so whoever has one never
// waits for another. Call it without holding a connection, and do not call it
// inside read: that way, nobody who waits keeps those from finishing who read.
func (t turns) take(ctx context.Context, read func(pgx.Tx) error) error {
	timer := time.NewTimer(t.wait)
	defer timer.Stop()
	select {
	case t.places <- struct{}{}:
		defer func() { <-t.places }()
	case <-timer.C:
		return ErrBusy
	case <-ctx.Done():
		return ctx.Err()
	}
	conn, err := t.pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer giveBack(conn)
	oneMoment := pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}
	return pgx.BeginTxFunc(ctx, conn, oneMoment, read)
}

// giveBack returns a connection to its pool. When someone leaves during a query,
// pgx closes the connection in the background, and until then, it still counts in
// the pool. So this waits for it, which pgx limits to 15 seconds.
func giveBack(conn *pgxpool.Conn) {
	pg := conn.Conn().PgConn()
	closed := pg.IsClosed()
	conn.Release()
	if closed {
		<-pg.CleanupDone()
	}
}
