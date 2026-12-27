package web

import (
	"encoding/base64"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"

	"penny/internal/links"
	"penny/internal/users"
)

// What is wrong with a request before any rule about links applies.
const (
	notText       = "Send a text."
	notAList      = "Send a list of texts."
	notAnObject   = "Send an object."
	notATime      = "Send a time with its offset from UTC, like 2030-12-31T18:00:00Z."
	unknownField  = "This field does not exist here, or cannot be set."
	unknownParam  = "This query parameter does not exist here."
	repeatedParam = "Send this query parameter only once."
	badCursor     = "Send next_cursor from the page before, unchanged."
)

// readQuery reads the query, or ends the request if it is unreadable. It returns
// what is wrong with the parameters: only the known ones may be there, once each.
func (s *Server) readQuery(c *gin.Context, known ...string) (query url.Values, problems users.FieldErrors, ok bool) {
	raw := c.Request.URL.RawQuery
	query, err := url.ParseQuery(raw)
	if text, _ := url.QueryUnescape(raw); err != nil || !utf8.ValidString(text) {
		s.apiError(c, codeInvalidRequest, nil)
		return nil, nil, false
	}
	problems = users.FieldErrors{}
	for name, values := range query {
		if !slices.Contains(known, name) {
			problems[name] = unknownParam
		} else if len(values) > 1 {
			problems[name] = repeatedParam
		}
	}
	return query, problems, true
}

// noParams is readQuery for an address without parameters. It ends the request if
// there are any.
func (s *Server) noParams(c *gin.Context) bool {
	_, problems, ok := s.readQuery(c)
	if ok && len(problems) > 0 {
		s.apiError(c, codeInvalidFields, problems)
	}
	return ok && len(problems) == 0
}

// cursorText is a place in a list as programs send it back. It holds nothing
// secret and is not signed: the list shows only the person's own links, wherever
// it starts.
func cursorText(at links.Mark) string {
	return base64.RawURLEncoding.EncodeToString(fmt.Appendf(nil, "%d.%d", at.CreatedAt.UnixMicro(), at.ID))
}

// readCursor is the reverse of cursorText. It refuses a time that no link can
// have and the database may not know.
func readCursor(text string) (links.Mark, bool) {
	decoded, err := base64.RawURLEncoding.DecodeString(text)
	micros, id, _ := strings.Cut(string(decoded), ".")
	created, timeErr := strconv.ParseInt(micros, 10, 64)
	number, idErr := strconv.ParseInt(id, 10, 64)
	at := links.Mark{CreatedAt: time.UnixMicro(created).UTC(), ID: number}
	year := at.CreatedAt.Year()
	return at, err == nil && timeErr == nil && idErr == nil && year >= 1 && year <= 9999
}

// sentFields are the parts of a JSON object. Reading one takes it out, so that
// those left over at the end are unknown.
type sentFields struct {
	parts    map[string]jsontext.Value
	prefix   string // before the names in problems
	problems users.FieldErrors
}

// sentBody is the body of a request as receiveBody read it, and why it ended
// early, if it did.
type sentBody struct {
	text []byte
	err  error
}

// readBody reads the fields in the body, or ends the request if it is not one JSON object.
// Problems with the fields are added to those given. The errors of reading are
// not logged: they can quote the body or the visitor's address.
func (s *Server) readBody(c *gin.Context, problems users.FieldErrors) (sentFields, bool) {
	value, _ := c.Get(sentBodyKey)
	sent, _ := value.(sentBody)
	var tooLarge *http.MaxBytesError
	if errors.As(sent.err, &tooLarge) {
		s.apiError(c, codeTooLarge, nil)
		return sentFields{}, false
	}
	var parts map[string]jsontext.Value
	// This also refuses repeated names, invalid characters and text at the end.
	if sent.err != nil || json.Unmarshal(sent.text, &parts) != nil || parts == nil {
		s.apiError(c, codeInvalidRequest, nil)
		return sentFields{}, false
	}
	return sentFields{parts: parts, problems: problems}, true
}

