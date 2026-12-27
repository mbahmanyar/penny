package analytics

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"math/rand/v2"
	"net"
	"reflect"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"penny/internal/db"
	"penny/internal/db/dbtest"
	"penny/internal/db/sqlc"
	"penny/internal/links"
	"penny/internal/users"
)

// emptyFile is a file without clicks: the mark that makes spreadsheets read
// UTF-8, and the first line.
const emptyFile = "\xef\xbb\xbfday,short_address,title,tags,owner,clicks,unique_visitors\n"

// fileQuery is the statement that a file comes from.
const fileQuery = "CountClicksPerLinkAndDay "

func short(slug string) string { return "https://links.example.com/" + slug }

// text is what a visitor gets.
func (f File) text() []byte {
	var text bytes.Buffer
	if f.compressed != nil { // a failed file has none
		if _, err := f.WriteTo(&text); err != nil {
			panic(err)
		}
	}
	return text.Bytes()
}

// lines reads a file back, without its first line.
func lines(t *testing.T, f File) [][]string {
	t.Helper()
	if !bytes.HasPrefix(f.text(), []byte(emptyFile)) {
		t.Fatalf("the file starts with %.100q", f.text())
	}
	rest := f.text()[len(emptyFile):]
	if bytes.Contains(rest, []byte("\xef\xbb\xbf")) {
		t.Error("the file has a second mark")
	}
	r := csv.NewReader(bytes.NewReader(rest))
	r.FieldsPerRecord = 7
	got, err := r.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// overviewFile reads the file of several links.
func (s *Service) overviewFile(t *testing.T, actor users.User, filter links.Filter, r Range) File {
	t.Helper()
	f, err := s.OverviewFile(t.Context(), actor, filter, r, short)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// linkFile reads that of a link for its owner.
func (s *Service) linkFile(t *testing.T, id int64, r Range) File {
	t.Helper()
	f, err := s.LinkFile(t.Context(), ali, id, r, short)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// brief lists the day, slug, clicks and unique visitors of each line.
func brief(lines [][]string) string {
	text := []string{}
	for _, l := range lines {
		text = append(text, fmt.Sprintf("%s %s %s/%s", l[0][len("2026-"):], strings.TrimPrefix(l[1], short("")), l[5], l[6]))
	}
	return strings.Join(text, ", ")
}

// clicksIn adds up the clicks of some lines.
func clicksIn(t *testing.T, lines [][]string) (sum int64) {
	t.Helper()
	for _, l := range lines {
		n, err := strconv.ParseInt(l[5], 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		sum += n
	}
	return sum
}

func TestFileOfTheOverview(t *testing.T) {
	s := start(t, 5, tuesday, time.UTC)
	exec(t, s.pool, "UPDATE links SET title = 'Summer sale', tags = '{summer,sale}' WHERE id = 1")
	exec(t, s.pool, "UPDATE links SET tags = '{summer}', disabled_at = now() WHERE id = 2")
	exec(t, s.pool, "UPDATE links SET user_id = $1 WHERE id = 5", sara.ID)
	today, yesterday := tuesday.Add(-time.Hour), tuesday.Add(-25*time.Hour)
	one, two := []byte("one"), []byte("two")
	s.add(t,
		seen{link: 2, at: today, visitor: one},
		// The same visitor counts once for each link.
		seen{link: 1, at: today, visitor: one}, seen{link: 1, at: today, qr: true, visitor: one}, seen{link: 1, at: today, visitor: two},
		seen{link: 1, at: today, bot: true, visitor: []byte("bot")},
		seen{link: 1, at: yesterday, visitor: two},
		seen{link: 3, at: yesterday, visitor: one},
		// These have no line: only bots, before the range, and someone else's.
		seen{link: 2, at: yesterday, bot: true},
		seen{link: 4, at: today, bot: true},
		seen{link: 4, at: tuesday.Add(-60 * 24 * time.Hour)},
		seen{link: 5, at: today},
	)
	want := [][]string{
		{"2026-12-21", "https://links.example.com/link-1", "Summer sale", "summer, sale", "A", "1", "1"},
		{"2026-12-21", "https://links.example.com/link-3", "", "", "A", "1", "1"},
		{"2026-12-22", "https://links.example.com/link-1", "Summer sale", "summer, sale", "A", "3", "2"},
		{"2026-12-22", "https://links.example.com/link-2", "", "summer", "A", "1", "1"},
	}
	if got := lines(t, s.overviewFile(t, ali, links.Filter{}, Range{})); !reflect.DeepEqual(got, want) {
		t.Errorf("the lines are %q, want %q", got, want)
	}
	summer := [][]string{want[0], want[2], want[3]}
	for _, tag := range []string{"summer", " SumMer\x00 "} {
		if got := lines(t, s.overviewFile(t, ali, links.Filter{Tag: tag}, Range{})); !reflect.DeepEqual(got, summer) {
			t.Errorf("tag %q: the lines are %q", tag, got)
		}
	}
	if got := lines(t, s.linkFile(t, 1, Range{})); !reflect.DeepEqual(got, [][]string{want[0], want[2]}) {
		t.Errorf("one link: the lines are %q", got)
	}
	wantText(t, "90 days", brief(lines(t, s.linkFile(t, 4, Range{Name: Range90Days}))), "10-23 link-4 1/1")
}

func TestFileWithoutClicks(t *testing.T) {
	s := start(t, 1, tuesday, time.UTC)
	check := func(what string, f File) {
		t.Helper()
		wantText(t, what, string(f.text()), emptyFile)
	}
	check("never clicked", s.overviewFile(t, ali, links.Filter{}, Range{}))
	s.add(t, seen{at: tuesday.Add(-time.Hour), bot: true})
	check("bots only", s.overviewFile(t, ali, links.Filter{}, Range{}))
	check("bots only, one link", s.linkFile(t, 1, Range{}))
	s.add(t, seen{at: tuesday.Add(-time.Hour)})
	check("no links", s.overviewFile(t, sara, links.Filter{}, Range{}))
	check("a tag of nobody", s.overviewFile(t, ali, links.Filter{Tag: "winter"}, Range{}))
	check("another day", s.linkFile(t, 1, Range{Name: RangeCustom, From: "2026-12-21", To: "2026-12-21"}))
}

// The order must not depend on how the database sorts text. This one sorts an
// underscore before a hyphen, and both before digits.
func TestOrderOfTheFile(t *testing.T) {
	pool := dbtest.Empty(t)
	if err := db.Migrate(pool); err != nil {
		t.Fatal(err)
	}
	exec(t, pool, `ALTER TABLE links ALTER COLUMN slug TYPE text COLLATE "en-x-icu"`)
	exec(t, pool, "INSERT INTO users (email, name, role) VALUES ('a@example.com', 'A', 'user')")
	exec(t, pool, `INSERT INTO links (user_id, slug, destination)
		SELECT 1, slug, 'https://example.com' FROM unnest('{sale_1,sales,sale-1,sale1,sale,1sale,_sale,-sale}'::text[]) slug`)
	s := serviceOn(pool, tuesday, time.UTC)
	for id := range int64(8) {
		s.add(t, seen{link: id + 1, at: tuesday.Add(-time.Hour)}, seen{link: id + 1, at: tuesday.Add(-25 * time.Hour)})
	}
	got := []string{}
	for _, l := range lines(t, s.overviewFile(t, ali, links.Filter{}, Range{})) {
		got = append(got, l[0]+" "+strings.TrimPrefix(l[1], short("")))
	}
	want := []string{}
	for _, day := range []string{"2026-12-21 ", "2026-12-22 "} {
		for _, slug := range []string{"-sale", "1sale", "_sale", "sale", "sale-1", "sale1", "sale_1", "sales"} {
			want = append(want, day+slug)
		}
	}
	if !slices.Equal(got, want) {
		t.Errorf("the order is %q, want %q", got, want)
	}
}

// 24 hours touch two days. Both are cut to the range.
func TestFileOf24Hours(t *testing.T) {
	const micro = time.Microsecond
	for _, tc := range []struct {
		name, zone string
		now        time.Time
		midnight   time.Time // between the two days
		want       string
	}{
		{"UTC", "UTC", tuesday, time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC), "12-21 link-1 2/2, 12-22 link-1 2/2"},
		{"Berlin", "Europe/Berlin", tuesday, time.Date(2026, 12, 21, 23, 0, 0, 0, time.UTC), "12-21 link-1 2/2, 12-22 link-1 2/2"},
		{"day of 23 hours", "Europe/Berlin", time.Date(2026, 3, 29, 10, 20, 0, 0, time.UTC),
			time.Date(2026, 3, 28, 23, 0, 0, 0, time.UTC), "03-28 link-1 2/2, 03-29 link-1 2/2"},
		{"day after 25 hours", "Europe/Berlin", time.Date(2026, 10, 26, 10, 20, 0, 0, time.UTC),
			time.Date(2026, 10, 25, 23, 0, 0, 0, time.UTC), "10-25 link-1 2/2, 10-26 link-1 2/2"},
	} {
		z := zone(t, tc.zone)
		s := start(t, 1, tc.now, z)
		p := Range{Name: Range24Hours}.read(t, tc.now, z)
		for i, at := range []time.Time{p.Starts[0].Add(-micro), p.Starts[0], tc.midnight.Add(-micro), tc.midnight, p.End.Add(-micro), p.End} {
			s.add(t, seen{at: at, visitor: []byte{byte(i)}})
		}
		wantText(t, tc.name, brief(lines(t, s.linkFile(t, 1, Range{Name: Range24Hours}))), tc.want)
	}

	// In the last hour of a day, they touch only that day.
	s := start(t, 1, time.Date(2026, 12, 22, 23, 30, 0, 0, time.UTC), time.UTC)
	s.add(t, seen{at: tuesday}, seen{at: tuesday.Add(-24 * time.Hour)})
	f := s.linkFile(t, 1, Range{Name: Range24Hours})
	wantText(t, "last hour", brief(lines(t, f)), "12-22 link-1 1/1")
	if !f.First.Equal(f.Last) {
		t.Errorf("last hour: from %v to %v", f.First, f.Last)
	}
}

// TestDaysOfTheFile puts a click on the first and last moment of each day,
// around days that are longer or shorter than others.
func TestDaysOfTheFile(t *testing.T) {
	for _, tc := range []struct{ zone, from, to string }{
		{"Europe/Berlin", "2026-03-27", "2026-03-31"},
		{"Europe/Berlin", "2026-10-23", "2026-10-27"},
		{"America/Santiago", "2026-09-04", "2026-09-08"}, // changes at midnight
		{"America/Santiago", "2026-04-03", "2026-04-07"},
		{"Atlantic/Azores", "2026-10-23", "2026-10-27"},
	} {
		z := zone(t, tc.zone)
		s := start(t, 1, tuesday, z)
		in := Range{Name: RangeCustom, From: tc.from, To: tc.to}
		p := in.read(t, tuesday, z)
		want := []string{}
		for i, at := range p.Starts {
			end := p.End
			if i+1 < len(p.Starts) {
				end = p.Starts[i+1]
			}
			s.add(t, seen{at: at}, seen{at: end.Add(-time.Microsecond)})
			want = append(want, at.Format("01-02")+" link-1 2/1")
		}
		wantText(t, tc.zone, brief(lines(t, s.linkFile(t, 1, in))), strings.Join(want, ", "))
	}
}

func TestFileAddsUp(t *testing.T) {
	berlin := zone(t, "Europe/Berlin")
	now := time.Date(2026, 10, 25, 9, 41, 12, 345678000, time.UTC) // the day of a clock change
	s := start(t, 4, now, berlin)
	exec(t, s.pool, "UPDATE links SET tags = '{summer}' WHERE id IN (1, 2)")
	exec(t, s.pool, "UPDATE links SET user_id = $1 WHERE id = 4", sara.ID)
	random := rand.New(rand.NewPCG(1, 2))
	for range 1000 {
		at := now.Add(-time.Duration(random.Int64N(int64(100 * 24 * time.Hour))))
		if random.IntN(3) == 0 {
			at = now.Add(-time.Duration(random.Int64N(int64(25 * time.Hour))))
		}
		s.add(t, seen{link: 1 + random.Int64N(4), at: at, bot: random.IntN(5) == 0, visitor: []byte{byte(random.IntN(20))}})
	}
	for _, in := range []Range{{Name: Range24Hours}, {Name: Range7Days}, {}, {Name: Range90Days},
		{Name: RangeCustom, From: "2026-08-01", To: "2026-10-25"}, {Name: RangeCustom, From: "2026-10-25", To: "2026-10-25"}} {
		for _, who := range []struct {
			actor  users.User
			filter links.Filter
		}{{ali, links.Filter{}}, {ali, links.Filter{Tag: "summer"}}, {admin, links.Filter{Everyone: true}}, {admin, links.Filter{OwnerID: sara.ID}}} {
			page := s.overview(t, who.actor, who.filter, in)
			got := lines(t, s.overviewFile(t, who.actor, who.filter, in))
			if sum := clicksIn(t, got); sum != page.Clicks || sum == 0 {
				t.Errorf("%+v %+v: %d clicks in the file, %d on the page", in, who.filter, sum, page.Clicks)
			}
			if in.Name == Range24Hours {
				continue
			}
			byDay := map[string]int64{}
			for _, l := range got {
				byDay[l[0]] += clicksIn(t, [][]string{l})
			}
			for _, p := range page.OverTime {
				if day := p.Start.Format(time.DateOnly); byDay[day] != p.Clicks {
					t.Errorf("%+v: %d clicks on %s in the file, %d on the page", in, byDay[day], day, p.Clicks)
				}
			}
		}
		got := lines(t, s.linkFile(t, 1, in))
		if page := s.figures(t, in); clicksIn(t, got) != page.Clicks {
			t.Errorf("%+v: %d clicks in the file of the link, %d on its page", in, clicksIn(t, got), page.Clicks)
		}
		if in.Name != Range7Days {
			continue
		}
		// Each line is what the page says about that day.
		for _, l := range got {
			day := s.figures(t, Range{Name: RangeCustom, From: l[0], To: l[0]})
			if fmt.Sprint(day.Clicks, day.Visitors) != l[5]+" "+l[6] {
				t.Errorf("%s: %s clicks and %s visitors in the file, %d and %d on the page", l[0], l[5], l[6], day.Clicks, day.Visitors)
			}
		}
	}
}

func TestSafeCells(t *testing.T) {
	s := start(t, 1, tuesday, time.UTC)
	s.add(t, seen{at: tuesday.Add(-time.Hour)})
	for _, tc := range []struct {
		title string
		tags  []string
		owner string
		want  []string
	}{
		{`=HYPERLINK("https://example.com")`, []string{"=1+1", "b"}, "=cmd", []string{`'=HYPERLINK("https://example.com")`, "'=1+1, b", "'=cmd"}},
		{"+1", []string{"+a"}, "+A", []string{"'+1", "'+a", "'+A"}},
		{"-1", []string{"-a", "-b"}, "-A", []string{"'-1", "'-a, -b", "'-A"}},
		{"@sum", []string{"@a"}, "@A", []string{"'@sum", "'@a", "'@A"}},
		{"=", []string{"="}, "=", []string{"'=", "'=", "'="}},
		// A cell can also start after a ";", in every text column.
		{"x;=1", []string{"a;+2", "b; @c"}, "A;\"-3", []string{"x;'=1", "a;'+2, b;' @c", "A;'\"-3"}},
		{" =1", []string{"b;=2"}, "A\n=3", []string{"' =1", "b;'=2", "A\n'=3"}},
		{"x", []string{"a"}, "A\t=3", []string{"x", "a", "A\t'=3"}},
		// The rest stays as it is.
		{"1=1", []string{"a", "=b", "@c"}, "A-B", []string{"1=1", "a, =b, @c", "A-B"}},
		{"'=1", []string{"a@b"}, "'", []string{"'=1", "a@b", "'"}},
		{"", []string{}, "A", []string{"", "", "A"}},
		{"Größe, \"neu\"\nzweite Zeile; mehr", []string{"цена", "a\"b"}, "علی ۲۰", []string{"Größe, \"neu\"\nzweite Zeile; mehr", "цена, a\"b", "علی ۲۰"}},
		{"日本語 😀\tTab", []string{"\"\""}, ",", []string{"日本語 😀\tTab", "\"\"", ","}},
	} {
		exec(t, s.pool, "UPDATE links SET title = $1, tags = $2", tc.title, tc.tags)
		exec(t, s.pool, "UPDATE users SET name = $1 WHERE id = 1", tc.owner)
		got := lines(t, s.linkFile(t, 1, Range{}))
		if len(got) != 1 || !slices.Equal(got[0][2:5], tc.want) {
			t.Errorf("the lines are %q, want %q", got, tc.want)
		}
	}
}

// Some spreadsheets split a file at ";" or a tab and not at ",". Then a ";", a tab
// or a line break within a text starts a cell, and no such cell may start a
// formula.
func TestSafeCellsAfterASemicolon(t *testing.T) {
	for text, want := range map[string]string{
		"a;=1": "a;'=1", "a;+1": "a;'+1", "a;-1": "a;'-1", "a;@b": "a;'@b",
		"=1;=2;x;=3": "'=1;'=2;x;'=3", "a;;=1": "a;;'=1", ";=1": ";'=1",
		// The "'" goes where the cell starts, before white space and quotes.
		"a; =1": "a;' =1", "a; \t\u00a0\u3000=1": "a; \t'\u00a0\u3000=1",
		`a;"=1`: `a;'"=1`, `a; "" =1`: `a;' "" =1`, `"=1`: `'"=1`, ` =1`: `' =1`, "\t=1": "\t'=1", "x\t=1": "x\t'=1", ` "@b`: `' "@b`,
		// Line breaks start a new row.
		"a\n=1": "a\n'=1", "a\r\n-1": "a\r\n'-1", "a\r+1": "a\r'+1", "a;\n=1": "a;\n'=1",
		// The full-width forms of the signs.
		"\uff1d1": "'\uff1d1", "\uff0b1": "'\uff0b1", "\uff0d1": "'\uff0d1", "\uff20b": "'\uff20b",
		"a;\uff1d1": "a;'\uff1d1", "a; \"\uff20b": "a;' \"\uff20b",
		// The rest stays as it is.
		"a; b=1": "a; b=1", "a;'=1": "a;'=1", "1;2=3": "1;2=3", "a; ": "a; ", "a;": "a;", ";": ";", `"`: `"`, " ": " ",
		"a, =1": "a, =1", "a\uff1b=1": "a\uff1b=1", "Zeile\nzwei; mehr": "Zeile\nzwei; mehr",
	} {
		if got := safeCell(text); got != want {
			t.Errorf("%q became %q, want %q", text, got, want)
		}
	}
}

func TestSafeAddresses(t *testing.T) {
	s := start(t, 1, tuesday, time.UTC)
	s.add(t, seen{at: tuesday.Add(-time.Hour)})
	f, err := s.LinkFile(t.Context(), ali, 1, Range{}, func(string) string { return "https://a;=1" })
	if err != nil {
		t.Fatal(err)
	}
	if got := lines(t, f); got[0][1] != "https://a;'=1" {
		t.Errorf("the address is %q", got[0][1])
	}
}

func TestDaysThatAFileCovers(t *testing.T) {
	berlin := zone(t, "Europe/Berlin")
	late := time.Date(2026, 12, 22, 23, 30, 0, 0, time.UTC) // already the 23rd in Berlin
	s := start(t, 1, late, berlin)
	for _, tc := range []struct {
		in          Range
		first, last string
	}{
		{Range{Name: Range24Hours}, "2026-12-22", "2026-12-23"},
		{Range{Name: Range7Days}, "2026-12-17", "2026-12-23"},
		{Range{}, "2026-11-24", "2026-12-23"},
		{Range{Name: Range90Days}, "2026-09-25", "2026-12-23"},
		{Range{Name: RangeCustom, From: "2026-10-01", To: "2026-10-25"}, "2026-10-01", "2026-10-25"},
		{Range{Name: RangeCustom, From: "2026-12-20", To: "2027-05-01"}, "2026-12-20", "2026-12-23"},
	} {
		for _, f := range []File{s.linkFile(t, 1, tc.in), s.overviewFile(t, ali, links.Filter{}, tc.in)} {
			wantText(t, tc.in.Name, f.First.Format(time.DateOnly)+" "+f.Last.Format(time.DateOnly), tc.first+" "+tc.last)
		}
	}
}

func TestWhoGetsTheFileOfALink(t *testing.T) {
	s := start(t, 2, tuesday, time.UTC)
	s.add(t, seen{link: 1, at: tuesday.Add(-time.Hour)}, seen{link: 2, at: tuesday.Add(-time.Hour)})
	exec(t, s.pool, "UPDATE links SET deleted_at = now() WHERE id = 2")
	for _, tc := range []struct {
		name  string
		actor users.User
		link  int64
		found bool
	}{
		{"the owner", ali, 1, true},
		{"an admin", admin, 1, true},
		{"someone else", sara, 1, false},
		{"the owner of a deleted link", ali, 2, false},
		{"an admin, for a deleted link", admin, 2, false},
		{"an admin, for an unknown link", admin, 99, false},
		{"nobody", users.User{}, 1, false},
	} {
		f, err := s.LinkFile(t.Context(), tc.actor, tc.link, Range{}, short)
		if tc.found && (err != nil || brief(lines(t, f)) != "12-22 link-1 1/1") ||
			!tc.found && (!errors.Is(err, users.ErrNotFound) || !reflect.DeepEqual(f, File{})) {
			t.Errorf("%s: %q, %v", tc.name, f.text(), err)
		}
		// A refused range must not tell that the link exists.
		f, err = s.LinkFile(t.Context(), tc.actor, tc.link, Range{Name: RangeCustom, From: "x"}, short)
		var problems users.FieldErrors
		if tc.found && (!errors.As(err, &problems) || problems["from"] == "" || problems["to"] == "") ||
			!tc.found && !errors.Is(err, users.ErrNotFound) || !reflect.DeepEqual(f, File{}) {
			t.Errorf("%s, with a refused range: %q, %v", tc.name, f.text(), err)
		}
	}
}

func TestWhoseLinksTheFileCovers(t *testing.T) {
	s := start(t, 4, tuesday, time.UTC)
	exec(t, s.pool, "UPDATE links SET user_id = $1 WHERE id = 2", sara.ID)
	exec(t, s.pool, "UPDATE links SET user_id = $1 WHERE id = 3", admin.ID)
	exec(t, s.pool, "UPDATE links SET deleted_at = now() WHERE id = 4")
	for link := range int64(4) {
		s.add(t, seen{link: link + 1, at: tuesday.Add(-time.Hour)})
	}
	const mine, theirs, admins = "12-22 link-1 1/1", "12-22 link-2 1/1", "12-22 link-3 1/1"
	for _, tc := range []struct {
		actor  users.User
		filter links.Filter
		want   string
	}{
		{ali, links.Filter{}, mine},
		{ali, links.Filter{Everyone: true}, mine},
		{ali, links.Filter{OwnerID: sara.ID}, mine},
		{sara, links.Filter{Everyone: true, OwnerID: ali.ID}, theirs},
		{users.User{}, links.Filter{Everyone: true}, ""},
		{admin, links.Filter{}, admins},
		{admin, links.Filter{OwnerID: ali.ID}, mine},
		{admin, links.Filter{OwnerID: 99}, ""},
		{admin, links.Filter{Everyone: true}, mine + ", " + theirs + ", " + admins},
	} {
		wantText(t, fmt.Sprintf("%s %+v", tc.actor.Name, tc.filter), brief(lines(t, s.overviewFile(t, tc.actor, tc.filter, Range{}))), tc.want)
	}
	f, err := s.OverviewFile(t.Context(), ali, links.Filter{}, Range{Name: RangeCustom, From: "2026-03-02", To: "2026-03-01"}, short)
	var problems users.FieldErrors
	if !errors.As(err, &problems) || problems["to"] == "" || !reflect.DeepEqual(f, File{}) {
		t.Errorf("a refused range: %q, %v", f.text(), err)
	}
}

func TestLinkDeletedWhileReadingItsFile(t *testing.T) {
	s := start(t, 1, tuesday, time.UTC)
	s.add(t, seen{at: tuesday.Add(-time.Hour)})
	reached := false
	f, err := s.hooked(t, func(ctx context.Context, sql string) context.Context {
		if strings.Contains(sql, fileQuery) {
			reached = true
			exec(t, s.pool, "UPDATE links SET deleted_at = now() WHERE id = 1")
		}
		return ctx
	}).LinkFile(t.Context(), ali, 1, Range{}, short)
	if !reached || !errors.Is(err, users.ErrNotFound) || !reflect.DeepEqual(f, File{}) {
		t.Errorf("reached: %t: %q, %v", reached, f.text(), err)
	}
}

// manyLines gives 200 links with long titles clicks on 50 days.
func manyLines(t *testing.T) *Service {
	t.Helper()
	s := start(t, 200, tuesday, time.UTC)
	exec(t, s.pool, "UPDATE links SET title = '=' || id || repeat('ü', 190), tags = ARRAY['summer', 'tag;' || id]")
	exec(t, s.pool, `INSERT INTO clicks (id, link_id, ts, country, device, browser, os, referrer_domain, is_qr, is_bot, visitor_hash)
		SELECT gen_random_uuid(), l.id, $1::timestamptz - day * interval '1 day', '', '', '', '', '', false, false, decode(md5(n::text), 'hex')
		FROM links l, generate_series(1, 50) day, generate_series(1, 1 + l.id % 3) n`, tuesday)
	return s
}

// The rows are written one by one, but the file must be what all of them together
// give.
func TestFileWithManyLines(t *testing.T) {
	s := manyLines(t)
	asked := Range{Name: Range90Days}
	p := asked.read(t, tuesday, time.UTC)
	rows, err := sqlc.New(s.pool).CountClicksPerLinkAndDay(t.Context(), sqlc.CountClicksPerLinkAndDayParams{
		OwnerID: &ali.ID, StartsAt: p.Starts[0], EndsAt: p.End, Days: p.Starts,
	})
	if err != nil {
		t.Fatal(err)
	}
	want := bytes.NewBufferString(utf8Mark)
	w := csv.NewWriter(want)
	_ = w.Write(columns)
	for _, row := range rows {
		_ = w.Write([]string{p.Starts[row.Position-1].Format(time.DateOnly), short(row.Slug), "'" + row.Title, "summer, " + row.Tags[1],
			row.OwnerName, fmt.Sprint(row.Clicks), fmt.Sprint(row.Visitors)})
	}
	w.Flush()
	got := s.overviewFile(t, ali, links.Filter{}, asked)
	if len(rows) != 200*50 || !bytes.Equal(got.text(), want.Bytes()) {
		t.Errorf("%d rows: the file has %d bytes, want %d", len(rows), len(got.text()), want.Len())
	}
}

// Holding all rows takes several times as much memory as the file.
func TestFileDoesNotHoldAllRows(t *testing.T) {
	s := manyLines(t)
	inUse := func() uint64 {
		runtime.GC()
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		return m.HeapAlloc
	}
	var before, atFirst uint64
	calls := 0
	before = inUse()
	f, err := s.OverviewFile(t.Context(), ali, links.Filter{}, Range{Name: Range90Days}, func(slug string) string {
		if calls++; calls == 1 { // nothing of the file is written yet
			atFirst = inUse()
		}
		return short(slug)
	})
	if err != nil || calls != 200*50 {
		t.Fatalf("%d rows, %v", calls, err)
	}
	if limit := uint64(len(f.text()) / 2); atFirst > before+limit {
		t.Errorf("%d bytes are held at the first row of a file of %d bytes", atFirst-before, len(f.text()))
	}
}

// brokenConn fails once it has read as many bytes as left allows, if it is on.
type brokenConn struct {
	net.Conn
	on   *atomic.Bool
	left *atomic.Int64
}

var errBroken = errors.New("the connection broke")

func (c brokenConn) Read(b []byte) (int, error) {
	if c.on.Load() && c.left.Load() <= 0 {
		return 0, errBroken
	}
	n, err := c.Conn.Read(b)
	if c.on.Load() {
		c.left.Add(int64(-n))
	}
	return n, err
}

// A file whose rows stop partway must not look complete.
func TestFileThatFails(t *testing.T) {
	s := start(t, 200, tuesday, time.UTC)
	exec(t, s.pool, `INSERT INTO clicks (id, link_id, ts, country, device, browser, os, referrer_domain, is_qr, is_bot, visitor_hash)
		SELECT gen_random_uuid(), l.id, $1::timestamptz - day * interval '1 day', '', '', '', '', '', false, false, '\x00112233445566778899aabbccddeeff'
		FROM links l, generate_series(1, 25) day`, tuesday)
	for _, allowed := range []int64{0, 100_000} { // the whole answer has about 300,000 bytes
		var on atomic.Bool
		var left atomic.Int64
		left.Store(allowed)
		config := s.pool.Config()
		config.ConnConfig.Tracer = hook(func(ctx context.Context, sql string) context.Context {
			if strings.Contains(sql, fileQuery) {
				on.Store(true)
			}
			return ctx
		})
		config.ConnConfig.DialFunc = func(ctx context.Context, network, address string) (net.Conn, error) {
			conn, err := (&net.Dialer{}).DialContext(ctx, network, address)
			return brokenConn{conn, &on, &left}, err
		}
		pool, err := pgxpool.NewWithConfig(t.Context(), config)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(pool.Close)
		broken := serviceOn(pool, tuesday, time.UTC)
		// The statement is known by now, so that what is read are its rows.
		if _, err := broken.OverviewFile(t.Context(), sara, links.Filter{}, Range{}, short); err != nil && allowed > 0 {
			t.Fatal(err)
		}
		f, err := broken.OverviewFile(t.Context(), ali, links.Filter{}, Range{}, short)
		if !errors.Is(err, errBroken) || !reflect.DeepEqual(f, File{}) || left.Load() > 0 {
			t.Errorf("after %d bytes: %d bytes in the file, %v", allowed, len(f.text()), err)
		}
	}
	if n := len(lines(t, s.overviewFile(t, ali, links.Filter{}, Range{}))); n != 200*25 {
		t.Errorf("the whole file has %d lines", n)
	}
}

func TestFileLeavesNoConnection(t *testing.T) {
	s := start(t, 1, tuesday, time.UTC)
	s.add(t, seen{at: tuesday.Add(-time.Hour)})
	s.linkFile(t, 1, Range{})
	s.overviewFile(t, ali, links.Filter{}, Range{})
	if n := s.pool.Stat().AcquiredConns(); n != 0 {
		t.Errorf("%d connections are still in use", n)
	}
}
