package links

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"testing"
	"time"

	"penny/internal/users"
)

func slugs(t *testing.T, s *Service, actor users.User, f Filter) []string {
	t.Helper()
	p, err := s.List(t.Context(), actor, f)
	if err != nil {
		t.Fatal(err)
	}
	list := []string{}
	for _, link := range p.Links {
		list = append(list, link.Slug)
	}
	return list
}

func TestPages(t *testing.T) {
	s, _, ali, _ := start(t)
	if p, err := s.List(t.Context(), ali, Filter{}); err != nil || p.Total != 0 || p.Pages != 1 || p.Filter.Page != 1 {
		t.Errorf("without links: %+v, %v", p, err)
	}
	if _, err := s.pool.Exec(t.Context(), `INSERT INTO links (user_id, slug, destination, created_at)
		SELECT $1, 'link-' || n, 'https://example.com', now() + n * interval '1 second' FROM generate_series(1, 60) n`, ali.ID); err != nil {
		t.Fatal(err)
	}
	for asked, want := range map[int]struct {
		page, links int
		first       string
	}{
		-1: {1, 25, "link-60"}, 0: {1, 25, "link-60"}, 1: {1, 25, "link-60"}, 2: {2, 25, "link-35"},
		3: {3, 10, "link-10"}, 4: {3, 10, "link-10"}, 1 << 60: {3, 10, "link-10"},
	} {
		p, err := s.List(t.Context(), ali, Filter{Page: asked})
		if err != nil {
			t.Fatal(err)
		}
		if p.Filter.Page != want.page || len(p.Links) != want.links || p.Links[0].Slug != want.first || p.Total != 60 || p.Pages != 3 {
			t.Errorf("page %d: page %d of %d with %d links from %s", asked, p.Filter.Page, p.Pages, len(p.Links), p.Links[0].Slug)
		}
	}
	if got := slugs(t, s, ali, Filter{Sort: SortOldest}); got[0] != "link-1" || got[24] != "link-25" {
		t.Errorf("oldest first: %v", got)
	}
}

func TestSearchFilterAndSort(t *testing.T) {
	s, _, ali, _ := start(t)
	create(t, s, ali, Input{Slug: "one", Title: "banana", Tags: "fruit, yellow"})
	create(t, s, ali, Input{Slug: "two", Title: "Apple 100%", Tags: "fruit"})
	three := create(t, s, ali, Input{Slug: "three", Destination: "https://example.com/Banana_Bread"})
	create(t, s, ali, Input{Slug: "gone", Title: "banana"})
	check(t, "disable", s.Disable(t.Context(), ali, three.ID, ""))
	if _, err := s.pool.Exec(t.Context(), "UPDATE links SET deleted_at = now() WHERE slug = 'gone'"); err != nil {
		t.Fatal(err)
	}

	for name, tc := range map[string]struct {
		filter Filter
		want   []string
	}{
		"everything":        {Filter{}, []string{"three", "two", "one"}},
		"title":             {Filter{Sort: SortTitle}, []string{"two", "one", "three"}},
		"title, descending": {Filter{Sort: SortTitleDesc}, []string{"one", "two", "three"}},
		"search":            {Filter{Search: " BANANA "}, []string{"three", "one"}},
		"search a slug":     {Filter{Search: "THR"}, []string{"three"}},
		"percent":           {Filter{Search: "%"}, []string{"two"}},
		"underscore":        {Filter{Search: "_"}, []string{"three"}},
		"no match":          {Filter{Search: "gone"}, []string{}},
		"odd characters":    {Filter{Search: "ban\x00ana\xff"}, []string{"three", "one"}},
		"tag":               {Filter{Tag: " Fruit "}, []string{"two", "one"}},
		"part of a tag":     {Filter{Tag: "fru"}, []string{}},
		"active":            {Filter{Status: StatusActive}, []string{"two", "one"}},
		"disabled":          {Filter{Status: StatusDisabled}, []string{"three"}},
		"unknown values":    {Filter{Status: "x", Sort: "y"}, []string{"three", "two", "one"}},
		"all together":      {Filter{Search: "a", Tag: "fruit", Status: StatusActive, Sort: SortTitle}, []string{"two", "one"}},
	} {
		if got := slugs(t, s, ali, tc.filter); !slices.Equal(got, tc.want) {
			t.Errorf("%s: got %v, want %v", name, got, tc.want)
		}
	}
}

