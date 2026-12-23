package web

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"penny/internal/db/dbtest"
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

// keyRows returns the rows of the list of keys, by the name of the key.
func keyRows(t *testing.T, page string) (names []string, rows map[string]string) {
	t.Helper()
	rows = map[string]string{}
	_, page, _ = strings.Cut(page, "<table>")
	page, _, _ = strings.Cut(page, "</table>")
	for _, row := range regexp.MustCompile(`(?s)<tr>\s*<td.*?</tr>`).FindAllString(page, -1) {
		name := regexp.MustCompile(`<strong>(.*?)</strong>`).FindStringSubmatch(row)
		if name == nil {
			t.Fatalf("a row without a name: %s", row)
		}
		names = append(names, name[1])
		rows[name[1]] = row
	}
	return names, rows
}

func TestSettingsListTheKeys(t *testing.T) {
	// Five hours behind UTC, where midnight UTC is still the day before.
	s := newSiteIn(t, testBase, dbtest.Pool(t), time.FixedZone("behind", -5*60*60))
	admin := sessionCookie(t, s.post("/setup", s.setupValues()))
	member := s.addUser(admin, "member@example.com", "user")
	wantOnPage(t, "no keys", body(t, s.get("/app/settings", admin)), "You have no API keys.")

	whole := map[string]string{
		"Shop script": s.newKey(admin, keyValues("Shop script", "read-write", "2099-12-31")),
		"<b>Old</b>":  s.newKey(admin, keyValues("<b>Old</b>", "read", "")),
		"Unused":      s.newKey(admin, keyValues("Unused", "read", "")),
	}
	revoked := s.newKey(admin, keyValues("Revoked", "read", ""))
	s.newKey(member, keyValues("Member's", "read", ""))
	s.exec("UPDATE api_keys SET last_used_at = '2026-03-10 02:04:00+00' WHERE name = 'Shop script'")
	s.exec("UPDATE api_keys SET expires_on = '2020-01-01' WHERE name = '<b>Old</b>'")
	s.exec("UPDATE api_keys SET revoked_at = now() WHERE last4 = $1", revoked[len(revoked)-4:])

	for what, res := range map[string]*http.Response{
		"settings":                         s.get("/app/settings", admin),
		"settings after a failed password": s.post("/app/settings/password", passwords("wrong password", "a different password"), admin),
	} {
		page := body(t, res)
		names, rows := keyRows(t, page)
		if got := strings.Join(names, ", "); got != "Unused, &lt;b&gt;Old&lt;/b&gt;, Shop script" {
			t.Errorf("%s: the keys are %s", what, got)
		}
		for name, key := range whole {
			wantOnPage(t, what, rows[htmlEscape(name)], key[len(key)-4:])
			wantNotOnPage(t, what, page, key[len("penny_"):len(key)-4])
		}
		wantNotOnPage(t, what, page, "You have no API keys.")
		wantOnPage(t, what, rows["Shop script"], "Read and write", ">31 Dec 2099<", ">9 Mar 2026, 21:04<", `href="/app/settings/keys/1/revoke"`)
		wantNotOnPage(t, what, rows["Shop script"], "Expired", "No expiry", "Never used")
		wantOnPage(t, what, rows["&lt;b&gt;Old&lt;/b&gt;"], ">1 Jan 2020<", "Expired", "Never used", `href="/app/settings/keys/2/revoke"`)
		wantOnPage(t, what, rows["Unused"], "Read", "No expiry", "Never used")
		wantNotOnPage(t, what, rows["Unused"], "Read and write", "Expired")
	}
	if names, _ := keyRows(t, body(t, s.get("/app/settings", member))); len(names) != 1 || names[0] != "Member&#39;s" {
		t.Errorf("the member's keys are %q", names)
	}
}

func TestSettingsSayThatKeysKeepWorking(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	page := body(t, s.get("/app/settings", admin))
	const note = "API keys keep working; revoke them below."
	_, rest, _ := strings.Cut(page, ">Change password</h2>")
	password, rest, _ := strings.Cut(rest, "</section>")
	wantOnPage(t, "change password", password, note)
	_, rest, _ = strings.Cut(rest, ">Devices</h2>")
	devices, rest, _ := strings.Cut(rest, "</section>")
	wantOnPage(t, "log out everywhere", devices, note, "Log out everywhere")
	wantOnPage(t, "below both", rest, ">API keys</h2>")
}

