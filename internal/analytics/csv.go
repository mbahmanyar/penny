package analytics

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/csv"
	"errors"
	"io"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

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
	// compressed is the text. Many files can wait at one time for visitors with
	// slow connections, and compressed, each takes a fraction of the memory.
	compressed []byte
}

// WriteTo sends the text of the file.
func (f File) WriteTo(w io.Writer) (int64, error) {
	text, err := gzip.NewReader(bytes.NewReader(f.compressed))
	if err != nil {
		return 0, err
	}
	return io.Copy(w, text) //nolint:gosec // Penny compressed it itself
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
	var compressed bytes.Buffer // writing to it never fails
	content, err := gzip.NewWriterLevel(&compressed, gzip.BestSpeed)
	if err != nil {
		return File{}, err
	}
	_, _ = io.WriteString(content, utf8Mark)
	w := csv.NewWriter(content)
	_ = w.Write(columns) // Error reports what goes wrong, here and below
	line := func(row sqlc.CountClicksPerLinkAndDayRow) {
		_ = w.Write([]string{
			days[row.Position-1].Format(time.DateOnly), safeCell(short(row.Slug)), safeCell(row.Title),
			safeCell(strings.Join(row.Tags, ", ")), safeCell(row.OwnerName),
			strconv.FormatInt(row.Clicks, 10), strconv.FormatInt(row.Visitors, 10),
		})
	}
	err = s.take(ctx, func(tx pgx.Tx) error {
		// It returns no rows, because each goes to line.
		_, err := sqlc.New(oneByOne{tx, line}).CountClicksPerLinkAndDay(ctx, sqlc.CountClicksPerLinkAndDayParams{
			LinkID: which.LinkID, OwnerID: which.OwnerID, Tag: which.Tag, StartsAt: p.Starts[0], EndsAt: p.End, Days: days,
		})
		return err
	})
	if err != nil {
		return File{}, err
	}
	w.Flush()
	if err := errors.Join(w.Error(), content.Close()); err != nil {
		return File{}, err
	}
	return File{First: days[0], Last: days[len(days)-1], compressed: compressed.Bytes()}, nil
}

// oneByOne gives each line of a file to line as it arrives. The functions of sqlc
// can only return all rows together, which takes several times the memory of the
// file. Only CountClicksPerLinkAndDay may use it.
type oneByOne struct {
	sqlc.DBTX
	line func(sqlc.CountClicksPerLinkAndDayRow)
}

// Query returns the rows after the last one was read, with the error if there
// was one.
func (o oneByOne) Query(ctx context.Context, query string, args ...any) (pgx.Rows, error) {
	rows, err := o.DBTX.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		row, err := pgx.RowToStructByPos[sqlc.CountClicksPerLinkAndDayRow](rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		o.line(row)
	}
	return rows, nil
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
