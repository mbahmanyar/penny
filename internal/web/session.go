package web

import (
	"errors"
	"net/http"
	"net/url"

	"github.com/gin-gonic/gin"

	"penny/internal/users"
)

const userKey = "user"

// cookieName has the __Host- prefix on HTTPS, which stops other subdomains from
// setting this cookie.
func (s *Server) cookieName() string {
	if s.https {
		return "__Host-penny_session"
	}
	return "penny_session"
}

func (s *Server) setSession(c *gin.Context, token string, maxAge int) {
	http.SetCookie(c.Writer, &http.Cookie{ //nolint:gosec // Secure is off only when BASE_URL is plain HTTP
		Name: s.cookieName(), Value: token, Path: "/", MaxAge: maxAge,
		HttpOnly: true, Secure: s.https, SameSite: http.SameSiteLaxMode,
	})
}

func (s *Server) signIn(c *gin.Context, token string) {
	s.setSession(c, token, int(users.SessionLength.Seconds()))
}

// requireUser loads the signed-in user, freshly for every request, so that a
// deactivation or role change applies at once.
func (s *Server) requireUser(c *gin.Context) {
	cookie, err := c.Request.Cookie(s.cookieName())
	if err == nil {
		var u users.User
		if u, err = s.users.UserBySession(c.Request.Context(), cookie.Value); err == nil {
			c.Set(userKey, u)
			return
		}
		if !errors.Is(err, users.ErrNotFound) {
			s.fail(c, err)
			return
		}
		s.setSession(c, "", -1)
	}
	if c.GetHeader("HX-Request") != "" {
		// htmx would follow a redirect and find no list on the login page.
		c.Header("HX-Redirect", "/login")
		c.AbortWithStatus(http.StatusOK)
		return
	}
	to := "/login"
	if c.Request.Method == http.MethodGet {
		to += "?next=" + url.QueryEscape(c.Request.URL.RequestURI())
	}
	c.Redirect(http.StatusSeeOther, to)
	c.Abort()
}

func currentUser(c *gin.Context) (users.User, bool) {
	value, _ := c.Get(userKey)
	u, ok := value.(users.User)
	return u, ok
}