func TestRevokeKeyThroughThePages(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	member := s.addUser(admin, "member@example.com", "user")
	whole := s.newKey(member, keyValues("Shop <script>", "read-write", ""))
	s.newKey(admin, keyValues("Admin's", "read", ""))
	const path = "/app/settings/keys/1/revoke"

	res := s.get(path, member)
	wantStatus(t, "confirmation", res, 200)
	page := body(t, res)
	wantOnPage(t, "confirmation", page, "Shop &lt;script&gt;", whole[len(whole)-4:], `<form method="post" action="`+path+`">`,
		"cannot be undone", `href="/app/settings"`)
	wantNotOnPage(t, "confirmation", page, whole[len("penny_"):len(whole)-4])

	works := func() bool {
		_, _, err := s.users.UserByKey(t.Context(), whole)
		return err == nil
	}
	refused := func(what, id string, cookie *http.Cookie) {
		t.Helper()
		address := "/app/settings/keys/" + id + "/revoke"
		wantStatus(t, "GET "+what, s.get(address, cookie), 404)
		wantStatus(t, "POST "+what, s.post(address, nil, cookie), 404)
	}
	refused("a user's key as an admin", "1", admin)
	refused("an admin's key as a user", "2", member)
	for _, id := range []string{"99", "0", "-1", "abc", "99999999999999999999"} {
		refused("key "+id, id, member)
	}
	r := s.postRequest(path, nil)
	r.Header.Set("Sec-Fetch-Site", "cross-site")
	r.AddCookie(member)
	wantStatus(t, "from another site", s.do(r), 403)
	if !works() || s.count("SELECT count(*) FROM api_keys WHERE revoked_at IS NOT NULL") != 0 {
		t.Fatal("a key was revoked without its owner's confirmation")
	}

	res = s.post(path, nil, member)
	wantRedirect(t, "revoke", res, "/app/settings?done=revoked")
	page = body(t, s.get(res.Header.Get("Location"), member))
	wantOnPage(t, "after revoking", page, `role="status">The API key is revoked.`, "You have no API keys.")
	wantNotOnPage(t, "after revoking", page, "Shop &lt;script&gt;")
	if works() {
		t.Error("the revoked key works")
	}
	refused("a revoked key", "1", member)
	wantNotOnPage(t, "log", s.logs.String(), whole[len("penny_"):], "Shop <script>")
}

func TestRemovalSaysHowManyKeysStop(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	member := s.addUser(admin, "member@example.com", "user")
	s.newKey(admin, keyValues("Admin's", "read", ""))
	page := func() string { return body(t, s.get("/app/users/2/remove", admin)) }
	wantNotOnPage(t, "no keys", page(), "API key")
	s.newKey(member, keyValues("One", "read", ""))
	wantOnPage(t, "one key", page(), "1 active API key stops working.")
	s.newKey(member, keyValues("Two", "read", ""))
	wantOnPage(t, "two keys", page(), "2 active API keys stop working.")
	s.exec("UPDATE api_keys SET revoked_at = now() WHERE name = 'One'")
	s.exec("UPDATE api_keys SET expires_on = '2020-01-01' WHERE name = 'Two'")
	wantNotOnPage(t, "none is active", page(), "API key")
}

func TestNewPasswordLinkSaysThatKeysKeepWorking(t *testing.T) {
	s, admin := newReadySite(t, testBase)
	res := s.post("/app/users", userValues("Someone", "member@example.com", "user"), admin)
	wantStatus(t, "add user", res, 200)
	page := body(t, res)
	wantOnPage(t, "add user", page, "Set-password link for Someone")
	wantNotOnPage(t, "add user", page, "API key")

	res = s.post("/app/users/2/password-link", nil, admin)
	wantStatus(t, "new link", res, 200)
	wantOnPage(t, "new link", body(t, res), "This person's API keys keep working.",
		"If someone else may have used the account, this person should check their keys after signing in.")
}
