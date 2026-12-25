package web

import (
	"crypto/rand"
	"errors"
	"fmt"
	"net/http"
	"runtime"
	"runtime/debug"
	"time"

	"github.com/gin-gonic/gin"

	"penny/internal/config"
)

const (
	maxBody      = 64 << 10
	requestIDKey = "request_id"

	contentPolicy = "default-src 'self'; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'"
	// unlockPolicy is for the password page alone. Chrome applies form-action
	// to the redirect that follows the form too, and the destination may be
	// anywhere. Naming it here would reveal it.
	unlockPolicy = "default-src 'self'; object-src 'none'; base-uri 'none'; form-action 'self' http: https:; frame-ancestors 'none'"
)

// route is the pattern that matched, never the path itself: a path can hold a
// secret token.
func route(c *gin.Context) string {
	if pattern := c.FullPath(); pattern != "" {
		return pattern
	}
	return "unmatched"
}

// logRequests writes one line per request and turns a panic into an error page.
// It never logs the visitor's address, path, query, headers or form values.
func (s *Server) logRequests(c *gin.Context) {
	start := time.Now()
	id := rand.Text()[:12]
	c.Set(requestIDKey, id)
	defer func() {
		if r := recover(); r != nil {
			// A panic value can quote user input, so only Go's own are logged.
			reason := fmt.Sprintf("%T", r)
			var known runtime.Error
			if err, ok := r.(error); ok && errors.As(err, &known) {
				reason = known.Error()
			}
			s.log.Error("panic", "request_id", id, "route", route(c), "reason", reason, "stack", string(debug.Stack()))
			if !c.Writer.Written() {
				s.errorPage(c, http.StatusInternalServerError, "Something went wrong", "Please try again in a moment.")
			}
		}
		if route(c) == healthPath && c.Writer.Status() == http.StatusOK {
			return
		}
		attrs := []any{"request_id", id, "method", c.Request.Method, "route", route(c),
			"status", c.Writer.Status(), "duration_ms", time.Since(start).Milliseconds()}
		if u, ok := currentUser(c); ok {
			attrs = append(attrs, "user_id", u.ID)
		}
		s.log.Info("request", attrs...)
	}()
	c.Next()
}

func (s *Server) secureHeaders(c *gin.Context) {
	h := c.Writer.Header()
	h.Set("Content-Security-Policy", contentPolicy)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "same-origin")
	h.Set("Cache-Control", "private, no-store")
	if s.https {
		h.Set("Strict-Transport-Security", "max-age=31536000")
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBody)
}

// isPublic reports whether the request is for a short link, the bare domain or a
// static file. These answer on every host, so that short links on an old domain
// keep working. It looks at the route that matched, never at the path, so no
// dashboard page can pass as one of them.
func isPublic(c *gin.Context) bool {
	switch c.FullPath() {
	case slugPath, "/", staticPath:
		return true
	}
	return false
}

// checkHost keeps the dashboard on its own address. The health check answers
// anywhere, because it is called from inside the container.
func (s *Server) checkHost(c *gin.Context) {
	if !isPublic(c) && route(c) != healthPath && config.NormalizeHost(s.baseURL.Scheme, c.Request.Host) != s.baseURL.Host {
		s.unknownPage(c)
	}
}

// checkOrigin refuses changes that another site asks a browser to make. The API
// has nothing to protect here: it takes no cookies, and a browser does not send
// a key on its own.
func (s *Server) checkOrigin(c *gin.Context) {
	if isAPI(c) {
		return
	}
	if err := s.crossOrigin.Check(c.Request); err != nil {
		s.errorPage(c, http.StatusForbidden, "Request refused", "This request came from another site. Open Penny and try again.")
	}
}

// readForm parses the form, so that handlers can use c.Request.PostForm. That
// also parses the query, and a malformed one must not stop a short link. The API
// reads its requests itself.
func (s *Server) readForm(c *gin.Context) {
	if isPublic(c) || isAPI(c) {
		return
	}
	err := c.Request.ParseForm()
	var tooLarge *http.MaxBytesError
	switch {
	case errors.As(err, &tooLarge):
		s.errorPage(c, http.StatusRequestEntityTooLarge, "Too much data", "This form was larger than Penny accepts.")
	case err != nil:
		s.errorPage(c, http.StatusBadRequest, "Bad request", "Penny could not read this request.")
	}
}
