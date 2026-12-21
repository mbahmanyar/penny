package web

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"penny/internal/users"
)

type settingsData struct {
	form
	Changed bool
}

func (s *Server) settings(c *gin.Context) {
	s.renderSettings(c, http.StatusOK, settingsData{Changed: c.Query("done") == "password"})
}

func (s *Server) changePassword(c *gin.Context) {
	u, _ := currentUser(c)
	cookie, err := c.Request.Cookie(s.cookieName())
	if err != nil {
		s.fail(c, err) // requireUser has already read this cookie
		return
	}
	in := c.Request.PostForm
	from, _ := s.visitorAddress(c)
	err = s.users.ChangePassword(c.Request.Context(), u, cookie.Value, in.Get("current_password"), in.Get("password"), from)
	var problems users.FieldErrors
	var limit users.TooManyAttempts
	switch {
	case errors.As(err, &problems):
		s.renderSettings(c, http.StatusUnprocessableEntity, settingsData{form: form{Problems: problems}})
	case errors.As(err, &limit):
		s.renderSettings(c, http.StatusTooManyRequests, settingsData{form: form{Notice: tooMany(c, limit)}})
	case err != nil:
		s.fail(c, err)
	default:
		c.Redirect(http.StatusSeeOther, "/app/settings?done=password")
	}
}

func (s *Server) logOutEverywhere(c *gin.Context) {
	u, _ := currentUser(c)
	if err := s.users.LogOutEverywhere(c.Request.Context(), u); err != nil {
		s.fail(c, err)
		return
	}
	s.setSession(c, "", -1)
	c.Redirect(http.StatusSeeOther, "/login")
}

func (s *Server) renderSettings(c *gin.Context, status int, data settingsData) {
	s.render(c, status, "settings.html", view{Title: "Settings", Data: data})
}
