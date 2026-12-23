package web

import (
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"penny/internal/attempts"
	"penny/internal/users"
)

func (s *Server) loginForm(c *gin.Context) {
	s.renderLogin(c, http.StatusOK, form{Values: c.Request.URL.Query()})
}

func (s *Server) login(c *gin.Context) {
	in := c.Request.PostForm
	from, _ := s.visitorAddress(c)
	session, err := s.users.SignIn(c.Request.Context(), in.Get("email"), in.Get("password"), from)
	var limit users.TooManyAttempts
	switch {
	case errors.As(err, &limit):
		s.renderLogin(c, http.StatusTooManyRequests, form{Values: in, Notice: tooMany(c, limit)})
	case errors.Is(err, users.ErrWrongCredentials):
		s.renderLogin(c, http.StatusUnprocessableEntity, form{Values: in, Notice: "Wrong email or password."})
	case err != nil:
		s.fail(c, err)
	default:
		s.signIn(c, session)
		c.Redirect(http.StatusSeeOther, safeNext(in.Get("next")))
	}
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

// safeNext allows only Penny's own pages as the place to go after signing in.
func safeNext(next string) string {
	if next == "/app" || strings.HasPrefix(next, "/app/") || strings.HasPrefix(next, "/app?") {
		return next
	}
	return "/app"
}
