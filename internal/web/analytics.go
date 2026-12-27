package web

import (
	"cmp"
	"errors"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"penny/internal/analytics"
	"penny/internal/links"
	"penny/internal/users"
)

// askedRange is the range that the address of a page asks for.
func askedRange(c *gin.Context) analytics.Range {
	return analytics.Range{Name: c.Query("range"), From: c.Query("from"), To: c.Query("to")}
}

type overviewData struct {
	Filter links.Filter // as it was applied
	Actor  users.User   // who is looking
	Owners []users.User
	Tags   []string
	Stats  figuresSection
}

// overview shows the figures of the chosen links together.
func (s *Server) overview(c *gin.Context) {
	actor, _ := currentUser(c)
	filter := overviewFilter(c)
	figures, err := s.analytics.Overview(c.Request.Context(), actor, filter, askedRange(c))
	s.renderOverview(c, filter, figures, err)
}

// overviewFile sends the clicks on the chosen links as a file.
func (s *Server) overviewFile(c *gin.Context) {
	actor, _ := currentUser(c)
	filter := overviewFilter(c)
	file, err := s.analytics.OverviewFile(c.Request.Context(), actor, filter, askedRange(c), s.shortAddress)
	if err != nil {
		s.renderOverview(c, filter, analytics.Figures{}, err)
		return
	}
	sendFile(c, "penny", file)
}

// linkFile sends the clicks on one link as a file.
func (s *Server) linkFile(c *gin.Context) {
	link, ok := s.pathLink(c)
	if !ok {
		return
	}
	actor, _ := currentUser(c)
	file, err := s.analytics.LinkFile(c.Request.Context(), actor, link.ID, askedRange(c), s.shortAddress)
	var problems users.FieldErrors
	switch {
	case errors.As(err, &problems):
		s.renderLinkPage(c, http.StatusUnprocessableEntity, link, form{Values: url.Values{}})
	case err != nil:
		s.refused(c, err)
	default:
		sendFile(c, link.Slug, file)
	}
}

// sendFile sends a finished file as a download, named after what it is about
// and the days that it covers.
func sendFile(c *gin.Context, about string, f analytics.File) {
	// Slugs contain only a-z, 0-9, - and _, so the name needs no quoting.
	name := about + "-clicks-" + f.First.Format(time.DateOnly) + "-to-" + f.Last.Format(time.DateOnly) + ".csv"
	c.Header("Content-Disposition", `attachment; filename="`+name+`"`)
	c.Header("Content-Type", "text/csv; charset=utf-8")
	c.Status(http.StatusOK)
	_, _ = f.WriteTo(c.Writer) // fails only if the visitor has left
}

// overviewFilter is the filter in the address, as it is applied.
func overviewFilter(c *gin.Context) links.Filter {
	actor, _ := currentUser(c)
	f := askedOwner(c)
	f.Tag = c.Query("tag")
	return f.Clean(actor)
}

// renderOverview shows the page with the service's answer for the range in the
// address.
func (s *Server) renderOverview(c *gin.Context, filter links.Filter, figures analytics.Figures, err error) {
	actor, _ := currentUser(c)
	data := overviewData{Filter: filter, Actor: actor}
	if data.Stats, err = newFiguresSection(askedRange(c), figures, err, "/app/analytics.csv", filter); err != nil {
		s.fail(c, err)
		return
	}
	if data.Tags, data.Owners, err = s.filterChoices(c, filter); err != nil {
		s.fail(c, err)
		return
	}
	status := http.StatusOK
	if data.Stats.Problems != nil {
		status = http.StatusUnprocessableEntity
	}
	s.render(c, status, "analytics.html", view{Title: "Analytics", Data: data, Chart: data.Stats.hasChart()})
}

// figuresSection is the range fields of a page and the figures they lead to.
type figuresSection struct {
	form           // the days of a custom range as typed, and what is wrong with them
	Range   string // the chosen range
	Figures *figuresView
}

// FromField is the first day of a custom range.
func (s figuresSection) FromField() field { return s.dayField("from", "First day (custom range)") }

// ToField is the last day of a custom range.
func (s figuresSection) ToField() field { return s.dayField("to", "Last day (custom range)") }

// hasChart reports whether the page draws a chart.
func (s figuresSection) hasChart() bool { return s.Figures != nil && s.Figures.Clicks > 0 }

func (s figuresSection) dayField(name, label string) field {
	out := s.Optional(name, label, "")
	out.Type = "date"
	return out
}

