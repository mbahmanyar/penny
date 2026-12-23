package analytics

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"penny/internal/links"
	"penny/internal/users"
)

// startWithPeople returns a service in which Ali, Sara and the admin all have
// links with clicks by people and by bots: Ali has link 1, 2 and the deleted 3,
// Sara has link 4, and the admin link 5. One visitor opened all of them.
func startWithPeople(t *testing.T) *Service {
	t.Helper()
	s := start(t, 5, tuesday, time.UTC)
	exec(t, s.pool, "UPDATE users SET name = 'Ali' WHERE id = $1", ali.ID)
	exec(t, s.pool, "UPDATE users SET password_hash = 'x' WHERE id = $1", admin.ID) // only active admins remove people
	exec(t, s.pool, "UPDATE links SET user_id = $1 WHERE id = 4", sara.ID)
	exec(t, s.pool, "UPDATE links SET user_id = $1 WHERE id = 5", admin.ID)
	exec(t, s.pool, "UPDATE links SET tags = '{summer}'")
	today, yesterday := tuesday.Add(-time.Hour), tuesday.Add(-25*time.Hour)
	everyone, extra := []byte("everyone"), []byte("extra")
	for id, country := range []string{"DE", "DE", "DE", "FR", "AT"} {
		link := int64(id + 1)
		s.add(t, seen{link: link, at: today, country: country, visitor: everyone}, seen{link: link, at: today, bot: true})
	}
	s.add(t,
		seen{link: 1, at: today, country: "DE", qr: true, visitor: extra},
		// The same person has another mark on another day.
		seen{link: 1, at: yesterday, country: "DE", visitor: []byte("yesterday")},
		seen{link: 3, at: today, country: "DE", visitor: extra},
		seen{link: 4, at: today, country: "FR", visitor: []byte("sara's")},
	)
	// The totals that the recorder keeps, and of link 2 one from before its old
	// clicks were deleted by hand.
	exec(t, s.pool, `UPDATE links l SET click_count = (SELECT count(*) FROM clicks c WHERE c.link_id = l.id AND NOT c.is_bot)`)
	exec(t, s.pool, "UPDATE links SET click_count = 40 WHERE id = 2")
	exec(t, s.pool, "UPDATE links SET deleted_at = now() WHERE id = 3")
	return s
}

// adminsKey is the admin as an API key lets them act.
var adminsKey = users.User{ID: admin.ID, Name: "The admin's key", Role: users.RoleAdmin, OwnLinksOnly: true}

// Whatever a user or an admin's key asks for, the overview and its file are
// exactly those of their own links.
func TestUsersAndKeysGetOnlyTheirOwnFigures(t *testing.T) {
	s := startWithPeople(t)
	for _, tc := range []struct {
		who     users.User
		tops    string
		bots    int64
		country string
		file    string
	}{
		{ali, "link-1 3, link-2 1", 2, "Germany 4", "12-21 link-1 1/1, 12-22 link-1 2/2, 12-22 link-2 1/1"},
		{sara, "link-4 2", 1, "France 2", "12-22 link-4 2/2"},
		{adminsKey, "link-5 1", 1, "Austria 1", "12-22 link-5 1/1"},
	} {
		for _, tag := range []string{"", "summer"} {
			own, ownFile := s.overview(t, tc.who, links.Filter{Tag: tag}, Range{}), s.overviewFile(t, tc.who, links.Filter{Tag: tag}, Range{})
			wantText(t, tc.who.Name, top(own), tc.tops)
			wantText(t, tc.who.Name, names(own.Countries), tc.country)
			wantText(t, tc.who.Name, brief(lines(t, ownFile)), tc.file)
			if own.Bots != tc.bots {
				t.Errorf("%s: %d clicks by bots, want %d", tc.who.Name, own.Bots, tc.bots)
			}
			for _, f := range []links.Filter{
				{Everyone: true}, {OwnerID: ali.ID}, {OwnerID: sara.ID}, {OwnerID: admin.ID}, {OwnerID: 99}, {OwnerID: -1},
				{Everyone: true, OwnerID: admin.ID},
			} {
				f.Tag = tag
				if got := s.overview(t, tc.who, f, Range{}); !reflect.DeepEqual(got, own) {
					t.Errorf("%s, %+v: got %+v, want %+v", tc.who.Name, f, got, own)
				}
				if got := s.overviewFile(t, tc.who, f, Range{}); !reflect.DeepEqual(got, ownFile) {
					t.Errorf("%s, %+v: the file is %q, want %q", tc.who.Name, f, got.Content, ownFile.Content)
				}
			}
		}
	}
}

