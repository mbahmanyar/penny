// Package web serves Penny's pages. It translates between HTTP and the service
// layer, which holds the rules.
package web

import (
	"cmp"
	"context"
	"html/template"
	"log/slog"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"penny/internal/analytics"
	"penny/internal/attempts"
	"penny/internal/config"
	"penny/internal/links"
	"penny/internal/users"
)

// Options is what the server needs from the rest of Penny.
type Options struct {
	BaseURL *url.URL
	Users   *users.Service
	Links   *links.Service
	// Recorder counts visits to short links.
	Recorder *analytics.Recorder
	// Analytics reads what was counted.
	Analytics *analytics.Service
	// RootRedirect is where the bare domain leads. Empty means the dashboard.
	RootRedirect string
	// TimeZone is the instance time zone, in which times are shown.
	TimeZone *time.Location
	Ping     func(context.Context) error
	Log      *slog.Logger
	Proxy    config.Proxy
	// APIRateLimit is how many requests each API key may make in a minute. 0
	// means the default of 120.
	APIRateLimit int
	// AccentColor and LogoPath fit Penny to a brand. Both may be empty.
	AccentColor, LogoPath string
}

// Server answers every HTTP request.
type Server struct {
	engine      *gin.Engine
	baseURL     *url.URL
	https       bool
	users       *users.Service
	links       *links.Service
	recorder    *analytics.Recorder
	analytics   *analytics.Service
	root        string
	zone        *time.Location
	ping        func(context.Context) error
	log         *slog.Logger
	crossOrigin *http.CrossOriginProtection
	assets      *assets
	pages       map[string]*template.Template
	proxy       config.Proxy
	apiLimit    int
	apiRequests *attempts.Limiter // counts per API key
	signInWait  time.Duration     // tests make it shorter
	warnOnce    sync.Once
}

// New builds the server and its routes.
func New(o Options) (*Server, error) {
	s := &Server{
		baseURL: o.BaseURL, https: o.BaseURL.Scheme == "https",
		users: o.Users, links: o.Links, recorder: o.Recorder, analytics: o.Analytics,
		root: o.RootRedirect, zone: o.TimeZone, ping: o.Ping, log: o.Log, proxy: o.Proxy,
		crossOrigin: http.NewCrossOriginProtection(),
		apiLimit:    cmp.Or(o.APIRateLimit, 120), apiRequests: attempts.New(time.Minute, time.Now),
		signInWait: signInWait,
	}
	if s.zone == nil {
		s.zone = time.UTC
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
	if s.pages, err = parseTemplates(s.assets, s.shortAddress, s.zone); err != nil {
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

const (
	slugPath   = "/:slug"
	staticPath = "/static/*file"
)

func (s *Server) routes() {
	e := s.engine
	e.Use(s.logRequests, s.secureHeaders, s.checkHost, s.warnAboutProxy, s.checkOrigin, s.readForm, s.redirectToSetup)
	e.NoRoute(s.unknownPage)

	e.GET(healthPath, s.health)
	e.GET(staticPath, s.static)
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		e.Handle(method, slugPath, s.followLink)
		e.Handle(method, "/", s.bareDomain)
	}
	e.POST(slugPath, s.unlockLink)
	e.GET("/setup", s.setupForm)
	e.POST("/setup", s.setup)

	e.GET("/login", s.loginForm)
	e.POST("/login", s.login)
	e.POST("/logout", s.logout)
	e.GET("/set-password/:token", s.setPasswordForm)
	e.POST("/set-password/:token", s.setPassword)

	app := e.Group("/app", s.requireUser)
	app.GET("", s.listLinks)
	app.GET("/analytics", s.overview)
	app.GET("/analytics.csv", s.overviewFile)
	app.GET("/links/new", s.newLinkForm)
	app.POST("/links", s.createLink)
	app.POST("/links/preview", s.previewLink)
	app.GET("/links/:id", s.showLink)
	app.GET("/links/:id/clicks.csv", s.linkFile)
	app.GET("/links/:id/qr", s.linkQR)
	app.GET("/links/:id/edit", s.editLinkForm)
	app.POST("/links/:id", s.editLink)
	app.POST("/links/:id/disable", s.disableLink)
	app.POST("/links/:id/enable", s.enableLink)
	app.GET("/links/:id/delete", s.deleteLinkForm)
	app.POST("/links/:id/delete", s.deleteLink)

	app.GET("/settings", s.settings)
	app.POST("/settings/password", s.changePassword)
	app.POST("/settings/logout-everywhere", s.logOutEverywhere)
	app.GET("/settings/keys/new", s.newKeyForm)
	app.POST("/settings/keys", s.createKey)
	app.GET("/settings/keys/:id/revoke", s.revokeKeyForm)
	app.POST("/settings/keys/:id/revoke", s.revokeKey)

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

	e.GET(openAPIPath, s.apiDescription)
	// Every other route of the API belongs to this group, which asks for a key.
	// One that changes something also needs requireWrite. All of them must be in
	// openapi.yaml.
	api := e.Group("/api/v1", s.receiveBody, s.requireKey)
	api.POST("/links", s.requireWrite, s.apiCreateLink)
	api.GET("/links", s.apiListLinks)
	api.GET("/links/:id", s.apiGetLink)
	api.PATCH("/links/:id", s.requireWrite, s.apiChangeLink)
	api.DELETE("/links/:id", s.requireWrite, s.apiDeleteLink)
	api.GET("/links/:id/stats", s.apiLinkStats)
	api.GET("/links/:id/qr", s.apiLinkQR)
	api.GET("/stats", s.apiOverview)
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) { s.engine.ServeHTTP(w, r) }