// newFiguresSection turns the service's answer for a range into what a page
// shows. A refused range gives the problems and no figures. Any other error
// comes back. The page offers the file at filePath for the same range, and for
// the tag and owner of the filter as it was applied.
func newFiguresSection(asked analytics.Range, f analytics.Figures, err error, filePath string, filter links.Filter) (figuresSection, error) {
	out := figuresSection{form: form{Values: map[string][]string{"from": {asked.From}, "to": {asked.To}}}}
	var problems users.FieldErrors
	switch {
	case errors.As(err, &problems):
		out.Range, out.Problems = analytics.RangeCustom, problems
	case err != nil:
		return figuresSection{}, err
	default:
		out.Range = f.Period.Range
		if out.Range != analytics.RangeCustom {
			out.Values = nil // the days did not count, so they do not stay in the address
		}
		query := rangeQuery(out.Range, out.Values)
		view := newFiguresView(f, query.Encode())
		if filter.Tag != "" {
			query.Set("tag", filter.Tag)
		}
		if owner := ownerParam(filter); owner != "" {
			query.Set("owner", owner)
		}
		view.FileURL = filePath + "?" + query.Encode()
		out.Figures = &view
	}
	return out, nil
}

// rangeQuery is the part of an address that asks for a range. The days are
// those of a custom one.
func rangeQuery(name string, days url.Values) url.Values {
	query := url.Values{"range": {name}}
	for day, value := range days {
		query[day] = value
	}
	return query
}

// figuresView is what figures.html shows, of one link or of several.
type figuresView struct {
	Clicks, Visitors int64
	BotNote          string // how many clicks by bots were left out, or ""
	Unit             string // what a row of the chart covers: "Hour" or "Day"
	Rows             []chartRow
	Breakdowns       []breakdown
	FileURL          string // the file for the same range and filter
}

// chartRow is one hour or day of the chart, and a row of its table.
type chartRow struct {
	Label  string // in the table
	Tick   string // under the chart
	Clicks int64
}

type breakdown struct {
	Title string
	Wide  bool // it takes the whole width of the page
	Bars  []bar
}

type bar struct {
	Name   string
	URL    string // the page of a top link, or ""
	Slug   string // of a top link
	Text   string // the number and share of clicks
	Length string // of the bar, in percent
}

// newFiguresView prepares the figures. The top links lead to their pages with
// the given range in the address.
func newFiguresView(f analytics.Figures, inRange string) figuresView {
	v := figuresView{Clicks: f.Clicks, Visitors: f.Visitors, Unit: "Day"}
	switch {
	case f.Bots == 1:
		v.BotNote = "1 click by bots is not included."
	case f.Bots > 1:
		v.BotNote = strconv.FormatInt(f.Bots, 10) + " clicks by bots are not included."
	}
	label, tick := "2 Jan 2006", "2 Jan"
	if f.Period.Hourly() {
		// The zone tells apart the two hours that a clock shows twice.
		v.Unit, label, tick = "Hour", "2 Jan 2006, 15:04 MST", "15:04 MST"
	}
	for _, p := range f.OverTime {
		v.Rows = append(v.Rows, chartRow{Label: p.Start.Format(label), Tick: p.Start.Format(tick), Clicks: p.Clicks})
	}
	if f.Clicks == 0 {
		return v
	}
	share := func(name string, clicks int64) analytics.Entry {
		return analytics.Entry{Name: name, Clicks: clicks, Share: float64(clicks) / float64(f.Clicks)}
	}
	for _, b := range []struct {
		title   string
		entries []analytics.Entry
	}{
		{"Countries", f.Countries},
		{"Devices", f.Devices},
		{"Browsers", f.Browsers},
		{"Operating systems", f.Systems},
		{"Referring sites", f.Sites},
		{"QR code compared with others", []analytics.Entry{share("From the QR code", f.FromQR), share("All others", f.Others)}},
	} {
		if len(b.entries) == 0 { // no country is known
			continue
		}
		out := breakdown{Title: b.title}
		for _, e := range b.entries {
			out.Bars = append(out.Bars, newBar(e))
		}
		v.Breakdowns = append(v.Breakdowns, out)
	}
	if len(f.TopLinks) > 0 {
		top := breakdown{Title: "Top links", Wide: true}
		for _, l := range f.TopLinks {
			b := newBar(analytics.Entry{Name: cmp.Or(l.Title, l.Slug), Clicks: l.Clicks, Share: l.Share})
			b.URL, b.Slug = linkPath(l.ID)+"?"+inRange, l.Slug
			top.Bars = append(top.Bars, b)
		}
		v.Breakdowns = append(v.Breakdowns, top)
	}
	return v
}

func newBar(e analytics.Entry) bar {
	clicks := strconv.FormatInt(e.Clicks, 10) + " clicks"
	if e.Clicks == 1 {
		clicks = "1 click"
	}
	return bar{Name: e.Name, Text: clicks + ", " + percent(e.Share), Length: strconv.FormatFloat(100*e.Share, 'f', 2, 64)}
}

// percent is a share in whole percent. It does not round a small part to
// nothing, or a part to the whole.
func percent(share float64) string {
	whole := int(math.Round(100 * share))
	switch {
	case whole == 0 && share > 0:
		return "<1%"
	case whole == 100 && share < 1:
		return ">99%"
	}
	return strconv.Itoa(whole) + "%"
}
