package analytics

import (
	"bytes"
	"context"
	"encoding/csv"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"penny/internal/db/sqlc"
	"penny/internal/links"
	"penny/internal/users"
)

// utf8Mark tells spreadsheets how to read letters outside ASCII.
const utf8Mark = "\xef\xbb\xbf"

var columns = []string{"day", "short_address", "title", "tags", "owner", "clicks", "unique_visitors"}

// File is a finished CSV file, with one line for each link and day with clicks.
type File struct {
	// First and Last are the start of the first and last day that it covers, in
	// the instance time zone.
	First, Last time.Time
	Content     []byte
}

// LinkFile returns the file of one link, under the rules of OfLink. short gives
// the full address of a slug.
func (s *Service) LinkFile(ctx context.Context, actor users.User, id int64, r Range, short func(slug string) string) (File, error) {
	return ofLink(ctx, s, actor, id, r, func(which sqlc.CountClicksParams, p Period) (File, error) {
		return s.file(ctx, which, p, short)
	})
}

// OverviewFile returns the file of all links that Overview covers, under its
// rules. short gives the full address of a slug.
func (s *Service) OverviewFile(ctx context.Context, actor users.User, filter links.Filter, r Range, short func(slug string) string) (File, error) {
	return ofLinks(s, actor, filter, r, func(which sqlc.CountClicksParams, p Period) (File, error) {
		return s.file(ctx, which, p, short)
	})
}

// file makes the whole file in memory. The database connection is free again
// when it returns, and a query that fails partway gives no file. Like read, it
// does not check who is asking.
func (s *Service) file(ctx context.Context, which sqlc.CountClicksParams, p Period, short func(slug string) string) (File, error) {
	days := p.days()
	rows, err := sqlc.New(s.pool).CountClicksPerLinkAndDay(ctx, sqlc.CountClicksPerLinkAndDayParams{
		LinkID: which.LinkID, OwnerID: which.OwnerID, Tag: which.Tag, StartsAt: p.Starts[0], EndsAt: p.End, Days: days,
	})
	if err != nil {
		return File{}, err
	}
	var content bytes.Buffer
	content.WriteString(utf8Mark)
	w := csv.NewWriter(&content)
	_ = w.Write(columns) // Error reports what goes wrong, here and below
	for _, row := range rows {
		_ = w.Write([]string{
			days[row.Position-1].Format(time.DateOnly), safeCell(short(row.Slug)), safeCell(row.Title),
			safeCell(strings.Join(row.Tags, ", ")), safeCell(row.OwnerName),
			strconv.FormatInt(row.Clicks, 10), strconv.FormatInt(row.Visitors, 10),
		})
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return File{}, err
	}
	return File{First: days[0], Last: days[len(days)-1], Content: content.Bytes()}, nil
}

// safeCell keeps a spreadsheet from running text as a formula. With some regional
// settings, a spreadsheet splits a file at ";" or a tab and not at ",". A ";", a
// tab or a line break within a text then starts a cell, so each such part counts
// like a text.
func safeCell(text string) string {
	var safe strings.Builder
	for text != "" {
		end := strings.IndexAny(text, ";\t\r\n") + 1
		if end == 0 {
			end = len(text)
		}
		if startsFormula(text[:end]) {
			safe.WriteByte('\'')
		}
		safe.WriteString(text[:end])
		text = text[end:]
	}
	return safe.String()
}

// startsFormula reports whether a spreadsheet may take a cell for a formula. It
// looks past white space and quotes, and knows the full-width forms of the signs.
func startsFormula(cell string) bool {
	cell = strings.TrimLeftFunc(cell, func(r rune) bool { return r == '"' || unicode.IsSpace(r) })
	first, _ := utf8.DecodeRuneInString(cell)
	return strings.ContainsRune("=+-@\uff1d\uff0b\uff0d\uff20", first)
}