func (f sentFields) add(name, problem string) {
	// A query parameter of the same name was refused first.
	if name = f.prefix + name; f.problems[name] == "" {
		f.problems[name] = problem
	}
}

// refuseFields ends the request with everything that is wrong: what reading found, which
// says more about a field, and what the rules of the service add.
func (s *Server) refuseFields(c *gin.Context, found, rules users.FieldErrors) {
	all := apiNames(rules)
	maps.Copy(all, found)
	s.apiError(c, codeInvalidFields, all)
}

// take returns a part, or nil if it was not sent.
func (f sentFields) take(name string) jsontext.Value {
	part := f.parts[name]
	delete(f.parts, name)
	return part
}

func isNull(part jsontext.Value) bool { return string(part) == "null" }

// read takes a part and reads it into the type of to, where null gives the zero
// value. It returns nil if the part was not sent, or has another type.
func read[T any](f sentFields, name, problem string) *T {
	part := f.take(name)
	if part == nil {
		return nil
	}
	to := new(T)
	if json.Unmarshal(part, to) != nil {
		f.add(name, problem)
		return nil
	}
	return to
}

// text reads a text, where null is an empty one.
func (f sentFields) text(name string) *string { return read[string](f, name, notText) }

// refuseRest names every part that nothing has read.
func (f sentFields) refuseRest() {
	for name := range f.parts {
		f.add(name, unknownField)
	}
}

// patch reads the fields of a link, except for the slug. It only turns them into
// their types; the rules are in the service.
func (f sentFields) patch() links.Patch {
	p := links.Patch{
		Destination: f.text("destination"), Title: f.text("title"), Fallback: f.text("fallback_url"),
		Status: f.text("status"), Tags: f.tags(),
	}
	f.readUTM(&p)
	if at := f.text("expires_at"); at != nil {
		p.SetExpiry = true
		if *at != "" {
			p.ExpiresAt = new(time.Time)
			// Unlike time.Parse, this takes RFC 3339 and nothing else.
			if p.ExpiresAt.UnmarshalText([]byte(*at)) != nil {
				p.SetExpiry, p.ExpiresAt = false, nil
				f.add("expires_at", notATime)
			}
		}
	}
	// An empty password is not a removal: a program's variable may not be set.
	if isNull(f.parts["password"]) {
		f.take("password")
		p.RemovePassword = true
	} else {
		p.Password = f.text("password")
	}
	return p
}

func (f sentFields) tags() *[]string {
	list := read[[]*string](f, "tags", notAList)
	if list == nil {
		return nil
	}
	tags := make([]string, 0, len(*list))
	for _, tag := range *list {
		if tag == nil { // null in the list
			f.add("tags", notAList)
			return nil
		}
		tags = append(tags, *tag)
	}
	return &tags
}

// readUTM reads the five UTM fields, of which null empties all.
func (f sentFields) readUTM(p *links.Patch) {
	fields := map[string]**string{
		"source": &p.UTMSource, "medium": &p.UTMMedium, "campaign": &p.UTMCampaign, "term": &p.UTMTerm, "content": &p.UTMContent,
	}
	if isNull(f.parts["utm"]) {
		f.take("utm")
		for _, to := range fields {
			*to = new(string)
		}
		return
	}
	parts := read[map[string]jsontext.Value](f, "utm", notAnObject)
	if parts == nil {
		return
	}
	utm := sentFields{parts: *parts, prefix: "utm.", problems: f.problems}
	for name, to := range fields {
		*to = utm.text(name)
	}
	utm.refuseRest()
}

// apiNames gives the problems that a service found the names that the API uses:
// utm.source where the forms have utm_source.
func apiNames(problems users.FieldErrors) users.FieldErrors {
	named := make(users.FieldErrors, len(problems))
	for name, problem := range problems {
		if rest, ok := strings.CutPrefix(name, "utm_"); ok {
			name = "utm." + rest
		}
		named[name] = problem
	}
	return named
}
