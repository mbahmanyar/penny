package web

import (
	"maps"
	"net/http"
	"net/url"
	"time"

	"github.com/gin-gonic/gin"

	"penny/internal/analytics"
	"penny/internal/links"
	"penny/internal/users"
)

// What is wrong with a range. A page counts an unknown one as 30 days and drops
// days that do not count, but a program is told.
const (
	unknownRange      = "Choose 24h, 7d, 30d, 90d or custom."
	daysWithoutCustom = "Send this only with range=custom."
)

// figuresAnswer is the figures of a link as the API shows them. Its times are in
// the instance time zone, and an empty list stays a list.
type figuresAnswer struct {
	Range    string         `json:"range"`
	From     time.Time      `json:"from"`
	To       time.Time      `json:"to"` // the first moment that is not covered
	TimeZone string         `json:"time_zone"`
	Clicks   int64          `json:"clicks"`
	Visitors int64          `json:"unique_visitors"`
	Bots     int64          `json:"bot_clicks_left_out"`
	OverTime overTimeAnswer `json:"clicks_over_time"`

	Countries []entryAnswer `json:"countries"`
	Devices   []entryAnswer `json:"devices"`
	Browsers  []entryAnswer `json:"browsers"`
	Systems   []entryAnswer `json:"operating_systems"`
	Sites     []entryAnswer `json:"referrers"`
	FromQR    int64         `json:"qr_clicks"`
	Others    int64         `json:"other_clicks"`
}

type overTimeAnswer struct {
	Unit   string        `json:"unit"` // "hour" or "day"
	Values []pointAnswer `json:"values"`
}

type pointAnswer struct {
	Start  time.Time `json:"start"`
	Clicks int64     `json:"clicks"`
}

type entryAnswer struct {
	Name   string  `json:"name"`
	Clicks int64   `json:"clicks"`
	Share  float64 `json:"share"`
}

// overviewAnswer is the figures of all links of the key's owner together, or of
// those with one tag.
type overviewAnswer struct {
	figuresAnswer
	TopLinks []topLinkAnswer `json:"top_links"`
}

type topLinkAnswer struct {
	ID       int64   `json:"id"`
	ShortURL string  `json:"short_url"`
	Slug     string  `json:"slug"`
	Title    string  `json:"title"`
	Clicks   int64   `json:"clicks"`
	Share    float64 `json:"share"`
}

func (s *Server) figuresAnswer(f analytics.Figures) figuresAnswer {
	answer := figuresAnswer{
		Range: f.Period.Range, From: f.Period.Starts[0].In(s.zone), To: f.Period.End.In(s.zone), TimeZone: s.zone.String(),
		Clicks: f.Clicks, Visitors: f.Visitors, Bots: f.Bots,
		OverTime:  overTimeAnswer{Unit: "day", Values: make([]pointAnswer, len(f.OverTime))},
		Countries: entryAnswers(f.Countries), Devices: entryAnswers(f.Devices), Browsers: entryAnswers(f.Browsers),
		Systems: entryAnswers(f.Systems), Sites: entryAnswers(f.Sites), FromQR: f.FromQR, Others: f.Others,
	}
	if f.Period.Hourly() {
		answer.OverTime.Unit = "hour"
	}
	for i, p := range f.OverTime {
		answer.OverTime.Values[i] = pointAnswer(p)
	}
	return answer
}

func entryAnswers(entries []analytics.Entry) []entryAnswer {
	answers := make([]entryAnswer, len(entries))
	for i, e := range entries {
		answers[i] = entryAnswer(e)
	}
	return answers
}

func (s *Server) overviewAnswer(f analytics.Figures) overviewAnswer {
	answer := overviewAnswer{figuresAnswer: s.figuresAnswer(f), TopLinks: make([]topLinkAnswer, len(f.TopLinks))}
	for i, l := range f.TopLinks {
		answer.TopLinks[i] = topLinkAnswer{
			ID: l.ID, ShortURL: s.shortAddress(l.Slug), Slug: l.Slug, Title: l.Title, Clicks: l.Clicks, Share: l.Share,
		}
	}
	return answer
}

// readRange reads the range from the query, or ends the request if that or anything
// else in the query is wrong. The days of a custom range are left to the service.
func (s *Server) readRange(c *gin.Context, query url.Values, problems users.FieldErrors) (asked analytics.Range, ok bool) {
	asked = analytics.Range{Name: analytics.Range30Days, From: query.Get("from"), To: query.Get("to")}
	if query.Has("range") {
		asked.Name = query.Get("range")
	}
	wrong := users.FieldErrors{}
	if !analytics.KnownRange(asked.Name) {
		wrong["range"] = unknownRange
	}
	for _, day := range []string{"from", "to"} {
		if asked.Name != analytics.RangeCustom && query.Has(day) {
			wrong[day] = daysWithoutCustom
		}
	}
	if len(problems)+len(wrong) > 0 {
		maps.Copy(wrong, s.analytics.CheckRange(asked)) // of custom days, to name everything at once
		s.refuseFields(c, problems, wrong)
		return analytics.Range{}, false
	}
	return asked, true
}

// apiOverview answers with what the page "Analytics" shows for "My links". The
// owner is not read from the request: the user of a key has OwnLinksOnly, so the
// service counts their links alone, also for an admin.
func (s *Server) apiOverview(c *gin.Context) {
	query, problems, ok := s.readQuery(c, "tag", "range", "from", "to")
	if !ok {
		return
	}
	asked, ok := s.readRange(c, query, problems)
	if !ok {
		return
	}
	actor, _ := currentUser(c)
	figures, err := s.analytics.Overview(c.Request.Context(), actor, links.Filter{Tag: query.Get("tag")}, asked)
	if err != nil {
		s.apiRefused(c, err) // the days of a custom range are checked there
		return
	}
	s.sendJSON(c, http.StatusOK, s.overviewAnswer(figures))
}

// apiLinkStats answers with what the link's page shows for the same range. As
// with a change, the link is looked up before the rest of the request is read.
func (s *Server) apiLinkStats(c *gin.Context) {
	link, ok := s.pathLink(c)
	if !ok {
		return
	}
	query, problems, ok := s.readQuery(c, "range", "from", "to")
	if !ok {
		return
	}
	asked, ok := s.readRange(c, query, problems)
	if !ok {
		return
	}
	actor, _ := currentUser(c)
	figures, err := s.analytics.OfLink(c.Request.Context(), actor, link.ID, asked)
	if err != nil {
		s.apiRefused(c, err) // the days of a custom range are checked there
		return
	}
	s.sendJSON(c, http.StatusOK, s.figuresAnswer(figures))
}

// apiLinkQR sends the picture that the dashboard offers, without a file name.
func (s *Server) apiLinkQR(c *gin.Context) {
	link, ok := s.pathLink(c)
	if !ok {
		return
	}
	query, problems, ok := s.readQuery(c, "format", "size")
	if !ok {
		return
	}
	format, size, wrong := qrChoice(query)
	if len(problems)+len(wrong) > 0 {
		s.refuseFields(c, problems, wrong)
		return
	}
	kind, data, err := s.qrPicture(link.Slug, format, size)
	if err != nil {
		s.fail(c, err)
		return
	}
	c.Data(http.StatusOK, kind, data)
}
