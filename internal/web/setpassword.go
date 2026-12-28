package web

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"penny/internal/users"
)

type setPasswordData struct {
	form
	Email, Token string
}

// setPasswordForm shows the form without using up the link, because chat apps
// open links to build a preview.
func (s *Server) setPasswordForm(c *gin.Context) {
	s.renderSetPassword(c, http.StatusOK, form{})
}

func (s *Server) setPassword(c *gin.Context) {
	session, err := s.users.UseLink(c.Request.Context(), c.Param("token"), c.Request.PostForm.Get("password"))
	var problems users.FieldErrors
	switch {
	case errors.As(err, &problems):
		s.renderSetPassword(c, http.StatusUnprocessableEntity, form{Problems: problems})
	case errors.Is(err, users.ErrNotFound):
		s.deadLink(c)
	case err != nil:
		s.fail(c, err)
	default:
		s.signIn(c, session)
		c.Redirect(http.StatusSeeOther, "/app")
	}
}

func (s *Server) renderSetPassword(c *gin.Context, status int, f form) {
	token := c.Param("token")
	u, err := s.users.LinkUser(c.Request.Context(), token)
	switch {
	case errors.Is(err, users.ErrNotFound):
		s.deadLink(c)
	case err != nil:
		s.fail(c, err)
	default:
		s.render(c, status, "setpassword.html", view{Title: "Choose a password", Narrow: true,
			Data: setPasswordData{form: f, Email: u.Email, Token: token}})
	}
}

func (s *Server) deadLink(c *gin.Context) {
	s.errorPage(c, http.StatusNotFound, "This link no longer works",
		"It was already used, cancelled or replaced by a newer one, or is older than 72 hours. Ask your admin for a new link.")
}
