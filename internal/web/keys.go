package web

import (
	"errors"
	"net/http"
	"net/url"

	"github.com/gin-gonic/gin"

	"penny/internal/users"
)

// newKeyData is the page that shows a new key.
type newKeyData struct {
	Name string
	Key  string // the whole key, which cannot be shown again
}

func (s *Server) newKeyForm(c *gin.Context) {
	s.renderKeyForm(c, http.StatusOK, form{Values: url.Values{"scope": {users.ScopeRead}}})
}

// createKey answers with the new key itself, without a redirect: the key must
// not be in an address, and Penny keeps no copy to show later.
func (s *Server) createKey(c *gin.Context) {
	actor, _ := currentUser(c)
	in := c.Request.PostForm
	key, whole, err := s.users.CreateKey(c.Request.Context(), actor,
		users.KeyInput{Name: in.Get("name"), Scope: in.Get("scope"), ExpiresOn: in.Get("expires_on")})
	var problems users.FieldErrors
	switch {
	case errors.As(err, &problems):
		s.renderKeyForm(c, http.StatusUnprocessableEntity, form{Values: in, Problems: problems})
	case err != nil:
		s.refused(c, err)
	default:
		s.render(c, http.StatusOK, "key_created.html",
			view{Title: "New API key", Narrow: true, Data: newKeyData{Name: key.Name, Key: whole}})
	}
}

func (s *Server) renderKeyForm(c *gin.Context, status int, f form) {
	s.render(c, status, "key_new.html", view{Title: "Create API key", Data: f})
}
