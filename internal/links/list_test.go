package links

import (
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
