package links

import (
	"context"
	"strings"

	"penny/internal/db/sqlc"
	"penny/internal/users"
)

// PageSize is how many links one page of the list shows.
const PageSize = 25

// Statuses and sort orders of a list. The zero values mean any status, and the
// newest links first.
const (
	StatusActive   = "active"
	StatusDisabled = "disabled"
	StatusExpired  = "expired"

	SortOldest    = "oldest"
	SortTitle     = "title"
	SortTitleDesc = "title-desc"
	SortClicks    = "clicks" // most first
	SortClicksAsc = "clicks-asc"
)

// Filter says which links to list. Unknown values count as not set.
type Filter struct {
	Search string // part of a slug, title or destination
	Tag    string
	Status string
	Sort   string
	Page   int // from 1; a page past the end becomes the last one
	// Everyone and OwnerID are for admins who see all links. Other people always
	// get only their own links, and so do admins who set neither.
	Everyone bool
	OwnerID  int64
}

// Clean returns the filter as it is applied for this person.
func (f Filter) Clean(actor users.User) Filter {
	f.Search, f.Tag = searchable(f.Search), cleanTag(searchable(f.Tag))
	if f.Status != StatusActive && f.Status != StatusDisabled && f.Status != StatusExpired {
		f.Status = ""
	}
	switch f.Sort {
	case SortOldest, SortTitle, SortTitleDesc, SortClicks, SortClicksAsc:
	default:
		f.Sort = ""
	}
	f.Page = max(f.Page, 1)
	if !actor.SeesAllLinks() {
		f.Everyone, f.OwnerID = false, 0
	}
	if f.Everyone {
		f.OwnerID = 0
	}
	return f
}

// searchable drops what the database cannot search for.
func searchable(text string) string {
	return strings.TrimSpace(strings.ReplaceAll(strings.ToValidUTF8(text, ""), "\x00", ""))
}

// Owner is whose links the filter covers for this person, or nil for
// everyone's. Everything that covers several links must take their owner from
// here. The filter does not have to be clean.
func (f Filter) Owner(actor users.User) *int64 {
	f = f.Clean(actor)
	switch {
	case f.Everyone:
		return nil
	case f.OwnerID != 0:
		return &f.OwnerID
	default:
		return &actor.ID
	}
}

// Page is one page of a list.
type Page struct {
	Links  []Link
	Filter Filter // as it was applied
	Total  int    // links on all pages
	Pages  int    // at least 1
}

// List returns the links that match the filter and that this person may see.
func (s *Service) List(ctx context.Context, actor users.User, f Filter) (Page, error) {
	f = f.Clean(actor)
	now := s.now()
	total, err := s.queries.CountLinks(ctx, sqlc.CountLinksParams{
		OwnerID: f.Owner(actor), Search: f.Search, Tag: f.Tag, Status: f.Status, Now: now,
	})
	if err != nil {
		return Page{}, err
	}
	page := Page{Total: int(total), Pages: max(1, (int(total)+PageSize-1)/PageSize)}
	f.Page = min(f.Page, page.Pages)
	page.Filter = f

	rows, err := s.queries.ListLinks(ctx, sqlc.ListLinksParams{
		OwnerID: f.Owner(actor), Search: f.Search, Tag: f.Tag, Status: f.Status, Now: now, Sort: f.Sort,
		Skip: int64(f.Page-1) * PageSize, PageSize: PageSize,
	})
	if err != nil {
		return Page{}, err
	}
	page.Links = make([]Link, len(rows))
	for i, row := range rows {
		page.Links[i] = fromRow(row.Link, row.OwnerName)
	}
	return page, nil
}

// Tags returns every tag on the links that the filter's owner setting covers.
func (s *Service) Tags(ctx context.Context, actor users.User, f Filter) ([]string, error) {
	return s.queries.ListTags(ctx, f.Owner(actor))
}

// CountOwned returns how many links a user has, for an admin who sees all
// links.
func (s *Service) CountOwned(ctx context.Context, actor users.User, ownerID int64) (int, error) {
	if !actor.SeesAllLinks() {
		return 0, users.ErrNotFound
	}
	n, err := s.queries.CountLinks(ctx, sqlc.CountLinksParams{OwnerID: &ownerID})
	return int(n), err
}
