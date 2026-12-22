package analytics

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"penny/internal/links"
	"penny/internal/users"
)

// These people exist in the database of start. Ali has every link.
var (
	ali   = users.User{ID: 1, Name: "Ali", Role: users.RoleUser}
	sara  = users.User{ID: 2, Name: "Sara", Role: users.RoleUser}
	admin = users.User{ID: 3, Name: "Admin", Role: users.RoleAdmin}
)

// tuesday is the time at which the figures are read.
var tuesday = time.Date(2026, 12, 22, 9, 30, 0, 0, time.UTC)

// start returns a service with links 1 to n of Ali.
func start(t *testing.T, n int, now time.Time, zone *time.Location) *Service {
	t.Helper()
	pool := withLinks(t, n)
	exec(t, pool, `INSERT INTO users (email, name, role)
		VALUES ('sara@example.com', 'Sara', 'user'), ('admin@example.com', 'Admin', 'admin')`)
	return serviceOn(pool, now, zone)
}

func serviceOn(pool *pgxpool.Pool, now time.Time, zone *time.Location) *Service {
	s := NewService(pool, links.NewService(pool, "links.example.com", zone), zone)
	s.now = func() time.Time { return now }
	return s
}

// seen is one click in the database. Empty fields mean unknown.
type seen struct {
	link                                   int64 // 0 means link 1
	at                                     time.Time
	country, device, browser, system, site string
	qr, bot                                bool
	visitor                                []byte // empty means the same one for all
}

