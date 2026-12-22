package web

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"penny/internal/analytics"
	"penny/internal/attempts"
	"penny/internal/links"
	"penny/internal/users"
)

// lookupWait keeps visitors from waiting for a database that does not answer.
const lookupWait = 3 * time.Second

// followLink sends a visitor to the destination of a short link.
func (s *Server) followLink(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), lookupWait)
	defer cancel()
	var proof string
	if cookie, err := c.Request.Cookie(s.unlockCookieName(c.Param("slug"))); err == nil {
		proof = cookie.Value
	}
	arrival, err := s.links.Visit(ctx, c.Param("slug"), proof)
	if err == nil {
		s.sendAway(c, http.StatusFound, arrival.Address)
		s.countVisit(c, arrival)
		return
	}
	s.visitFailed(c, err)
}

// countVisit hands over a visit to be recorded. Call it after the redirect is
// written. It never waits, and keeps nothing of the request.
func (s *Server) countVisit(c *gin.Context, arrival links.Arrival) {
	if arrival.LinkID == 0 || c.Request.Method == http.MethodHead {
		return
	}
	address, _ := s.visitorAddress(c)
	src := c.Request.URL.Query()["src"]
	s.recorder.Record(analytics.Visit{
		Time: time.Now(), LinkID: arrival.LinkID, Address: address, BrowserName: c.Request.UserAgent(),
		Referrer: c.Request.Referer(), Country: s.visitorCountry(c), Host: c.Request.Host,
		QR: len(src) == 1 && src[0] == "qr",
	})
}

// unlockWait covers the lookup and a password check that may wait for a slot.
const unlockWait = 10 * time.Second

// unlockLink checks a link password that a visitor entered.
func (s *Server) unlockLink(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), unlockWait)
	defer cancel()
	// PostFormValue ignores the query, so a malformed one cannot stop the link.
	password := c.Request.PostFormValue("password")
	from, _ := s.visitorAddress(c)
	arrival, proof, err := s.links.Unlock(ctx, c.Param("slug"), password, from)
	var limit attempts.TooManyAttempts
	switch {
	case err == nil:
		if proof.Value != "" {
			s.setUnlockCookie(c, c.Param("slug"), proof)
		}
		s.sendAway(c, http.StatusSeeOther, arrival.Address)
		s.countVisit(c, arrival)
	case errors.As(err, &limit):
		s.passwordPage(c, http.StatusTooManyRequests, form{Notice: tooMany(c, limit)})
	case errors.Is(err, links.ErrWrongPassword):
		s.passwordPage(c, http.StatusUnprocessableEntity, form{Notice: "Wrong password. Check it and try again."})
	case errors.Is(err, links.ErrEmptyPassword):
		s.passwordPage(c, http.StatusUnprocessableEntity, form{Notice: "Enter the password."})
	default:
		s.visitFailed(c, err)
	}
}

// visitFailed answers a visit that does not lead to an address.
func (s *Server) visitFailed(c *gin.Context, err error) {
	switch {
	case errors.Is(err, links.ErrLocked):
		s.passwordPage(c, http.StatusOK, form{})
	case errors.Is(err, users.ErrNotFound):
		s.unknownPage(c)
	case errors.Is(err, links.ErrDisabled):
		s.visitorPage(c, http.StatusGone, "Link no longer available", "This link has been switched off.")
	case errors.Is(err, links.ErrExpired):
		s.visitorPage(c, http.StatusGone, "Link no longer available", "This link has expired.")
	default:
		s.log.Error("short link failed", "request_id", c.GetString(requestIDKey), "error", err)
		s.visitorPage(c, http.StatusServiceUnavailable, "Temporarily unavailable",
			"This link cannot be opened right now. Please try again in a moment.")
	}
}

// bareDomain answers when someone opens the domain without a slug.
func (s *Server) bareDomain(c *gin.Context) {
	if s.root != "" {
		s.sendAway(c, http.StatusFound, s.root)
		return
	}
	c.Redirect(http.StatusFound, s.baseURL.String()+"/app")
}

// sendAway redirects to another site. The browser would apply Penny's own
// referrer policy to the next request as well, and the site could no longer see
// where its visitors come from.
func (s *Server) sendAway(c *gin.Context, status int, address string) {
	c.Writer.Header().Del("Referrer-Policy")
	c.Redirect(status, address)
}

// passwordPage asks a visitor for a link's password. It shows nothing about the
// link, not even its title.
func (s *Server) passwordPage(c *gin.Context, status int, f form) {
	c.Header("Content-Security-Policy", unlockPolicy)
	c.Abort()
	s.render(c, status, "link_password.html", view{Title: "Password required", Narrow: true, Visitor: true, Data: f})
}

// unlockCookieName names the cookie that proves a browser entered a link's
// password. Paths match in exact letter case, so the cookie is set on "/" and
// its name holds the slug in lowercase. The __Host- prefix stops other
// subdomains from setting it.
func (s *Server) unlockCookieName(slug string) string {
	name := "penny_unlock_" + strings.ToLower(slug)
	if s.https {
		name = "__Host-" + name
	}
	return name
}

func (s *Server) setUnlockCookie(c *gin.Context, slug string, proof links.Proof) {
	http.SetCookie(c.Writer, &http.Cookie{ //nolint:gosec // Secure is off only when BASE_URL is plain HTTP
		Name: s.unlockCookieName(slug), Value: proof.Value, Path: "/", MaxAge: int(links.UnlockLength.Seconds()),
		HttpOnly: true, Secure: s.https, SameSite: http.SameSiteLaxMode,
	})
}

// shortAddress is the full address of a short link.
func (s *Server) shortAddress(slug string) string { return s.baseURL.String() + "/" + slug }
