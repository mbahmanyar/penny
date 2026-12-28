package web

import (
	"context"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"penny/internal/users"
)

type settingsData struct {
	form
	Done string
	Keys []users.APIKey
}

// settingsDone are the messages that can follow a change.
var settingsDone = map[string]string{
	"password": "Your password is changed. Your other devices are logged out.",
	"revoked":  "The API key is revoked.",
}

func (s *Server) settings(c *gin.Context) {
	s.renderSettings(c, http.StatusOK, settingsData{Done: settingsDone[c.Query("done")]})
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
	ctx, cancel := context.WithTimeout(c.Request.Context(), s.signInWait)
	defer cancel()
	err = s.users.ChangePassword(ctx, u, cookie.Value, in.Get("current_password"), in.Get("password"), from)
	var problems users.FieldErrors
	var limit users.TooManyAttempts
	switch {
	case errors.As(err, &problems):
		s.renderSettings(c, http.StatusUnprocessableEntity, settingsData{form: form{Problems: problems}})
	case errors.As(err, &limit):
		s.renderSettings(c, http.StatusTooManyRequests, settingsData{form: form{Notice: tooMany(c, limit)}})
	case err != nil:
		// The time can also run out while the database stores the change.
		s.signInFailed(c, err, "Penny could not finish in time. Your password may already be changed, so try the new one too.")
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
	actor, _ := currentUser(c)
	var err error
	if data.Keys, err = s.users.ListKeys(c.Request.Context(), actor); err != nil {
		s.fail(c, err)
		return
	}
	s.render(c, status, "settings.html", view{Title: "Settings", Data: data})
}
