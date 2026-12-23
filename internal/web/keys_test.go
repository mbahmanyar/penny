package web

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"
)

var keyPattern = regexp.MustCompile(`penny_[A-Z2-7]{32}`)

func keyValues(name, scope, expiresOn string) url.Values {
	return url.Values{"name": {name}, "scope": {scope}, "expires_on": {expiresOn}}
}

// newKey creates a key through the pages and returns it.
func (s *site) newKey(cookie *http.Cookie, values url.Values) string {
	s.t.Helper()
	res := s.post("/app/settings/keys", values, cookie)
	wantStatus(s.t, "create a key", res, 200)
	whole := keyPattern.FindString(body(s.t, res))
	if whole == "" {
		s.t.Fatal("no key on the page")
	}
	return whole
}

func TestNewKeyForm(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	wantOnPage(t, "settings", body(t, s.get("/app/settings", admin)), `href="/app/settings/keys/new"`, "Create API key")

	res := s.get("/app/settings/keys/new", admin)
	wantStatus(t, "form", res, 200)
	page := body(t, res)
	wantOnPage(t, "form", page, `action="/app/settings/keys"`, `name="name"`, `name="scope"`,
		`<option value="read" selected>Read</option>`, `<option value="read-write">Read and write</option>`,
		`name="expires_on" type="date"`, "Last day (optional)", "(UTC)")
	input := regexp.MustCompile(`<input id="expires_on"[^>]*>`).FindString(page)
	if input == "" || strings.Contains(input, "required") {
		t.Errorf("the last day is not an optional field: %q", input)
	}
}

func TestCreateKeyThroughThePages(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	member := s.addUser(admin, "member@example.com", "user")
	s.logs.Reset()

	res := s.post("/app/settings/keys", keyValues("Shop script", "read-write", "2099-12-31"), member)
	wantStatus(t, "create", res, 200)
	if got := res.Header.Get("Cache-Control"); got != "private, no-store" {
		t.Errorf("Cache-Control %q", got)
	}
	if res.Header.Get("Location") != "" || len(res.Cookies()) != 0 {
		t.Errorf("headers: %v", res.Header)
	}
	page := body(t, res)
	whole := keyPattern.FindString(page)
	if whole == "" {
		t.Fatal("no key on the page")
	}
	wantOnPage(t, "new key", page, `value="`+whole+`"`, `data-copy="`+whole+`"`, `data-copy-name="key"`, "readonly", "Shop script",
		"will not be shown again")
	if n := s.count(`SELECT count(*) FROM api_keys k JOIN users u ON u.id = k.user_id WHERE u.email = 'member@example.com'
		AND k.name = 'Shop script' AND k.scope = 'read-write' AND k.expires_on = '2099-12-31'`); n != 1 {
		t.Errorf("%d keys stored", n)
	}
	if u, key, err := s.users.UserByKey(t.Context(), whole); err != nil || u.Email != "member@example.com" || !key.CanWrite() {
		t.Errorf("the key: %+v, %+v, %v", u, key, err)
	}

	secret := whole[len("penny_"):]
	for _, path := range []string{"/app/settings", "/app/settings/keys/new", "/app"} {
		wantNotOnPage(t, path, body(t, s.get(path, member)), secret)
	}
	wantNotOnPage(t, "log", s.logs.String(), secret)
	if !strings.Contains(s.logs.String(), "/app/settings/keys") {
		t.Error("the request is not in the log")
	}

	if another := s.newKey(member, keyValues("Shop script", "read", "")); another == whole {
		t.Error("the same key twice")
	}
	if n := s.count("SELECT count(*) FROM api_keys WHERE scope = 'read' AND expires_on IS NULL"); n != 1 {
		t.Errorf("%d keys that only read and do not expire", n)
	}
}

func TestRefusedKeys(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	yesterday := time.Now().UTC().AddDate(0, 0, -1).Format(time.DateOnly)
	for what, tc := range map[string]struct {
		values         url.Values
		field, message string
	}{
		"no name":       {keyValues("  ", "read", ""), "name", "Enter a name."},
		"a long name":   {keyValues(strings.Repeat("a", 101), "read", ""), "name", "Use at most 100 characters."},
		"an odd right":  {keyValues("Script", "admin", ""), "scope", "Choose what the key may do."},
		"no right":      {keyValues("Script", "", ""), "scope", "Choose what the key may do."},
		"no such day":   {keyValues("Script", "read", "2099-02-30"), "expires_on", "Enter a day that exists"},
		"a day gone by": {keyValues("Script", "read", yesterday), "expires_on", "Choose today or a later day."},
	} {
		res := s.post("/app/settings/keys", tc.values, admin)
		wantStatus(t, what, res, 422)
		page := body(t, res)
		wantOnPage(t, what, page, `id="`+tc.field+`-note">`+tc.message, `aria-describedby="`+tc.field+`-note"`,
			"Please correct the marked fields.")
		if keyPattern.MatchString(page) {
			t.Errorf("%s: a key is shown", what)
		}
	}
	page := body(t, s.post("/app/settings/keys", keyValues("Kept name", "read-write", yesterday), admin))
	wantOnPage(t, "typed values", page, `value="Kept name"`, `<option value="read-write" selected>`, `value="`+yesterday+`"`)
	if n := s.count("SELECT count(*) FROM api_keys"); n != 0 {
		t.Errorf("%d keys were created", n)
	}
}

func TestOnlySignedInPeopleCreateKeys(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	wantRedirect(t, "form without a session", s.get("/app/settings/keys/new"), "/login?next=%2Fapp%2Fsettings%2Fkeys%2Fnew")
	values := keyValues("Script", "read", "")
	wantRedirect(t, "create without a session", s.post("/app/settings/keys", values), "/login")

	r := s.postRequest("/app/settings/keys", values)
	r.Header.Set("Sec-Fetch-Site", "cross-site")
	r.AddCookie(admin)
	res := s.do(r)
	wantStatus(t, "from another site", res, 403)
	if keyPattern.MatchString(body(t, res)) {
		t.Error("a key is shown")
	}
	if n := s.count("SELECT count(*) FROM api_keys"); n != 0 {
		t.Errorf("%d keys were created", n)
	}
}