func TestAdminsChooseWhoseFigures(t *testing.T) {
	s := startWithPeople(t)
	const alis, saras, admins = "12-22 link-1 2/2, 12-22 link-2 1/1", "12-22 link-4 2/2", "12-22 link-5 1/1"
	for _, tc := range []struct {
		filter   links.Filter
		tops     string
		visitors int64
		file     string
	}{
		{links.Filter{}, "link-5 1", 1, admins},
		{links.Filter{OwnerID: admin.ID}, "link-5 1", 1, admins},
		{links.Filter{OwnerID: ali.ID}, "link-1 3, link-2 1", 3, "12-21 link-1 1/1, " + alis},
		{links.Filter{OwnerID: sara.ID, Tag: "summer"}, "link-4 2", 2, saras},
		// The visitor of every link counts once a day.
		{links.Filter{Everyone: true}, "link-1 3, link-4 2, link-2 1, link-5 1", 4, "12-21 link-1 1/1, " + alis + ", " + saras + ", " + admins},
		{links.Filter{OwnerID: 99}, "", 0, ""},
		{links.Filter{OwnerID: ali.ID, Tag: "winter"}, "", 0, ""},
	} {
		got := s.overview(t, admin, tc.filter, Range{})
		if wantText(t, "top links", top(got), tc.tops); got.Visitors != tc.visitors {
			t.Errorf("%+v: %d visitors, want %d", tc.filter, got.Visitors, tc.visitors)
		}
		wantText(t, "file", brief(lines(t, s.overviewFile(t, admin, tc.filter, Range{}))), tc.file)
	}
}

// An admin gets what the owner gets. For everyone else, and for an admin's key,
// the link does not exist.
func TestFiguresAndFileOfSomeoneElsesLink(t *testing.T) {
	s := startWithPeople(t)
	for _, tc := range []struct {
		link          int64
		owner, nobody users.User
		clicks        int64
	}{
		{1, ali, sara, 3}, {4, sara, ali, 2}, {5, admin, ali, 1},
		{1, ali, adminsKey, 3}, {4, sara, adminsKey, 2}, {5, adminsKey, ali, 1},
	} {
		own, err := s.OfLink(t.Context(), tc.owner, tc.link, Range{})
		if err != nil || own.Clicks != tc.clicks {
			t.Fatalf("link %d: %d clicks, %v", tc.link, own.Clicks, err)
		}
		ownFile, err := s.LinkFile(t.Context(), tc.owner, tc.link, Range{}, short)
		if err != nil || clicksIn(t, lines(t, ownFile)) != tc.clicks {
			t.Fatalf("link %d: the file is %q, %v", tc.link, ownFile.Content, err)
		}
		if got, err := s.OfLink(t.Context(), admin, tc.link, Range{}); err != nil || !reflect.DeepEqual(got, own) {
			t.Errorf("link %d: the admin gets %+v, %v, want %+v", tc.link, got, err, own)
		}
		if got, err := s.LinkFile(t.Context(), admin, tc.link, Range{}, short); err != nil || !reflect.DeepEqual(got, ownFile) {
			t.Errorf("link %d: the admin gets the file %q, %v, want %q", tc.link, got.Content, err, ownFile.Content)
		}
		if got, err := s.OfLink(t.Context(), tc.nobody, tc.link, Range{}); !errors.Is(err, users.ErrNotFound) || !reflect.DeepEqual(got, Figures{}) {
			t.Errorf("link %d: %s gets %+v, %v", tc.link, tc.nobody.Name, got, err)
		}
		if got, err := s.LinkFile(t.Context(), tc.nobody, tc.link, Range{}, short); !errors.Is(err, users.ErrNotFound) || !reflect.DeepEqual(got, File{}) {
			t.Errorf("link %d: %s gets the file %q, %v", tc.link, tc.nobody.Name, got.Content, err)
		}
	}
}

