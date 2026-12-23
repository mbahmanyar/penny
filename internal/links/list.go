package links

import (
	"context"
	"strings"
	"time"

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

// MaxPageSize is the most links that ListAfter returns at once.
const MaxPageSize = 100

// Mark is a place in a list that is sorted from the newest link to the oldest:
// right after the link with this creation time and ID.
type Mark struct {
	CreatedAt time.Time
	ID        int64
}

// CheckList says what is wrong with what a program asks ListAfter for. Unlike a
// page, a program must learn that a filter does not exist.
func CheckList(status string, limit int) users.FieldErrors {
	problems := users.FieldErrors{}
	switch status {
	case "", StatusActive, StatusDisabled, StatusExpired:
	default:
		problems["status"] = "Choose active, disabled or expired."
	}
	if limit < 1 || limit > MaxPageSize {
		problems["limit"] = "Choose a whole number from 1 to 100."
	}
	return problems
}

// ListAfter returns the newest links after a mark, or from the start without
// one, that match the filter and that this person may see. The sort order and
// page of the filter have no effect. If more links follow, next is the mark to
// go on from. Links that are added meanwhile move nothing, because they come
// before every mark.
func (s *Service) ListAfter(ctx context.Context, actor users.User, f Filter, after *Mark, limit int) (list []Link, next *Mark, err error) {
	if problems := CheckList(f.Status, limit); len(problems) > 0 {
		return nil, nil, problems
	}
	f = f.Clean(actor)
	params := sqlc.ListLinksAfterParams{
		OwnerID: f.Owner(actor), Search: f.Search, Tag: f.Tag, Status: f.Status, Now: s.now(),
		PageSize: int64(limit) + 1, // one more shows whether there is a next page
	}
	if after != nil {
		params.AfterTime, params.AfterID = &after.CreatedAt, after.ID
	}
	rows, err := s.queries.ListLinksAfter(ctx, params)
	if err != nil {
		return nil, nil, err
	}
	if len(rows) > limit {
		rows = rows[:limit]
		last := rows[limit-1].Link
		next = &Mark{CreatedAt: last.CreatedAt, ID: last.ID}
	}
	list = make([]Link, len(rows))
	for i, row := range rows {
		list[i] = fromRow(row.Link, row.OwnerName)
	}
	return list, next, nil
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
