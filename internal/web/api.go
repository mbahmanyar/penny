package web

import (
	"context"
	_ "embed"
	"encoding/json/v2"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"penny/internal/attempts"
	"penny/internal/links"
	"penny/internal/users"
)

// isAPI reports whether the request is for the API, known address or not. All
// its answers are for programs, so the shared middleware and error pages ask
// this. No page has such an address.
func isAPI(c *gin.Context) bool { return strings.HasPrefix(c.Request.URL.Path, "/api/") }

// openAPIPath is the one address under /api/ that needs no key.
const openAPIPath = "/api/openapi.yaml"

//go:embed openapi.yaml
var openAPI []byte

// apiDescription sends the description of the API, for people and their tools.
func (s *Server) apiDescription(c *gin.Context) { c.Data(http.StatusOK, "application/yaml", openAPI) }

// The codes of errors, which programs rely on. They must not change.
const (
	codeInvalidRequest = "invalid_request"
	codeInvalidKey     = "invalid_key"
	codeReadOnlyKey    = "read_only_key"
	codeNotFound       = "not_found"
	codeSlugTaken      = "slug_taken"
	codeLinkHeld       = "link_held"
	codeTooLarge       = "too_large"
	codeInvalidFields  = "invalid_fields"
	codeRateLimited    = "rate_limited"
	codeInternal       = "internal"
)

// apiErrors holds the status and the message, which is for people, of each code.
var apiErrors = map[string]struct {
	status  int
	message string
}{
	codeInvalidRequest: {http.StatusBadRequest, "Penny could not read this request. The body must be one JSON object, and the query must be encoded correctly."},
	codeInvalidKey:     {http.StatusUnauthorized, "Send an API key that works, as \"Authorization: Bearer <key>\"."},
	codeReadOnlyKey:    {http.StatusForbidden, "This key may only read. Use one that may read and write."},
	codeNotFound:       {http.StatusNotFound, "There is nothing here, or you do not have access to it."},
	codeSlugTaken:      {http.StatusConflict, "This slug is already taken. Choose another one."},
	codeLinkHeld:       {http.StatusConflict, "An admin switched this link off. Ask an admin to switch it on."},
	codeTooLarge:       {http.StatusRequestEntityTooLarge, "The body is larger than 64 KB."},
	codeInvalidFields:  {http.StatusUnprocessableEntity, "Some fields are not valid."},
	codeRateLimited:    {http.StatusTooManyRequests, "Too many requests with this key. Retry-After says how many seconds to wait."},
	codeInternal:       {http.StatusInternalServerError, "Something went wrong. Please try again in a moment."},
}

// apiCodeFor is the code for an error that the pages and the API share.
func apiCodeFor(status int) string {
	switch status {
	case http.StatusNotFound:
		return codeNotFound
	case http.StatusRequestEntityTooLarge:
		return codeTooLarge
	}
	return codeInternal
}

// errorAnswer is an error as the API shows it.
type errorAnswer struct {
	Error problemAnswer `json:"error"`
}

type problemAnswer struct {
	Code    string            `json:"code"`
	Message string            `json:"message"`
	Fields  users.FieldErrors `json:"fields,omitzero"`
}

// apiError ends the request, with the status of the code. The fields belong to
// codeInvalidFields alone.
func (s *Server) apiError(c *gin.Context, code string, fields users.FieldErrors) {
	s.apiErrorAs(c, apiErrors[code].status, code, fields)
}

// apiErrorAs is apiError with another status: codeInternal can also be a 503.
// Every error of the API is written here.
func (s *Server) apiErrorAs(c *gin.Context, status int, code string, fields users.FieldErrors) {
	c.Abort()
	s.sendJSON(c, status, errorAnswer{problemAnswer{Code: code, Message: apiErrors[code].message, Fields: fields}})
}

// sendJSON writes an answer of the API. It is built first, so that an error never
// leaves half of it, or an empty success.
func (s *Server) sendJSON(c *gin.Context, status int, answer any) {
	text, err := json.Marshal(answer, json.Deterministic(true))
	if err != nil {
		s.fail(c, err)
		return
	}
	c.Data(status, "application/json; charset=utf-8", text)
}

// apiRefused answers when a service did not do what was asked.
func (s *Server) apiRefused(c *gin.Context, err error) {
	var problems users.FieldErrors
	switch {
	case errors.Is(err, links.ErrSlugTaken): // before the fields, which it also has
		s.apiError(c, codeSlugTaken, nil)
	case errors.As(err, &problems):
		s.apiError(c, codeInvalidFields, apiNames(problems))
	case errors.Is(err, links.ErrHeld):
		s.apiError(c, codeLinkHeld, nil)
	case errors.Is(err, users.ErrNotFound):
		s.apiError(c, codeNotFound, nil)
	default:
		s.fail(c, err)
	}
}

const (
	apiKeyKey   = "api_key"
	sentBodyKey = "sent_body"
)

// receiveBody waits for the body before requireKey looks at the key, so that a key
// that was stopped in the meantime changes nothing. What is wrong with the body is
// for readBody to say, after the key was accepted.
func (s *Server) receiveBody(c *gin.Context) {
	if c.Request.Method != http.MethodPost && c.Request.Method != http.MethodPatch {
		return // the others ignore a body
	}
	text, err := io.ReadAll(c.Request.Body) // at most maxBody
	c.Set(sentBodyKey, sentBody{text, err})
	if err != nil {
		// The server has cancelled the request, but the answer still depends on
		// the key and the link.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(c.Request.Context()), lookupWait)
		defer cancel()
		c.Request = c.Request.WithContext(ctx)
		c.Next()
	}
}

// requireKey finds the person that a key acts for, freshly for every request. It
// takes a key from the Authorization header only, and never a session. All keys
// that do not work get the same answer, and one that works is held to its limit.
func (s *Server) requireKey(c *gin.Context) {
	ctx := c.Request.Context()
	scheme, whole, _ := strings.Cut(c.GetHeader("Authorization"), " ")
	if !strings.EqualFold(scheme, "Bearer") {
		whole = ""
	}
	u, key, err := s.users.UserByKey(ctx, whole)
	if errors.Is(err, users.ErrNotFound) {
		c.Header("WWW-Authenticate", "Bearer")
		s.apiError(c, codeInvalidKey, nil)
		return
	}
	if err != nil {
		s.fail(c, err)
		return
	}
	c.Set(userKey, u)
	c.Set(apiKeyKey, key)
	var limit attempts.TooManyAttempts
	if errors.As(s.apiRequests.Take(attempts.Rule{Key: strconv.FormatInt(key.ID, 10), Limit: s.apiLimit}), &limit) {
		setRetryAfter(c, limit)
		s.apiError(c, codeRateLimited, nil)
		return
	}
	// This only informs the owner, so it does not stop the request.
	if err := s.users.NoteKeyUse(ctx, key.ID); err != nil {
		s.log.Error("note the use of an API key", "request_id", c.GetString(requestIDKey), "error", err)
	}
}

// requireWrite refuses a key that may only read. It comes after requireKey.
func (s *Server) requireWrite(c *gin.Context) {
	value, _ := c.Get(apiKeyKey)
	if key, ok := value.(users.APIKey); !ok || !key.CanWrite() {
		s.apiError(c, codeReadOnlyKey, nil)
	}
}
