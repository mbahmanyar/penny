// Package web serves Penny's pages. It translates between HTTP and the service
// layer, which holds the rules.
package web

import (
	"context"
	"html/template"
	"log/slog"
	"net/http"
	"net/url"

	"github.com/gin-gonic/gin"

	"penny/internal/users"
)

// Options is what the server needs from the rest of Penny.
type Options struct {
	BaseURL *url.URL
	Users   *users.Service
	Ping    func(context.Context) error
	Log     *slog.Logger
}

// Server answers every HTTP request.
type Server struct {
	engine      *gin.Engine
	baseURL     *url.URL
	https       bool
	users       *users.Service
	ping        func(context.Context) error
	log         *slog.Logger
	crossOrigin *http.CrossOriginProtection
	assets      *assets
	pages       map[string]*template.Template
}

// New builds the server and its routes.
func New(o Options) (*Server, error) {
	s := &Server{
		baseURL: o.BaseURL, https: o.BaseURL.Scheme == "https",
		users: o.Users, ping: o.Ping, log: o.Log,
		crossOrigin: http.NewCrossOriginProtection(),
	}
	if err := s.crossOrigin.AddTrustedOrigin(o.BaseURL.String()); err != nil {
		return nil, err
	}
	var err error
	if s.assets, err = loadAssets(); err != nil {
		return nil, err
	}
	if s.pages, err = parseTemplates(s.assets); err != nil {
		return nil, err
	}

	// Gin's own logger, recovery, redirects and proxy handling stay off: they
	// would log visitor addresses, skip our headers and trust any proxy.
	gin.SetMode(gin.ReleaseMode)
	e := gin.New()
	e.RedirectTrailingSlash = false
	e.RedirectFixedPath = false
	e.ForwardedByClientIP = false
	if err := e.SetTrustedProxies(nil); err != nil {
		return nil, err
	}
	s.engine = e
	s.routes()
	return s, nil
}

func (s *Server) routes() {
	e := s.engine
	e.Use(s.logRequests, s.secureHeaders, s.checkHost, s.checkOrigin, s.readForm, s.redirectToSetup)
	e.NoRoute(s.notFound)

	e.GET(healthPath, s.health)
	e.GET("/static/*file", s.static)
	e.GET("/", func(c *gin.Context) { c.Redirect(http.StatusFound, "/app") })
	e.GET("/setup", s.setupForm)
	e.POST("/setup", s.setup)

	app := e.Group("/app", s.requireUser)
	app.GET("", s.home)
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) { s.engine.ServeHTTP(w, r) }
