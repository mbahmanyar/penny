package web

import (
	"bytes"
	"embed"
	"html/template"
	"net/http"
	"net/url"
	"path"

	"github.com/gin-gonic/gin"

	"penny/internal/users"
)

//go:embed templates/*.html
var templateFiles embed.FS

// view is what every page template receives.
type view struct {
	Title  string
	Narrow bool
	User   *users.User
	Data   any
}

// form carries typed values and their problems back to the page.
type form struct {
	Values   url.Values
	Problems users.FieldErrors
	Notice   string // a problem with the form as a whole
}

type field struct {
	Name, Label, Type, Autocomplete, Hint, Value, Problem string
}

// Field prepares one input. A password is never sent back to the browser.
func (f form) Field(name, label, kind, autocomplete, hint string) field {
	out := field{Name: name, Label: label, Type: kind, Autocomplete: autocomplete, Hint: hint, Problem: f.Problems[name]}
	if kind != "password" {
		out.Value = f.Values.Get(name)
	}
	return out
}

func parseTemplates(assets *assets) (map[string]*template.Template, error) {
	base, err := template.New("layout.html").Funcs(template.FuncMap{
		"asset": assets.url, "hasAsset": assets.has, "logo": assets.logo,
	}).
		ParseFS(templateFiles, "templates/layout.html", "templates/partials.html")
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
		if name == "layout.html" || name == "partials.html" {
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

// errorPage ends the request with a short explanation.
func (s *Server) errorPage(c *gin.Context, status int, title, text string) {
	c.Abort()
	s.render(c, status, "error.html", view{Title: title, Narrow: true, Data: text})
}

func (s *Server) notFound(c *gin.Context) {
	s.errorPage(c, http.StatusNotFound, "Page not found", "This page does not exist, or you do not have access to it.")
}

// fail logs an unexpected error and shows a page without its details.
func (s *Server) fail(c *gin.Context, err error) {
	s.log.Error("request failed", "request_id", c.GetString(requestIDKey), "route", route(c), "error", err)
	s.errorPage(c, http.StatusInternalServerError, "Something went wrong", "Please try again in a moment.")
}