func TestClicksMoveWithTheLinksOfARemovedUser(t *testing.T) {
	s := startWithPeople(t)
	stored := func() (text string) {
		t.Helper()
		if err := s.pool.QueryRow(t.Context(), `SELECT (SELECT string_agg(c::text, ' ' ORDER BY id) FROM clicks c)
			|| (SELECT string_agg(id || ': ' || click_count, ', ' ORDER BY id) FROM links)`).Scan(&text); err != nil {
			t.Fatal(err)
		}
		return text
	}
	ofLink := func(id int64) Figures {
		t.Helper()
		f, err := s.OfLink(t.Context(), admin, id, Range{})
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	all := links.Filter{Everyone: true}
	before, one, two := stored(), ofLink(1), ofLink(2)
	everyones, everyonesFile := s.overview(t, admin, all, Range{}), lines(t, s.overviewFile(t, admin, all, Range{}))
	saras := s.overview(t, sara, links.Filter{}, Range{})

	if err := users.NewService(s.pool, time.UTC).RemoveUser(t.Context(), admin, ali.ID); err != nil {
		t.Fatal(err)
	}

	if after := stored(); after != before {
		t.Errorf("the clicks or totals changed from\n%s\nto\n%s", before, after)
	}
	own := s.overview(t, admin, links.Filter{}, Range{})
	wantText(t, "the admin's top links", top(own), "link-1 3, link-2 1, link-5 1")
	if own.Clicks != 5 || own.Visitors != 3 || own.Bots != 3 || own.FromQR != 1 {
		t.Errorf("%d clicks, %d visitors, %d by bots and %d scans, want 5, 3, 3 and 1", own.Clicks, own.Visitors, own.Bots, own.FromQR)
	}
	if !reflect.DeepEqual(ofLink(1), one) || !reflect.DeepEqual(ofLink(2), two) {
		t.Error("the figures of a link changed")
	}
	if got := s.overview(t, admin, all, Range{}); !reflect.DeepEqual(got, everyones) {
		t.Errorf("everyone's figures are %+v, want %+v", got, everyones)
	}
	if got := s.overview(t, sara, links.Filter{}, Range{}); !reflect.DeepEqual(got, saras) {
		t.Errorf("Sara's figures are %+v, want %+v", got, saras)
	}

	// In a file, only the name of the owner changes.
	moved := 0
	for _, line := range everyonesFile {
		if line[4] == "Ali" {
			line[4], moved = "Admin", moved+1
		}
	}
	if got := lines(t, s.overviewFile(t, admin, all, Range{})); moved != 3 || !reflect.DeepEqual(got, everyonesFile) {
		t.Errorf("the lines are %q, want %q", got, everyonesFile)
	}
	wantText(t, "the admin's file", brief(lines(t, s.overviewFile(t, admin, links.Filter{}, Range{}))),
		"12-21 link-1 1/1, 12-22 link-1 2/2, 12-22 link-2 1/1, 12-22 link-5 1/1")
	file, err := s.LinkFile(t.Context(), admin, 1, Range{}, short)
	if err != nil {
		t.Fatal(err)
	}
	if got := lines(t, file); len(got) != 2 || got[0][4] != "Admin" {
		t.Errorf("the lines of a moved link are %q", got)
	}

	// Nothing is left with the person who is gone.
	wantText(t, "the removed person", top(s.overview(t, admin, links.Filter{OwnerID: ali.ID}, Range{})), "")
	if _, err := s.OfLink(t.Context(), ali, 1, Range{}); !errors.Is(err, users.ErrNotFound) {
		t.Errorf("the removed person asks for their old link: %v", err)
	}

	// The list has the total since counting began.
	page, err := s.links.List(t.Context(), admin, links.Filter{Sort: links.SortClicks})
	if err != nil {
		t.Fatal(err)
	}
	totals := map[string]int64{}
	for _, l := range page.Links {
		totals[l.Slug] = l.Clicks
	}
	if want := map[string]int64{"link-1": 3, "link-2": 40, "link-5": 1}; !reflect.DeepEqual(totals, want) {
		t.Errorf("the list has %v, want %v", totals, want)
	}
}
