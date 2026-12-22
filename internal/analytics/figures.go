package analytics

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"penny/internal/db/sqlc"
	"penny/internal/links"
	"penny/internal/users"
)

// topSize is how many entries a breakdown has before the others are added up.
const topSize = 10

const (
	unknown     = "Unknown"
	unknownSite = "None or unknown"
	others      = "Other"
)

// deviceNames are the stored devices as they are shown.
var deviceNames = map[string]string{"desktop": "Desktop", "mobile": "Mobile", "tablet": "Tablet"}

// Figures say what became of a link in a period. Clicks by bots are in none of
// them except Bots.
type Figures struct {
	Period Period
	Clicks int64
	// Visitors are the unique visitors of each day, added up.
	Visitors int64
	// Bots is how many clicks by bots were left out.
	Bots int64
	// OverTime has every hour or day of the period, also those without clicks.
	OverTime []Point
	// The breakdowns have the largest entry first, and are empty without
	// clicks.
	Countries, Devices, Browsers, Systems, Sites []Entry
	// FromQR counts the clicks from the QR code, and Others all the rest.
	FromQR, Others int64
}

// Point is the clicks of one hour or day.
type Point struct {
	Start  time.Time // in the instance time zone
	Clicks int64
}

// Entry is one line of a breakdown.
type Entry struct {
	Name   string
	Clicks int64
	Share  float64 // of all clicks, from 0 to 1
}

// Service is the only way to read figures.
type Service struct {
	pool  *pgxpool.Pool
	links *links.Service
	zone  *time.Location
	now   func() time.Time
}

// NewService returns a service that reads from the given database. The links
// service decides who may see a link. Days and hours are those of zone.
func NewService(pool *pgxpool.Pool, links *links.Service, zone *time.Location) *Service {
	return &Service{pool: pool, links: links, zone: zone, now: time.Now}
}

// OfLink returns the figures of one link, for whoever may see the link. Anyone
// else gets users.ErrNotFound, whatever the range. A custom range that makes no
// sense gives users.FieldErrors under "from" and "to".
func (s *Service) OfLink(ctx context.Context, actor users.User, id int64, r Range) (Figures, error) {
	if _, err := s.links.Get(ctx, actor, id); err != nil {
		return Figures{}, err
	}
	period, problems := r.period(s.now(), s.zone)
	if len(problems) > 0 {
		return Figures{}, problems
	}
	f, err := s.read(ctx, id, period)
	if err != nil {
		return Figures{}, err
	}
	// The queries leave out a link that was deleted since the check above, which
	// would look like a link without clicks.
	if _, err := s.links.Get(ctx, actor, id); err != nil {
		return Figures{}, err
	}
	return f, nil
}

// read counts the clicks on a link. It does not check who is asking.
func (s *Service) read(ctx context.Context, link int64, p Period) (Figures, error) {
	f := Figures{Period: p}
	// Every query gets the same links and the same time.
	which := sqlc.CountClicksParams{LinkID: &link, StartsAt: p.Starts[0], EndsAt: p.End}
	// The figures add up because the whole transaction sees one moment.
	oneMoment := pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}
	err := pgx.BeginTxFunc(ctx, s.pool, oneMoment, func(tx pgx.Tx) error {
		q := sqlc.New(tx)
		totals, err := q.CountClicks(ctx, which)
		if err != nil {
			return err
		}
		f.Clicks, f.Bots, f.FromQR, f.Others = totals.Clicks, totals.Bots, totals.QrClicks, totals.Clicks-totals.QrClicks
		if f.Visitors, err = q.CountVisitors(ctx, sqlc.CountVisitorsParams(which)); err != nil {
			return err
		}
		times, err := q.CountClicksOverTime(ctx, sqlc.CountClicksOverTimeParams{
			LinkID: which.LinkID, OwnerID: which.OwnerID, Tag: which.Tag, StartsAt: which.StartsAt, EndsAt: which.EndsAt,
			Starts: p.Starts,
		})
		if err != nil {
			return err
		}
		f.OverTime = overTime(p, times)
		values, err := q.CountClicksByValue(ctx, sqlc.CountClicksByValueParams(which))
		if err != nil {
			return err
		}
		f.breakDown(values)
		return nil
	})
	return f, err
}

// overTime adds the hours or days without clicks.
func overTime(p Period, rows []sqlc.CountClicksOverTimeRow) []Point {
	points := make([]Point, len(p.Starts))
	for i, start := range p.Starts {
		points[i].Start = start
	}
	for _, row := range rows {
		points[row.Position-1].Clicks = row.Clicks
	}
	return points
}

// breakDown fills in the breakdowns.
func (f *Figures) breakDown(rows []sqlc.CountClicksByValueRow) {
	for _, row := range rows {
		e := Entry{Name: cmp.Or(row.Value, unknown), Clicks: row.Clicks}
		switch row.Kind {
		case "country":
			f.Countries = append(f.Countries, e)
		case "device":
			e.Name = cmp.Or(deviceNames[row.Value], unknown)
			f.Devices = append(f.Devices, e)
		case "browser":
			f.Browsers = append(f.Browsers, e)
		case "system":
			f.Systems = append(f.Systems, e)
		case "site":
			e.Name = cmp.Or(row.Value, unknownSite)
			f.Sites = append(f.Sites, e)
		}
	}
	for _, entries := range []*[]Entry{&f.Countries, &f.Devices, &f.Browsers, &f.Systems, &f.Sites} {
		*entries = largest(*entries, f.Clicks)
	}
}

// largest returns the entries with the most clicks, those with the same number
// in alphabetical order, and adds up the rest.
func largest(entries []Entry, total int64) []Entry {
	slices.SortFunc(entries, func(a, b Entry) int {
		return cmp.Or(cmp.Compare(b.Clicks, a.Clicks), strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)))
	})
	if len(entries) > topSize {
		rest := Entry{Name: others}
		for _, e := range entries[topSize:] {
			rest.Clicks += e.Clicks
		}
		entries = append(entries[:topSize], rest)
	}
	for i := range entries {
		entries[i].Share = float64(entries[i].Clicks) / float64(total)
	}
	return entries
}
