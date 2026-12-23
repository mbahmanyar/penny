package web

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"

	"github.com/gin-gonic/gin"

	"penny/internal/users"
)

type userFormData struct {
	form
	Account users.User // zero when adding a user
}

type linkData struct {
	Account users.User
	Link    string
	New     bool // the account was just added, so it has no API keys
}

// userDone are the messages that can follow a change.
var userDone = map[string]string{
	"saved":       "The changes are saved.",
	"deactivated": "The account is deactivated. This person can no longer log in.",
	"reactivated": "The account is active again.",
	"removed":     "The account is removed.",
}

func (s *Server) listUsers(c *gin.Context) {
	actor, _ := currentUser(c)
	list, err := s.users.ListUsers(c.Request.Context(), actor)
	if err != nil {
		s.refused(c, err)
		return
	}
	s.render(c, http.StatusOK, "users.html", view{Title: "Users", Data: struct {
		Users []users.User
		Done  string
	}{list, userDone[c.Query("done")]}})
}

func (s *Server) newUser(c *gin.Context) {
	if actor, _ := currentUser(c); !actor.IsAdmin() {
		s.notFound(c)
		return
	}
	s.renderUserForm(c, http.StatusOK, userFormData{form: form{Values: url.Values{"role": {users.RoleUser}}}})
}

func (s *Server) addUser(c *gin.Context) {
	actor, _ := currentUser(c)
	u, token, err := s.users.AddUser(c.Request.Context(), actor, userInput(c))
	var problems users.FieldErrors
	switch {
	case errors.As(err, &problems):
		s.renderUserForm(c, http.StatusUnprocessableEntity, userFormData{form: form{Values: c.Request.PostForm, Problems: problems}})
	case err != nil:
		s.refused(c, err)
	default:
		s.renderLink(c, linkData{Account: u, New: true}, token)
	}
}

func (s *Server) editUserForm(c *gin.Context) {
	if u, ok := s.pathUser(c); ok {
		values := url.Values{"name": {u.Name}, "email": {u.Email}, "role": {u.Role}}
		s.renderUserForm(c, http.StatusOK, userFormData{form: form{Values: values}, Account: u})
	}
}

func (s *Server) editUser(c *gin.Context) {
	u, ok := s.pathUser(c)
	if !ok {
		return
	}
	actor, _ := currentUser(c)
	err := s.users.EditUser(c.Request.Context(), actor, u.ID, userInput(c))
	var problems users.FieldErrors
	if errors.As(err, &problems) {
		s.renderUserForm(c, http.StatusUnprocessableEntity,
			userFormData{form: form{Values: c.Request.PostForm, Problems: problems}, Account: u})
		return
	}
	s.finish(c, err, "saved")
}

func (s *Server) newPasswordLink(c *gin.Context) {
	u, ok := s.pathUser(c)
	if !ok {
		return
	}
	actor, _ := currentUser(c)
	u, token, err := s.users.CreateLink(c.Request.Context(), actor, u.ID)
	if err != nil {
		s.refused(c, err)
		return
	}
	s.renderLink(c, linkData{Account: u}, token)
}

func userInput(c *gin.Context) users.UserInput {
	in := c.Request.PostForm
	return users.UserInput{Name: in.Get("name"), Email: in.Get("email"), Role: in.Get("role")}
}

// pathUser loads the user named in the path, or ends the request.
func (s *Server) pathUser(c *gin.Context) (users.User, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		s.notFound(c)
		return users.User{}, false
	}
	actor, _ := currentUser(c)
	u, err := s.users.GetUser(c.Request.Context(), actor, id)
	if err != nil {
		s.refused(c, err)
		return users.User{}, false
	}
	return u, true
}

func (s *Server) renderUserForm(c *gin.Context, status int, data userFormData) {
	title := "Add user"
	if data.Account.ID != 0 {
		title = "Edit user"
	}
	s.render(c, status, "user_form.html", view{Title: title, Data: data})
}

func (s *Server) renderLink(c *gin.Context, data linkData, token string) {
	data.Link = s.baseURL.String() + "/set-password/" + token
	s.render(c, http.StatusOK, "user_link.html", view{Title: "Set-password link", Data: data})
}

// finish ends a change to a user.
func (s *Server) finish(c *gin.Context, err error, done string) {
	if err != nil {
		s.refused(c, err)
		return
	}
	c.Redirect(http.StatusSeeOther, "/app/users?done="+done)
}

// refused explains why a change to a user was not made.
func (s *Server) refused(c *gin.Context, err error) {
	const title = "This change is not possible"
	switch {
	case errors.Is(err, users.ErrNotFound):
		s.notFound(c)
	case errors.Is(err, users.ErrLastAdmin):
		s.errorPage(c, http.StatusConflict, title,
			"This is the last active admin. Make someone else an admin first, or nobody could manage users.")
	case errors.Is(err, users.ErrOwnAccount):
		s.errorPage(c, http.StatusConflict, title, "You cannot remove your own account. Another admin can do it.")
	case errors.Is(err, users.ErrDeactivated):
		s.errorPage(c, http.StatusConflict, title, "This account is deactivated. Reactivate it first.")
	default:
		s.fail(c, err)
	}
}
