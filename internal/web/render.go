package web

import (
	"bytes"
	"embed"
	"errors"
	"html/template"
	"net/http"
	"net/url"
	"path"
	"time"

	"github.com/gin-gonic/gin"

	"penny/internal/analytics"
	"penny/internal/links"
	"penny/internal/users"
)

//go:embed templates/*.html
var templateFiles embed.FS

// view is what every page template receives.
type view struct {
	Title   string
	Narrow  bool
	Visitor bool // for people who follow a short link: no way into the dashboard
	Chart   bool // the page draws a chart, which needs uPlot
	User    *users.User
	Data    any
}

// form carries typed values and their problems back to the page.
type form struct {
	Values   url.Values
	Problems users.FieldErrors
	Notice   string // a problem with the form as a whole
}

type field struct {
	Name, Label, Type, Autocomplete, Hint, Value, Problem string

	Optional bool
	List     string // the ID of a list of suggestions
	Max      int    // the most characters, or 0 for no limit
	Step     string // for a date and time: "60" means whole minutes
}

// Field prepares one input. A password is never sent back to the browser.
func (f form) Field(name, label, kind, autocomplete, hint string) field {
	out := field{Name: name, Label: label, Type: kind, Autocomplete: autocomplete, Hint: hint, Problem: f.Problems[name]}
	if kind != "password" {
		out.Value = f.Values.Get(name)
	}
	return out
}

// Optional prepares an input that may stay empty.
func (f form) Optional(name, label, hint string) field {
	out := f.Field(name, label, "text", "off", hint)
	out.Optional = true
	return out
}

// Moment is an optional date and time, to the minute.
func (f form) Moment(name, label, hint string) field {
	out := f.Optional(name, label, hint)
	out.Type, out.Step = "datetime-local", "60"
	return out
}

// Day is an optional date.
func (f form) Day(name, label, hint string) field {
	out := f.Optional(name, label, hint)
	out.Type = "date"
	return out
}

// Suggest is Optional with a list of suggestions.
func (f form) Suggest(name, label, hint, list string) field {
	out := f.Optional(name, label, hint)
	out.List = list
	return out
}

// timeFormat is how dates and times appear on pages, in the instance time zone.
const timeFormat = "2 Jan 2006, 15:04"

func parseTemplates(assets *assets, shortAddress func(string) string, zone *time.Location) (map[string]*template.Template, error) {
	base, err := template.New("layout.html").Funcs(template.FuncMap{
		"asset": assets.url, "hasAsset": assets.has, "logo": assets.logo, "short": shortAddress,
		// when shows a moment in the instance time zone.
		"when": func(t time.Time) string { return t.In(zone).Format(timeFormat) },
		"day":  func(t time.Time) string { return t.In(zone).Format("2 Jan 2006") },
		// isoDay is the same day for a <time> element.
		"isoDay": func(t time.Time) string { return t.In(zone).Format(time.DateOnly) },
		"zone":   zone.String,
		"status": func(l links.Link) string { return l.Status(time.Now()) },
	}).
		ParseFS(templateFiles, "templates/layout.html", "templates/partials.html", "templates/figures.html")
	if err != nil {
		return nil, err
	}
	names, err := templateFiles.ReadDir("templates")
	if err != nil {
		return nil, err
	}
	pages := make(map[string]*template.Template)
	for _, entry := range names {
		name := entry.Name()
		if name == "layout.html" || name == "partials.html" || name == "figures.html" {
			continue
		}
		page, err := base.Clone()
		if err != nil {
			return nil, err
		}
		if pages[name], err = page.ParseFS(templateFiles, path.Join("templates", name)); err != nil {
			return nil, err
		}
	}
	return pages, nil
}

// render writes a page. The page is built first, so a template error never
// leaves half of it in the browser.
func (s *Server) render(c *gin.Context, status int, page string, v view) {
	if u, ok := currentUser(c); ok {
		v.User = &u
	}
	var body bytes.Buffer
	if err := s.pages[page].Execute(&body, v); err != nil {
		s.log.Error("render page", "page", page, "error", err)
		c.String(http.StatusInternalServerError, "Something went wrong.")
		return
	}
	c.Data(status, "text/html; charset=utf-8", body.Bytes())
}

// errorPage ends the request with a short explanation. Under /api/, it is an
// error for programs instead.
func (s *Server) errorPage(c *gin.Context, status int, title, text string) {
	if isAPI(c) {
		s.apiErrorAs(c, status, apiCodeFor(status), nil)
		return
	}
	c.Abort()
	s.render(c, status, "error.html", view{Title: title, Narrow: true, Data: text})
}

func (s *Server) notFound(c *gin.Context) {
	s.errorPage(c, http.StatusNotFound, "Page not found", "This page does not exist, or you do not have access to it.")
}

// visitorPage ends the request of someone who followed a short link.
func (s *Server) visitorPage(c *gin.Context, status int, title, text string) {
	c.Abort()
	s.render(c, status, "visitor.html", view{Title: title, Narrow: true, Visitor: true, Data: text})
}

// unknownPage answers for addresses that are neither a page nor a short link.
func (s *Server) unknownPage(c *gin.Context) {
	if isAPI(c) {
		s.apiError(c, codeNotFound, nil)
		return
	}
	s.visitorPage(c, http.StatusNotFound, "Page not found", "There is nothing at this address. Check it for typing mistakes.")
}

// fail logs an unexpected error and shows a page without its details.
func (s *Server) fail(c *gin.Context, err error) {
	s.log.Error("request failed", "request_id", c.GetString(requestIDKey), "route", route(c), "error", err)
	if errors.Is(err, analytics.ErrBusy) {
		s.errorPage(c, http.StatusServiceUnavailable, "Temporarily unavailable",
			"Too many figures are being read right now. Please try again in a moment.")
		return
	}
	s.errorPage(c, http.StatusInternalServerError, "Something went wrong", "Please try again in a moment.")
}