func TestClicksInTheList(t *testing.T) {
	s, admin, ali, sara := start(t)
	setClicks := func(slug string, clicks int) {
		t.Helper()
		if _, err := s.pool.Exec(t.Context(), "UPDATE links SET click_count = $2 WHERE slug = $1", slug, clicks); err != nil {
			t.Fatal(err)
		}
	}
	for _, slug := range []string{"one", "two", "three", "four", "five"} { // the newest last
		create(t, s, ali, Input{Slug: slug, Title: "Title of " + slug, Tags: map[string]string{"two": "summer", "four": "summer", "five": "summer"}[slug]})
	}
	create(t, s, sara, Input{Slug: "saras", Tags: "summer"})
	setClicks("two", 100)
	setClicks("three", 9)
	setClicks("four", 9)
	setClicks("saras", 50)
	four, err := s.List(t.Context(), ali, Filter{Search: "four"})
	check(t, "search", err)
	check(t, "disable", s.Disable(t.Context(), ali, four.Links[0].ID, ""))

	for _, tc := range []struct {
		name   string
		actor  users.User
		filter Filter
		want   []string
	}{
		{"most", ali, Filter{Sort: SortClicks}, []string{"two", "four", "three", "five", "one"}},
		{"fewest", ali, Filter{Sort: SortClicksAsc}, []string{"five", "one", "four", "three", "two"}},
		{"most, with a search", ali, Filter{Sort: SortClicks, Search: "of t"}, []string{"two", "three"}},
		{"fewest, with a search", ali, Filter{Sort: SortClicksAsc, Search: "of t"}, []string{"three", "two"}},
		{"most, with a tag", ali, Filter{Sort: SortClicks, Tag: "summer"}, []string{"two", "four", "five"}},
		{"fewest, with a tag", ali, Filter{Sort: SortClicksAsc, Tag: "summer"}, []string{"five", "four", "two"}},
		{"most, active", ali, Filter{Sort: SortClicks, Status: StatusActive}, []string{"two", "three", "five", "one"}},
		{"fewest, all together", ali, Filter{Sort: SortClicksAsc, Status: StatusActive, Tag: "summer", Search: "title"}, []string{"five", "two"}},
		{"most, everyone", admin, Filter{Sort: SortClicks, Tag: "summer", Everyone: true}, []string{"two", "saras", "four", "five"}},
		{"unknown order", ali, Filter{Sort: "clicks-desc"}, []string{"five", "four", "three", "two", "one"}},
	} {
		if got := slugs(t, s, tc.actor, tc.filter); !slices.Equal(got, tc.want) {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}

	p, err := s.List(t.Context(), ali, Filter{})
	check(t, "list", err)
	want := map[string]int64{"one": 0, "two": 100, "three": 9, "four": 9, "five": 0}
	for _, link := range p.Links {
		if link.Clicks != want[link.Slug] {
			t.Errorf("%s has %d clicks, want %d", link.Slug, link.Clicks, want[link.Slug])
		}
	}
}

// Every link is on exactly one page, also when many have the same number of
// clicks and were created at the same moment.
func TestPagesByClicks(t *testing.T) {
	s, _, ali, _ := start(t)
	if _, err := s.pool.Exec(t.Context(), `INSERT INTO links (user_id, slug, destination, click_count, created_at)
		SELECT $1, 'link-' || n, 'https://example.com', n % 3, '2026-12-22' FROM generate_series(1, 60) n`, ali.ID); err != nil {
		t.Fatal(err)
	}
	for sort, first := range map[string]string{SortClicks: "link-59", SortClicksAsc: "link-60"} {
		seen := map[string]bool{}
		for number := 1; number <= 3; number++ {
			got := slugs(t, s, ali, Filter{Sort: sort, Page: number})
			if number == 1 && got[0] != first {
				t.Errorf("%s: %s comes first, want %s", sort, got[0], first)
			}
			for _, slug := range got {
				if seen[slug] {
					t.Errorf("%s: %s is on two pages", sort, slug)
				}
				seen[slug] = true
			}
		}
		if len(seen) != 60 {
			t.Errorf("%s: %d links on all pages", sort, len(seen))
		}
	}
}

func TestLongListIsFast(t *testing.T) {
	s, _, ali, _ := start(t)
	if _, err := s.pool.Exec(t.Context(), `INSERT INTO links (user_id, slug, destination, title, tags)
		SELECT $1, 'link-' || n, 'https://example.com/' || repeat('x', 1000) || n, 'Title ' || n, ARRAY['tag' || n % 50]
		FROM generate_series(1, 1000) n`, ali.ID); err != nil {
		t.Fatal(err)
	}
	began := time.Now()
	if got := slugs(t, s, ali, Filter{Search: "777", Sort: SortTitle}); len(got) != 1 {
		t.Errorf("got %v", got)
	}
	if took := time.Since(began); took > 500*time.Millisecond {
		t.Errorf("took %s", took)
	}
}

// follow reads a list from its start, page after page. Between two pages it
// calls meanwhile, if there is one.
func follow(t *testing.T, s *Service, actor users.User, f Filter, limit int, meanwhile func(page int)) []string {
	t.Helper()
	got := []string{}
	var after *Mark
	for page := 1; ; page++ {
		list, next, err := s.ListAfter(t.Context(), actor, f, after, limit)
		if err != nil {
			t.Fatal(err)
		}
		for _, link := range list {
			got = append(got, link.Slug)
		}
		switch {
		case next == nil:
			return got
		case len(list) != limit:
			t.Fatalf("page %d has %d links, want %d", page, len(list), limit)
		}
		if meanwhile != nil {
			meanwhile(page)
		}
		after = next
	}
}

func TestListAfterIsNewestFirst(t *testing.T) {
	s, _, ali, sara := start(t)
	if list, next, err := s.ListAfter(t.Context(), ali, Filter{}, nil, PageSize); err != nil || len(list) != 0 || next != nil {
		t.Errorf("without links: %v, %v, %v", list, next, err)
	}
	// Seven links share each creation time, and a higher ID does not mean newer.
	if _, err := s.pool.Exec(t.Context(), `INSERT INTO links (user_id, slug, destination, click_count, created_at)
		SELECT $1, 'link-' || n, 'https://example.com', n, '2026-12-22 10:00:00.123456Z'::timestamptz - (n / 7) * interval '1 microsecond'
		FROM generate_series(1, 60) n`, ali.ID); err != nil {
		t.Fatal(err)
	}
	create(t, s, sara, Input{Slug: "saras"})
	var want []string
	if err := s.pool.QueryRow(t.Context(), "SELECT array_agg(slug ORDER BY created_at DESC, id DESC) FROM links WHERE user_id = $1",
		ali.ID).Scan(&want); err != nil {
		t.Fatal(err)
	}
	if want[0] != "link-6" || want[6] != "link-13" {
		t.Fatalf("the links are not as this test needs them: %v", want)
	}
	for _, limit := range []int{1, 2, 7, PageSize, 59, 60, 61, 100} {
		if got := follow(t, s, ali, Filter{}, limit, nil); !slices.Equal(got, want) {
			t.Errorf("pages of %d:\ngot  %v\nwant %v", limit, got, want)
		}
	}
	// A page that is full and the last says so.
	if list, next, err := s.ListAfter(t.Context(), ali, Filter{}, nil, 60); err != nil || len(list) != 60 || next != nil {
		t.Errorf("all on one page: %d links, next %v, %v", len(list), next, err)
	}
	list, next, err := s.ListAfter(t.Context(), ali, Filter{Sort: SortOldest, Page: 3}, nil, 59)
	if err != nil || len(list) != 59 || next == nil || next.ID != list[58].ID || !next.CreatedAt.Equal(list[58].CreatedAt) {
		t.Fatalf("all but one: %d links, next %v, %v", len(list), next, err)
	}
	if list[0].Slug != "link-6" || list[0].Clicks != 6 || list[0].OwnerID != ali.ID || list[0].OwnerName != "Ali" {
		t.Errorf("first link: %+v", list[0])
	}
}

func TestListAfterFiltersLikeList(t *testing.T) {
	s, admin, ali, _ := start(t)
	atFixedTime(s)
	for i := range 24 { // every combination of three titles, two tags, four states
		link := create(t, s, ali, Input{Slug: fmt.Sprintf("Link-%d", i), Title: []string{"Banana", "100% apple", ""}[i%3],
			Destination: []string{"", "https://example.com/BANANA_bread"}[i/12], Tags: []string{"fruit, sale", "Sale"}[i/3%2]})
		var err error
		switch i / 6 {
		case 1:
			err = s.Disable(t.Context(), ali, link.ID, "")
		case 2:
			_, err = s.pool.Exec(t.Context(), "UPDATE links SET expires_at = $2 WHERE id = $1", link.ID, fixedNow)
		case 3:
			if err = s.Disable(t.Context(), admin, link.ID, "Old offer"); err == nil {
				_, err = s.pool.Exec(t.Context(), "UPDATE links SET expires_at = $2 WHERE id = $1", link.ID, fixedNow)
			}
		}
		check(t, "prepare", err)
	}
	gone := create(t, s, ali, Input{Slug: "gone", Title: "banana", Tags: "fruit"})
	check(t, "delete", s.Delete(t.Context(), ali, gone.ID))

	found := map[int]bool{}
	for _, search := range []string{"", " bANana ", "LINK-1", "%", "_", "ban\x00ana\xff", "gone", "example.com"} {
		for _, tag := range []string{"", " Fruit ", "sale", "fru"} {
			for _, status := range []string{"", StatusActive, StatusDisabled, StatusExpired} {
				f := Filter{Search: search, Tag: tag, Status: status}
				want := slugs(t, s, ali, f)
				if got := follow(t, s, ali, f, 5, nil); !slices.Equal(got, want) {
					t.Errorf("%+v:\ngot  %v\nwant %v", f, got, want)
				}
				found[len(want)] = true
			}
		}
	}
	if !found[0] || !found[24] || len(found) < 5 {
		t.Errorf("the filters hardly differ: %v", found)
	}
}

// Links that are there the whole time come exactly once, whatever happens to
// the others (SC-006).
func TestListAfterWhileLinksChange(t *testing.T) {
	s, _, ali, _ := start(t)
	if _, err := s.pool.Exec(t.Context(), `INSERT INTO links (user_id, slug, destination, title, created_at)
		SELECT $1, 'link-' || n, 'https://example.com', 'Title ' || n, now() - interval '1 hour' + (n / 10) * interval '1 second'
		FROM generate_series(1, 1000) n`, ali.ID); err != nil {
		t.Fatal(err)
	}
	const lastPage = 40
	touched := map[string]bool{}
	got := follow(t, s, ali, Filter{Status: StatusActive}, PageSize, func(page int) {
		create(t, s, ali, Input{Slug: fmt.Sprintf("new-%d", page)})
		// One link that was already read, the last one read, and one still to come.
		for i, n := range []int{1001 - page*PageSize + 5, 1001 - page*PageSize, 3 * page} {
			slug := fmt.Sprintf("link-%d", n)
			touched[slug] = true
			statement := "UPDATE links SET deleted_at = now() WHERE slug = $1"
			if (page+i)%2 == 0 {
				statement = "UPDATE links SET disabled_at = now(), title = 'Changed' WHERE slug = $1"
			}
			if _, err := s.pool.Exec(t.Context(), statement, slug); err != nil {
				t.Fatal(err)
			}
		}
	})
	seen := map[string]int{}
	for _, slug := range got {
		seen[slug]++
	}
	for n := range 1000 {
		slug := fmt.Sprintf("link-%d", n+1)
		if seen[slug] > 1 || seen[slug] == 0 && !touched[slug] {
			t.Errorf("%s came %d times", slug, seen[slug])
		}
	}
	if len(touched) < lastPage {
		t.Errorf("only %d links were changed", len(touched))
	}

	// With nothing but additions, the list is the one from the start.
	want := follow(t, s, ali, Filter{}, 100, nil)
	got = follow(t, s, ali, Filter{}, 100, func(page int) { create(t, s, ali, Input{Slug: fmt.Sprintf("newer-%d", page)}) })
	if !slices.Equal(got, want) || len(want) < 900 {
		t.Errorf("%d links while others were added, want %d", len(got), len(want))
	}
}

func TestListAfterRefusesWhatItDoesNotKnow(t *testing.T) {
	s, _, ali, _ := start(t)
	create(t, s, ali, Input{})
	for _, tc := range []struct {
		status string
		limit  int
		want   []string
	}{
		{"", 1, nil}, {StatusActive, 100, nil}, {StatusDisabled, 25, nil}, {StatusExpired, 25, nil},
		{"", 0, []string{"limit"}}, {"", 101, []string{"limit"}}, {"", -1, []string{"limit"}},
		{"held", 25, []string{"status"}}, {"Active", 25, []string{"status"}}, {"x", 0, []string{"limit", "status"}},
	} {
		list, next, err := s.ListAfter(t.Context(), ali, Filter{Status: tc.status}, nil, tc.limit)
		var problems users.FieldErrors
		errors.As(err, &problems)
		if got := slices.Sorted(maps.Keys(problems)); !slices.Equal(got, tc.want) || (err == nil) != (tc.want == nil) {
			t.Errorf("%q, %d: %v", tc.status, tc.limit, err)
		}
		if err != nil && (list != nil || next != nil) {
			t.Errorf("%q, %d: links came with the problems", tc.status, tc.limit)
		}
		if got := CheckList(tc.status, tc.limit); !maps.Equal(got, problems) {
			t.Errorf("%q, %d: CheckList says %v", tc.status, tc.limit, got)
		}
	}
}

func TestListAfterShowsOnlyWhatMayBeSeen(t *testing.T) {
	s, admin, ali, _ := start(t)
	oldest := create(t, s, admin, Input{Slug: "mine-1", Tags: "sale"})
	theirs := create(t, s, ali, Input{Slug: "alis", Tags: "sale"})
	create(t, s, admin, Input{Slug: "mine-2", Tags: "sale"})
	last := time.Date(9999, 12, 31, 0, 0, 0, 0, time.UTC)
	for name, tc := range map[string]struct {
		after *Mark
		want  []string
	}{
		"from the start":         {nil, []string{"mine-2", "mine-1"}},
		"after someone's link":   {&Mark{theirs.CreatedAt, theirs.ID}, []string{"mine-1"}},
		"after the oldest":       {&Mark{oldest.CreatedAt, oldest.ID}, []string{}},
		"after a time to come":   {&Mark{last, 1 << 62}, []string{"mine-2", "mine-1"}},
		"after a time long gone": {&Mark{time.Date(1, 1, 1, 0, 0, 0, 0, time.UTC), -5}, []string{}},
	} {
		for _, f := range []Filter{{}, {Everyone: true}, {OwnerID: ali.ID}, {Everyone: true, OwnerID: ali.ID, Tag: "sale"}} {
			list, _, err := s.ListAfter(t.Context(), ownOnly(admin), f, tc.after, PageSize)
			got := []string{}
			for _, link := range list {
				got = append(got, link.Slug)
			}
			if err != nil || !slices.Equal(got, tc.want) {
				t.Errorf("%s, %+v: %v, %v", name, f, got, err)
			}
		}
	}
	if got := follow(t, s, ali, Filter{Everyone: true, OwnerID: admin.ID}, 1, nil); !slices.Equal(got, []string{"alis"}) {
		t.Errorf("a user sees %v", got)
	}
	if got := follow(t, s, admin, Filter{Everyone: true}, 1, nil); !slices.Equal(got, []string{"mine-2", "alis", "mine-1"}) {
		t.Errorf("an admin without the mark sees %v", got)
	}
}