func (s *Service) add(t *testing.T, clicks ...seen) {
	t.Helper()
	for _, c := range clicks {
		exec(t, s.pool, `INSERT INTO clicks (id, link_id, ts, country, device, browser, os, referrer_domain, is_qr, is_bot, visitor_hash)
			VALUES (gen_random_uuid(), $1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
			cmp.Or(c.link, 1), c.at, c.country, c.device, c.browser, c.system, c.site, c.qr, c.bot, append(c.visitor, make([]byte, 16)...)[:16])
	}
}

// figures reads those of link 1 for its owner.
func (s *Service) figures(t *testing.T, r Range) Figures {
	t.Helper()
	f, err := s.OfLink(t.Context(), ali, 1, r)
	if err != nil {
		t.Fatal(err)
	}
	wantSum(t, f)
	return f
}

// wantSum checks that all parts of the figures add up to the same number.
func wantSum(t *testing.T, f Figures) {
	t.Helper()
	overTime := int64(0)
	for _, p := range f.OverTime {
		overTime += p.Clicks
	}
	if overTime != f.Clicks || f.FromQR+f.Others != f.Clicks {
		t.Errorf("%d clicks, %d over time, %d and %d by QR code or not", f.Clicks, overTime, f.FromQR, f.Others)
	}
	for name, entries := range map[string][]Entry{"countries": f.Countries, "devices": f.Devices, "browsers": f.Browsers,
		"systems": f.Systems, "sites": f.Sites} {
		clicks, share := int64(0), 0.0
		for _, e := range entries {
			clicks, share = clicks+e.Clicks, share+e.Share
		}
		if clicks != f.Clicks || f.Clicks > 0 && (share < 0.999 || share > 1.001) {
			t.Errorf("%s add up to %d clicks and a share of %v, want %d", name, clicks, share, f.Clicks)
		}
	}
}

// timesOf lists the hours or days that have clicks.
func timesOf(f Figures) string {
	text := []string{}
	for _, p := range f.OverTime {
		if p.Clicks > 0 {
			text = append(text, fmt.Sprintf("%s: %d", p.Start.Format("01-02 15:04 -07"), p.Clicks))
		}
	}
	return strings.Join(text, ", ")
}

func names(entries []Entry) string {
	text := []string{}
	for _, e := range entries {
		text = append(text, fmt.Sprintf("%s %d", e.Name, e.Clicks))
	}
	return strings.Join(text, ", ")
}

func wantText(t *testing.T, what, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("%s: got %q, want %q", what, got, want)
	}
}

func TestFiguresOfALink(t *testing.T) {
	s := start(t, 2, tuesday, time.UTC)
	one, two := []byte("one"), []byte("two")
	s.add(t,
		seen{at: tuesday.Add(-time.Hour), country: "DE", device: "mobile", browser: "Safari", system: "iOS", site: "example.org", visitor: one},
		seen{at: tuesday.Add(-2 * time.Hour), country: "DE", device: "mobile", browser: "Safari", system: "iOS", qr: true, visitor: one},
		seen{at: tuesday.Add(-24 * time.Hour), country: "AT", device: "desktop", browser: "Edge", system: "Windows", site: "example.org", visitor: two},
		seen{at: tuesday.Add(-time.Hour), visitor: two},
		// None of these is in the figures of link 1.
		seen{at: tuesday.Add(-time.Hour), country: "FR", device: "tablet", browser: "bot", system: "bot", site: "bot", qr: true, bot: true, visitor: []byte("bot")},
		seen{at: tuesday.Add(-time.Hour), bot: true},
		seen{at: tuesday.Add(-7 * 24 * time.Hour)},
		seen{at: tuesday.Add(-7 * 24 * time.Hour), bot: true},
		seen{at: tuesday.Add(-time.Hour), link: 2, country: "FR", visitor: []byte("three")},
	)
	f := s.figures(t, Range{Name: Range7Days})
	if f.Clicks != 4 || f.Visitors != 2 || f.Bots != 2 || f.FromQR != 1 || f.Others != 3 {
		t.Errorf("figures are %+v", f)
	}
	if f.Period.Range != Range7Days || !f.Period.End.Equal(tuesday) || len(f.OverTime) != 7 {
		t.Errorf("period is %+v with %d days", f.Period, len(f.OverTime))
	}
	wantText(t, "over time", timesOf(f), "12-21 00:00 +00: 1, 12-22 00:00 +00: 3")
	wantText(t, "countries", names(f.Countries), "DE 2, AT 1, Unknown 1")
	wantText(t, "devices", names(f.Devices), "Mobile 2, Desktop 1, Unknown 1")
	wantText(t, "browsers", names(f.Browsers), "Safari 2, Edge 1, Unknown 1")
	wantText(t, "systems", names(f.Systems), "iOS 2, Unknown 1, Windows 1")
	wantText(t, "sites", names(f.Sites), "example.org 2, None or unknown 2")
	if f.Countries[0].Share != 0.5 || f.Countries[1].Share != 0.25 {
		t.Errorf("shares are %+v", f.Countries)
	}

	f = s.figures(t, Range{Name: Range24Hours})
	if f.Clicks != 3 || f.Bots != 2 || len(f.OverTime) != 24 {
		t.Errorf("24 hours: %+v", f)
	}
	wantText(t, "by hour", timesOf(f), "12-22 07:00 +00: 1, 12-22 08:00 +00: 2")
}

func TestVisitorsOfSeveralDays(t *testing.T) {
	berlin := zone(t, "Europe/Berlin")
	s := start(t, 1, tuesday, berlin)
	// Monday ends at 23:00 UTC in Berlin.
	midnight := time.Date(2026, 12, 21, 23, 0, 0, 0, time.UTC)
	m := marker{zone: berlin}
	for _, before := range []time.Duration{3 * time.Hour, 2 * time.Hour, time.Second, 0} {
		v := visit(1)
		v.Time = midnight.Add(-before)
		s.add(t, seen{at: v.Time, visitor: m.mark(v)})
	}
	f := s.figures(t, Range{Name: RangeCustom, From: "2026-12-21", To: "2026-12-22"})
	if f.Clicks != 4 || f.Visitors != 2 {
		t.Errorf("both days: %d clicks and %d visitors", f.Clicks, f.Visitors)
	}
	wantText(t, "both days", timesOf(f), "12-21 00:00 +01: 3, 12-22 00:00 +01: 1")
	for day, want := range map[string]int64{"2026-12-21": 3, "2026-12-22": 1} {
		if f := s.figures(t, Range{Name: RangeCustom, From: day, To: day}); f.Clicks != want || f.Visitors != 1 {
			t.Errorf("%s: %d clicks and %d visitors", day, f.Clicks, f.Visitors)
		}
	}
}

func TestOnlyBots(t *testing.T) {
	s := start(t, 1, tuesday, time.UTC)
	if f := s.figures(t, Range{}); f.Clicks != 0 || f.Visitors != 0 || f.Bots != 0 || len(f.OverTime) != 30 || timesOf(f) != "" {
		t.Errorf("without any clicks: %+v", f)
	}
	s.add(t, seen{at: tuesday.Add(-time.Hour), country: "DE", qr: true, bot: true}, seen{at: tuesday.Add(-time.Hour), bot: true})
	f := s.figures(t, Range{})
	if f.Clicks != 0 || f.Visitors != 0 || f.Bots != 2 || f.FromQR != 0 || len(f.OverTime) != 30 || timesOf(f) != "" ||
		len(f.Countries)+len(f.Devices)+len(f.Browsers)+len(f.Systems)+len(f.Sites) != 0 {
		t.Errorf("with bots only: %+v", f)
	}
}

func TestEdgesOfARange(t *testing.T) {
	berlin := zone(t, "Europe/Berlin")
	for _, tc := range []struct {
		in   Range
		want string
	}{
		{Range{Name: Range24Hours}, "12-21 11:00 +01: 1, 12-22 10:00 +01: 1"},
		{Range{Name: Range7Days}, "12-16 00:00 +01: 1, 12-22 00:00 +01: 1"},
		{Range{Name: Range30Days}, "11-23 00:00 +01: 1, 12-22 00:00 +01: 1"},
		{Range{Name: Range90Days}, "09-24 00:00 +02: 1, 12-22 00:00 +01: 1"},
		{Range{Name: RangeCustom, From: "2026-10-25", To: "2026-10-26"}, "10-25 00:00 +02: 1, 10-26 00:00 +01: 1"},
	} {
		s := start(t, 1, tuesday, berlin)
		p := tc.in.read(t, tuesday, berlin)
		for i, at := range []time.Time{p.Starts[0].Add(-time.Microsecond), p.Starts[0], p.End.Add(-time.Microsecond), p.End} {
			s.add(t, seen{at: at, visitor: []byte{byte(i)}}, seen{at: at, bot: true})
		}
		f := s.figures(t, tc.in)
		if f.Clicks != 2 || f.Visitors != 2 || f.Bots != 2 {
			t.Errorf("%+v: %d clicks, %d visitors, %d bots, want 2 of each", tc.in, f.Clicks, f.Visitors, f.Bots)
		}
		wantText(t, tc.in.Name, timesOf(f), tc.want)
	}
}

// TestEveryClickIsInOneHourOrDay puts a click on each edge and one just before
// it, so that each hour or day has exactly two.
func TestEveryClickIsInOneHourOrDay(t *testing.T) {
	for _, tc := range []struct {
		zone string
		now  time.Time
		in   Range
	}{
		{"UTC", tuesday, Range{Name: Range24Hours}},
		{"Europe/Berlin", time.Date(2026, 3, 29, 10, 0, 0, 0, time.UTC), Range{Name: Range24Hours}},
		{"Europe/Berlin", time.Date(2026, 10, 25, 10, 20, 0, 0, time.UTC), Range{Name: Range24Hours}},
		{"Europe/Berlin", time.Date(2026, 10, 25, 1, 20, 0, 0, time.UTC), Range{Name: Range24Hours}},
		{"Europe/Berlin", tuesday, Range{Name: RangeCustom, From: "2026-03-27", To: "2026-03-31"}},
		{"Europe/Berlin", tuesday, Range{Name: RangeCustom, From: "2026-10-23", To: "2026-10-27"}},
		{"America/Santiago", tuesday, Range{Name: RangeCustom, From: "2026-09-04", To: "2026-09-08"}},
		{"America/Santiago", tuesday, Range{Name: RangeCustom, From: "2026-04-03", To: "2026-04-07"}},
		{"Atlantic/Azores", tuesday, Range{Name: RangeCustom, From: "2026-10-23", To: "2026-10-27"}},
	} {
		z := zone(t, tc.zone)
		s := start(t, 1, tc.now, z)
		p := tc.in.read(t, tc.now, z)
		want := p.Starts
		if last := want[len(want)-1]; last.Equal(p.End) { // exactly on the hour, the last one has not begun
			want = want[:len(want)-1]
		}
		for i, at := range want {
			end := p.End
			if i+1 < len(p.Starts) {
				end = p.Starts[i+1]
			}
			s.add(t, seen{at: at}, seen{at: end.Add(-time.Microsecond)})
		}
		f := s.figures(t, tc.in)
		if f.Clicks != int64(2*len(want)) || len(f.OverTime) != len(p.Starts) {
			t.Errorf("%s %+v: %d clicks in %d parts", tc.zone, tc.in, f.Clicks, len(f.OverTime))
		}
		for i, got := range f.OverTime {
			if !got.Start.Equal(p.Starts[i]) || i < len(want) && got.Clicks != 2 || i >= len(want) && got.Clicks != 0 {
				t.Errorf("%s %+v: %d clicks from %v", tc.zone, tc.in, got.Clicks, got.Start)
			}
		}
	}
}

func TestTenLargestAndOther(t *testing.T) {
	s := start(t, 1, tuesday, time.UTC)
	at := tuesday.Add(-time.Hour)
	// Ten countries have two clicks, and AA to AC one, with the first ones last.
	for i := 12; i >= 0; i-- {
		c := seen{at: at, country: "A" + string(rune('A'+i))}
		if s.add(t, c); i >= 3 {
			s.add(t, c)
		}
	}
	s.add(t, seen{at: at, country: "AM"})
	f := s.figures(t, Range{})
	wantText(t, "13 countries", names(f.Countries), "AM 3, AD 2, AE 2, AF 2, AG 2, AH 2, AI 2, AJ 2, AK 2, AL 2, Other 3")
	if got := f.Countries[10].Share; got != 3.0/24 {
		t.Errorf("share of the others is %v", got)
	}

	// With 12, the last two of those with one click are added up.
	exec(t, s.pool, "DELETE FROM clicks WHERE country = 'AM'")
	exec(t, s.pool, "DELETE FROM clicks c USING clicks d WHERE c.country = d.country AND c.id > d.id")
	f = s.figures(t, Range{})
	wantText(t, "12 countries", names(f.Countries), "AA 1, AB 1, AC 1, AD 1, AE 1, AF 1, AG 1, AH 1, AI 1, AJ 1, Other 2")

	exec(t, s.pool, "DELETE FROM clicks WHERE country IN ('AK', 'AL')")
	f = s.figures(t, Range{})
	wantText(t, "10 countries", names(f.Countries), "AA 1, AB 1, AC 1, AD 1, AE 1, AF 1, AG 1, AH 1, AI 1, AJ 1")
}

func TestNamesOfValues(t *testing.T) {
	s := start(t, 1, tuesday, time.UTC)
	for _, device := range []string{"", "tablet", "mobile", "desktop"} {
		s.add(t, seen{at: tuesday.Add(-time.Hour), device: device, system: map[string]string{"tablet": "iOS", "mobile": "Android", "desktop": "Windows"}[device]})
	}
	f := s.figures(t, Range{})
	wantText(t, "devices", names(f.Devices), "Desktop 1, Mobile 1, Tablet 1, Unknown 1")
	// Letter case does not matter for the order.
	wantText(t, "systems", names(f.Systems), "Android 1, iOS 1, Unknown 1, Windows 1")
	wantText(t, "browsers", names(f.Browsers), "Unknown 4")
	wantText(t, "countries", names(f.Countries), "Unknown 4")
	wantText(t, "sites", names(f.Sites), "None or unknown 4")
}

func TestEverythingAddsUp(t *testing.T) {
	berlin := zone(t, "Europe/Berlin")
	now := time.Date(2026, 10, 25, 9, 41, 12, 345678000, time.UTC) // the day of a clock change
	s := start(t, 1, now, berlin)
	random := rand.New(rand.NewPCG(1, 2))
	pick := func(list ...string) string { return list[random.IntN(len(list))] }
	for range 1000 {
		s.add(t, seen{
			at:      now.Add(-time.Duration(random.Int64N(int64(100 * 24 * time.Hour)))),
			country: pick("", "DE", "AT", "CH"), device: pick("", "mobile", "tablet", "desktop"), browser: pick("", "Chrome", "Safari"),
			system: pick("", "iOS", "Android"), site: fmt.Sprintf("site-%d.example", random.IntN(30)),
			qr: random.IntN(3) == 0, bot: random.IntN(5) == 0, visitor: []byte{byte(random.IntN(50))},
		})
	}
	for _, in := range []Range{{Name: Range24Hours}, {Name: Range7Days}, {Name: Range30Days}, {Name: Range90Days},
		{Name: RangeCustom, From: "2026-08-01", To: "2026-10-25"}, {Name: RangeCustom, From: "2026-10-25", To: "2026-10-25"}} {
		if f := s.figures(t, in); f.Clicks == 0 || f.Bots == 0 || f.Visitors == 0 || f.Visitors > f.Clicks {
			t.Errorf("%+v: %d clicks, %d bots, %d visitors", in, f.Clicks, f.Bots, f.Visitors)
		}
	}
}

func TestWhoSeesFigures(t *testing.T) {
	s := start(t, 3, tuesday, time.UTC)
	for link := range int64(3) {
		s.add(t, seen{link: link + 1, at: tuesday.Add(-time.Hour)})
	}
	exec(t, s.pool, "UPDATE links SET deleted_at = now() WHERE id = 2")
	exec(t, s.pool, "UPDATE links SET disabled_at = now() WHERE id = 3")
	refused := Range{Name: RangeCustom, From: "x"}
	for _, tc := range []struct {
		name  string
		actor users.User
		link  int64
		found bool
	}{
		{"the owner", ali, 1, true},
		{"an admin", admin, 1, true},
		{"someone else", sara, 1, false},
		{"the owner of a disabled link", ali, 3, true},
		{"the owner of a deleted link", ali, 2, false},
		{"an admin, for a deleted link", admin, 2, false},
		{"someone else, for a deleted link", sara, 2, false},
		{"an admin, for an unknown link", admin, 99, false},
	} {
		f, err := s.OfLink(t.Context(), tc.actor, tc.link, Range{})
		if tc.found && (err != nil || f.Clicks != 1) || !tc.found && (!errors.Is(err, users.ErrNotFound) || !reflect.DeepEqual(f, Figures{})) {
			t.Errorf("%s: %+v, %v", tc.name, f, err)
		}
		// A refused range must not tell that the link exists.
		_, err = s.OfLink(t.Context(), tc.actor, tc.link, refused)
		var problems users.FieldErrors
		if tc.found && (!errors.As(err, &problems) || problems["from"] == "" || problems["to"] == "") || !tc.found && !errors.Is(err, users.ErrNotFound) {
			t.Errorf("%s, with a refused range: %v", tc.name, err)
		}
	}
}

// hook runs before each statement of the pool that it is given to.
type hook func(ctx context.Context, sql string) context.Context

func (h hook) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	return h(ctx, data.SQL)
}

func (hook) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

// figureQueries are the statements that the figures come from.
var figureQueries = []string{"CountClicks ", "CountVisitors ", "CountClicksOverTime ", "CountClicksByValue "}

// hooked is the same service on a pool with a hook.
func (s *Service) hooked(t *testing.T, h hook) *Service {
	t.Helper()
	config := s.pool.Config()
	config.ConnConfig.Tracer = h
	pool, err := pgxpool.NewWithConfig(t.Context(), config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return serviceOn(pool, s.now(), s.zone)
}

func TestLinkDeletedWhileReading(t *testing.T) {
	for _, moment := range append([]string{"begin"}, figureQueries...) {
		s := start(t, 1, tuesday, time.UTC)
		s.add(t, seen{at: tuesday.Add(-time.Hour)})
		reached := false
		f, err := s.hooked(t, func(ctx context.Context, sql string) context.Context {
			if strings.Contains(sql, moment) {
				reached = true
				exec(t, s.pool, "UPDATE links SET deleted_at = now() WHERE id = 1")
			}
			return ctx
		}).OfLink(t.Context(), ali, 1, Range{})
		if !reached || !errors.Is(err, users.ErrNotFound) || !reflect.DeepEqual(f, Figures{}) {
			t.Errorf("deleted before %q (reached: %t): %+v, %v", moment, reached, f, err)
		}
	}
}

func TestFiguresShowOneMoment(t *testing.T) {
	s := start(t, 1, tuesday, time.UTC)
	s.add(t, seen{at: tuesday.Add(-time.Hour), visitor: []byte("one")})
	begin, added := "", 0
	f, err := s.hooked(t, func(ctx context.Context, sql string) context.Context {
		if strings.HasPrefix(sql, "begin") {
			begin = sql
		}
		// The first query fixes the moment. Clicks arrive before each other one.
		for _, query := range figureQueries[1:] {
			if strings.Contains(sql, query) {
				added++
				s.add(t, seen{at: tuesday.Add(-time.Hour), qr: true, visitor: []byte{byte(added)}})
			}
		}
		return ctx
	}).OfLink(t.Context(), ali, 1, Range{})
	if err != nil {
		t.Fatal(err)
	}
	if wantSum(t, f); f.Clicks != 1 || f.Visitors != 1 || added != 3 {
		t.Errorf("%d clicks by %d visitors, %d added meanwhile", f.Clicks, f.Visitors, added)
	}
	if !strings.Contains(begin, "repeatable read") || !strings.Contains(begin, "read only") {
		t.Errorf("the transaction starts with %q", begin)
	}
	if f = s.figures(t, Range{}); f.Clicks != 4 || f.Visitors != 4 {
		t.Errorf("afterwards: %d clicks by %d visitors", f.Clicks, f.Visitors)
	}
}

func TestFailedQueryIsAnError(t *testing.T) {
	s := start(t, 1, tuesday, time.UTC)
	s.add(t, seen{at: tuesday.Add(-time.Hour)})
	for _, query := range append([]string{"GetLink ", "begin", "commit"}, figureQueries...) {
		reached := false
		f, err := s.hooked(t, func(ctx context.Context, sql string) context.Context {
			if !strings.Contains(sql, query) {
				return ctx
			}
			reached = true
			ctx, cancel := context.WithCancel(ctx)
			cancel()
			return ctx
		}).OfLink(t.Context(), ali, 1, Range{})
		if !reached || !errors.Is(err, context.Canceled) || !reflect.DeepEqual(f, Figures{}) {
			t.Errorf("%s fails (reached: %t): %+v, %v", query, reached, f, err)
		}
	}
}

func TestFiguresTakeTheTimeOnce(t *testing.T) {
	s := start(t, 1, tuesday, time.UTC)
	asked := 0
	s.now = func() time.Time {
		asked++
		return tuesday.Add(time.Duration(asked) * time.Hour)
	}
	if f := s.figures(t, Range{}); asked != 1 || !f.Period.End.Equal(tuesday.Add(time.Hour)) {
		t.Errorf("asked %d times, until %v", asked, f.Period.End)
	}
}
