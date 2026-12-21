// Package web serves Penny's pages. It translates between HTTP and the service
// layer, which holds the rules.
package web

import (
	"context"
	"html/template"
	"log/slog"
	"net/http"
	"net/url"
	"sync"

	"github.com/gin-gonic/gin"

	"penny/internal/config"
	"penny/internal/users"
)

// Options is what the server needs from the rest of Penny.
type Options struct {
	BaseURL *url.URL
	Users   *users.Service
	Ping    func(context.Context) error
	Log     *slog.Logger
	Proxy   config.Proxy
	// AccentColor and LogoPath fit Penny to a brand. Both may be empty.
	AccentColor, LogoPath string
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
	proxy       config.Proxy
	warnOnce    sync.Once
}

// New builds the server and its routes.
func New(o Options) (*Server, error) {
	s := &Server{
		baseURL: o.BaseURL, https: o.BaseURL.Scheme == "https",
		users: o.Users, ping: o.Ping, log: o.Log, proxy: o.Proxy,
		crossOrigin: http.NewCrossOriginProtection(),
	}
	if err := s.crossOrigin.AddTrustedOrigin(o.BaseURL.String()); err != nil {
		return nil, err
	}
	var err error
	if s.assets, err = loadAssets(); err != nil {
		return nil, err
	}
	if err := s.loadBrand(o.AccentColor, o.LogoPath); err != nil {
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
	e.Use(s.logRequests, s.secureHeaders, s.checkHost, s.warnAboutProxy, s.checkOrigin, s.readForm, s.redirectToSetup)
	e.NoRoute(s.notFound)

	e.GET(healthPath, s.health)
	e.GET("/static/*file", s.static)
	e.GET("/", func(c *gin.Context) { c.Redirect(http.StatusFound, "/app") })
	e.GET("/setup", s.setupForm)
	e.POST("/setup", s.setup)

	e.GET("/login", s.loginForm)
	e.POST("/login", s.login)
	e.POST("/logout", s.logout)
	e.GET("/set-password/:token", s.setPasswordForm)
	e.POST("/set-password/:token", s.setPassword)

	app := e.Group("/app", s.requireUser)
	app.GET("", s.home)
	app.GET("/settings", s.settings)
	app.POST("/settings/password", s.changePassword)
	app.POST("/settings/logout-everywhere", s.logOutEverywhere)

	app.GET("/users", s.listUsers)
	app.POST("/users", s.addUser)
	app.GET("/users/new", s.newUser)
	app.GET("/users/:id/edit", s.editUserForm)
	app.POST("/users/:id", s.editUser)
	app.POST("/users/:id/password-link", s.newPasswordLink)
	app.POST("/users/:id/deactivate", s.deactivateUser)
	app.POST("/users/:id/reactivate", s.reactivateUser)
	app.GET("/users/:id/remove", s.removeUserForm)
	app.POST("/users/:id/remove", s.removeUser)
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) { s.engine.ServeHTTP(w, r) }
