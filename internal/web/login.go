package web

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/gin-gonic/gin"

	"penny/internal/attempts"
	"penny/internal/users"
)

func (s *Server) loginForm(c *gin.Context) {
	s.renderLogin(c, http.StatusOK, form{Values: c.Request.URL.Query()})
}

// signInWait covers a login, or a change of the own password: the lookup and
// password checks that may wait for a slot.
const signInWait = 10 * time.Second

func (s *Server) login(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), s.signInWait)
	defer cancel()
	in := c.Request.PostForm
	from, _ := s.visitorAddress(c)
	session, err := s.users.SignIn(ctx, in.Get("email"), in.Get("password"), from)
	var limit users.TooManyAttempts
	switch {
	case errors.As(err, &limit):
		s.renderLogin(c, http.StatusTooManyRequests, form{Values: in, Notice: tooMany(c, limit)})
	case errors.Is(err, users.ErrWrongCredentials):
		s.renderLogin(c, http.StatusUnprocessableEntity, form{Values: in, Notice: "Wrong email or password."})
	case err != nil:
		s.signInFailed(c, err, "Penny could not check your password in time. Please try again in a moment.")
	default:
		s.signIn(c, session)
		c.Redirect(http.StatusSeeOther, safeNext(in.Get("next")))
	}
}

// signInFailed answers when a password could not be checked or changed. The text
// is for when the time ran out.
func (s *Server) signInFailed(c *gin.Context, err error, text string) {
	if !errors.Is(err, context.DeadlineExceeded) {
		s.fail(c, err)
		return
	}
	s.log.Error("password check took too long", "request_id", c.GetString(requestIDKey), "route", route(c), "error", err)
	s.errorPage(c, http.StatusServiceUnavailable, "Temporarily unavailable", text)
}

func (s *Server) renderLogin(c *gin.Context, status int, f form) {
	s.render(c, status, "login.html", view{Title: "Log in", Narrow: true, Data: f})
}

func (s *Server) logout(c *gin.Context) {
	if cookie, err := c.Request.Cookie(s.cookieName()); err == nil {
		if err := s.users.EndSession(c.Request.Context(), cookie.Value); err != nil {
			s.fail(c, err)
			return
		}
	}
	s.setSession(c, "", -1)
	c.Redirect(http.StatusSeeOther, "/login")
}

// setRetryAfter says how long to wait, in whole seconds.
func setRetryAfter(c *gin.Context, limit attempts.TooManyAttempts) {
	c.Header("Retry-After", strconv.Itoa(int(math.Ceil(limit.RetryAfter.Seconds()))))
}

// tooMany sets Retry-After and returns the text to show.
func tooMany(c *gin.Context, limit users.TooManyAttempts) string {
	setRetryAfter(c, limit)
	minutes := int(math.Ceil(limit.RetryAfter.Minutes()))
	if minutes == 1 {
		return "Too many failed attempts. Try again in 1 minute."
	}
	return fmt.Sprintf("Too many failed attempts. Try again in %d minutes.", minutes)
}

// safeNext allows only Penny's own pages as the place to go after signing in. The
// redirect and browsers shorten paths like /app/../x, so a path must already be in
// its shortest form, without characters that they read differently or leave out.
func safeNext(next string) string {
	address, _, _ := strings.Cut(next, "?")
	decoded, err := url.PathUnescape(address)
	anywhere := func(r rune) bool { return r == '#' || unicode.IsControl(r) }
	inPath := func(r rune) bool { return r == '\\' || unicode.IsSpace(r) || unicode.IsControl(r) }
	if err != nil || address != "/app" && !strings.HasPrefix(address, "/app/") ||
		strings.ContainsFunc(next, anywhere) || strings.ContainsFunc(decoded, inPath) || path.Clean(decoded) != strings.TrimSuffix(decoded, "/") {
		return "/app"
	}
	return next
}
