package links

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"penny/internal/destination"
	"penny/internal/users"
)

// sent is what a program sends to get what the form gets with this input.
func sent(t *testing.T, s *Service, in Input) Patch {
	t.Helper()
	tags := strings.Split(in.Tags, ",")
	p := Patch{
		Destination: &in.Destination, Title: &in.Title, Tags: &tags, Fallback: &in.Fallback,
		UTMSource: &in.UTM.Source, UTMMedium: &in.UTM.Medium, UTMCampaign: &in.UTM.Campaign,
		UTMTerm: &in.UTM.Term, UTMContent: &in.UTM.Content,
	}
	if in.Expires != "" {
		at, err := time.ParseInLocation(ExpiryLayout, in.Expires, s.zone)
		if err != nil {
			t.Fatal(err)
		}
		p.SetExpiry, p.ExpiresAt = true, &at
	}
	if in.Password != "" {
		p.Password = &in.Password
	}
	return p
}

// stored is everything that a person chose about a link, as the database has it.
func stored(t *testing.T, s *Service, actor users.User, id int64, password string) string {
	t.Helper()
	var row string
	var hash *string
	if err := s.pool.QueryRow(t.Context(), `SELECT ROW(user_id, destination, title, tags, utm, expires_at, fallback_url,
		disabled_at)::text, password_hash FROM links WHERE id = $1 AND user_id = $2`, id, actor.ID).Scan(&row, &hash); err != nil {
		t.Fatal(err)
	}
	if (hash != nil) != (password != "") {
		t.Errorf("link %d: a password is set: %v", id, hash != nil)
	}
	if hash != nil {
		if ok, err := s.hasher.Verify(t.Context(), *hash, password); !ok || err != nil {
			t.Errorf("link %d: the password does not fit: %v, %v", id, ok, err)
		}
	}
	return row
}

func TestCreateFromFollowsTheRulesOfCreate(t *testing.T) {
	s, _, ali, _ := start(t)
	long := func(n int) string { return strings.Repeat("ب", n) }
	for name, in := range map[string]Input{
		"a destination alone": {Destination: " " + page + " "},
		"every field": {
			Destination: page, Title: " Sale ", Tags: "Spring,  spring , Email,, بهار ",
			UTM:     destination.UTM{Source: " News ", Medium: "email", Campaign: "c d", Term: "e", Content: "f"},
			Expires: "2099-01-01T12:00", Fallback: " https://example.com/offers ", Password: " open sesame ",
		},
		"200 characters":      {Destination: page, Title: long(200), UTM: destination.UTM{Content: long(200)}},
		"10 tags":             {Destination: page, Tags: "a,b,c,d,e,f,g,h,i,j,J"},
		"a tag of 50":         {Destination: page, Tags: long(50)},
		"4 characters":        {Destination: page, Password: "abcd"},
		"128 characters":      {Destination: page, Password: long(128)},
		"no destination":      {},
		"no scheme":           {Destination: "example.com"},
		"own host":            {Destination: "https://links.example.com/x"},
		"a long destination":  {Destination: page + strings.Repeat("a", 2048)},
		"a long title":        {Destination: page, Title: long(201)},
		"a title with a tab":  {Destination: page, Title: "a\tb"},
		"11 tags":             {Destination: page, Tags: "a,b,c,d,e,f,g,h,i,j,k"},
		"a long tag":          {Destination: page, Tags: long(51)},
		"a tag with a tab":    {Destination: page, Tags: "a\tb"},
		"a tag that is bytes": {Destination: page, Tags: "a,b\xff"},
		"a long source":       {Destination: page, UTM: destination.UTM{Source: long(201)}},
		"a long medium":       {Destination: page, UTM: destination.UTM{Medium: long(201)}},
		"a long campaign":     {Destination: page, UTM: destination.UTM{Campaign: long(201)}},
		"a long term":         {Destination: page, UTM: destination.UTM{Term: long(201)}},
		"a long content":      {Destination: page, UTM: destination.UTM{Content: long(201)}},
		"a past expiry":       {Destination: page, Expires: "2001-01-01T12:00"},
		"a bad fallback":      {Destination: page, Fallback: "nope"},
		"3 characters":        {Destination: page, Password: "abc"},
		"129 characters":      {Destination: page, Password: long(129)},
		"a password with tab": {Destination: page, Password: "abc\td"},
		"a short slug":        {Destination: page, Slug: "ab"},
		"a reserved slug":     {Destination: page, Slug: "Admin"},
		"a slug with a space": {Destination: page, Slug: "a b"},
	} {
		typed, typedErr := s.Create(t.Context(), ali, in)
		got, gotErr := s.CreateFrom(t.Context(), ali, in.Slug, sent(t, s, in))
		var want, problems users.FieldErrors
		switch {
		case errors.As(typedErr, &want):
			if !errors.As(gotErr, &problems) || !maps.Equal(problems, want) {
				t.Errorf("%s: got %v, want %v", name, gotErr, want)
			}
			if checked := s.Check(Link{}, in.Slug, sent(t, s, in)); !maps.Equal(checked, want) {
				t.Errorf("%s: Check says %v, want %v", name, checked, want)
			}
		case typedErr != nil || gotErr != nil:
			t.Errorf("%s: %v from the form, %v from the patch", name, typedErr, gotErr)
		default:
			if checked := s.Check(Link{}, in.Slug, sent(t, s, in)); len(checked) != 0 {
				t.Errorf("%s: Check says %v", name, checked)
			}
			if a, b := stored(t, s, ali, typed.ID, in.Password), stored(t, s, ali, got.ID, in.Password); a != b {
				t.Errorf("%s: saved differently:\n%s\n%s", name, a, b)
			}
			if got.Slug == "" || got.Slug == typed.Slug || got.HasPassword != typed.HasPassword {
				t.Errorf("%s: got %+v", name, got)
			}
		}
	}
}

func TestCreateFromWithASlug(t *testing.T) {
	s, _, ali, _ := start(t)
	to := page
	link, err := s.CreateFrom(t.Context(), ali, " Summer-Sale ", Patch{Destination: &to})
	if err != nil || link.Slug != "summer-sale" || link.OwnerID != ali.ID || link.Destination != page || link.Tags == nil {
		t.Errorf("link = %+v, %v", link, err)
	}
	// Nothing to remove is not a problem in a new link.
	if _, err := s.CreateFrom(t.Context(), ali, "", Patch{Destination: &to, RemovePassword: true, SetExpiry: true}); err != nil {
		t.Errorf("empty password and expiry: %v", err)
	}
}

func TestExpiryOfASentLink(t *testing.T) {
	s, _, ali, _ := start(t)
	now := time.Date(2030, 1, 1, 10, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return now }
	to := page
	ahead := time.FixedZone("ahead", 2*60*60)
	expiry := func(at time.Time) Patch { return Patch{Destination: &to, SetExpiry: true, ExpiresAt: &at} }

	link, err := s.CreateFrom(t.Context(), ali, "", expiry(time.Date(2030, 6, 1, 12, 34, 56, 789000000, ahead)))
	if want := time.Date(2030, 6, 1, 10, 34, 0, 0, time.UTC); err != nil || link.ExpiresAt == nil || !link.ExpiresAt.Equal(want) {
		t.Errorf("rounded down: %v, %v", link.ExpiresAt, err)
	}
	for name, at := range map[string]time.Time{
		"past": now.Add(-time.Hour), "now": now, "within this minute": now.Add(59 * time.Second),
	} {
		_, err := s.CreateFrom(t.Context(), ali, "", expiry(at))
		wantProblem(t, name, err, "expires_at")
	}
	if _, err := s.CreateFrom(t.Context(), ali, "", expiry(now.Add(time.Minute))); err != nil {
		t.Errorf("the next minute: %v", err)
	}
}

func TestOnlyAProgramCanSendThese(t *testing.T) {
	s, _, ali, _ := start(t)
	to, empty, active := page, "", StatusActive
	for name, tc := range map[string]struct {
		field string
		patch Patch
	}{
		"a comma in a tag":  {"tags", Patch{Destination: &to, Tags: &[]string{"a,b"}}},
		"an empty password": {"password", Patch{Destination: &to, Password: &empty}},
		"a status":          {"status", Patch{Destination: &to, Status: &active}},
	} {
		_, err := s.CreateFrom(t.Context(), ali, "", tc.patch)
		wantProblem(t, name, err, tc.field)
	}
	if n := count(t, s, "SELECT count(*) FROM links"); n != 0 {
		t.Errorf("%d links were created", n)
	}
}

func TestEveryWrongFieldIsNamed(t *testing.T) {
	s, _, ali, _ := start(t)
	bad, short, long := "nope", "abc", strings.Repeat("a", 201)
	past := time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC)
	p := Patch{
		Destination: &bad, Title: &long, Tags: &[]string{long}, UTMSource: &long, UTMMedium: &long, UTMCampaign: &long,
		UTMTerm: &long, UTMContent: &long, SetExpiry: true, ExpiresAt: &past, Fallback: &bad, Password: &short, Status: &bad,
	}
	want := []string{"destination", "expires_at", "fallback_url", "password", "slug", "status", "tags", "title",
		"utm_campaign", "utm_content", "utm_medium", "utm_source", "utm_term"}
	_, err := s.CreateFrom(t.Context(), ali, "ab", p)
	var problems users.FieldErrors
	if !errors.As(err, &problems) {
		t.Fatalf("got %v", err)
	}
	for what, got := range map[string]users.FieldErrors{"CreateFrom": problems, "Check": s.Check(Link{}, "ab", p)} {
		if names := slices.Sorted(maps.Keys(got)); !slices.Equal(names, want) {
			t.Errorf("%s: %v", what, names)
		}
	}
	if n := count(t, s, "SELECT count(*) FROM links"); n != 0 {
		t.Errorf("%d links were created", n)
	}
}

func TestATakenSlugCanBeToldApart(t *testing.T) {
	s, _, ali, sara := start(t)
	create(t, s, ali, Input{Slug: "active"})
	deleted := create(t, s, ali, Input{Slug: "deleted"})
	check(t, "delete", s.Delete(t.Context(), ali, deleted.ID))
	to, long := page, strings.Repeat("a", 201)
	for _, slug := range []string{"ACTIVE", "deleted"} {
		_, typed := s.Create(t.Context(), sara, Input{Destination: page, Slug: slug})
		_, patched := s.CreateFrom(t.Context(), sara, slug, Patch{Destination: &to})
		for what, err := range map[string]error{"Create": typed, "CreateFrom": patched} {
			var problems users.FieldErrors
			if !errors.Is(err, ErrSlugTaken) || !errors.As(err, &problems) || len(problems) != 1 || problems["slug"] != slugTaken {
				t.Errorf("%s of %s: %v", what, slug, err)
			}
		}
		// Whether a slug is free is only found out by writing, after the fields.
		if problems := s.Check(Link{}, slug, Patch{Destination: &to}); len(problems) != 0 {
			t.Errorf("Check of %s: %v", slug, problems)
		}
		_, err := s.CreateFrom(t.Context(), sara, slug, Patch{Destination: &to, Title: &long})
		wantProblem(t, "wrong fields come first", err, "title")
		if errors.Is(err, ErrSlugTaken) {
			t.Errorf("%s: wrong fields are reported as a taken slug", slug)
		}
	}
	if _, err := s.CreateFrom(t.Context(), sara, "admin", Patch{Destination: &to}); errors.Is(err, ErrSlugTaken) {
		t.Errorf("a reserved slug is reported as taken: %v", err)
	}
}

func TestCheckAChange(t *testing.T) {
	s, _, ali, _ := start(t)
	link := create(t, s, ali, Input{Slug: "sale", Expires: "2099-01-01T12:00", Password: "open sesame", Tags: "a"})
	s.now = func() time.Time { return time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC) } // it has expired
	before := snapshot(t, s, link.ID)
	empty, bad, disabled, expired := "", "nope", StatusDisabled, StatusExpired
	same := link.ExpiresAt.Add(30 * time.Second) // the same minute
	other := link.ExpiresAt.Add(time.Minute)
	for name, tc := range map[string]struct {
		patch Patch
		want  []string
	}{
		"nothing":              {Patch{}, nil},
		"the same expiry":      {Patch{SetExpiry: true, ExpiresAt: &same}, nil},
		"another past expiry":  {Patch{SetExpiry: true, ExpiresAt: &other}, []string{"expires_at"}},
		"no expiry":            {Patch{SetExpiry: true}, nil},
		"disabled":             {Patch{Status: &disabled}, nil},
		"a status of expired":  {Patch{Status: &expired}, []string{"status"}},
		"an empty destination": {Patch{Destination: &empty}, []string{"destination"}},
		"a bad fallback":       {Patch{Fallback: &bad}, []string{"fallback_url"}},
		"an empty password":    {Patch{Password: &empty}, []string{"password"}},
		"the password removed": {Patch{RemovePassword: true}, nil},
		"the title emptied":    {Patch{Title: &empty}, nil},
	} {
		if got := slices.Sorted(maps.Keys(s.Check(link, "", tc.patch))); !slices.Equal(got, tc.want) {
			t.Errorf("%s: %v, want %v", name, got, tc.want)
		}
	}
	if snapshot(t, s, link.ID) != before {
		t.Error("Check wrote something")
	}
}

// full creates a link that has everything a person can choose.
func full(t *testing.T, s *Service, owner users.User, slug string) Link {
	t.Helper()
	return create(t, s, owner, Input{Slug: slug, Title: "Sale", Tags: "spring, email", Expires: "2099-01-01T12:00",
		Fallback: "https://example.com/offers", Password: "open sesame",
		UTM: destination.UTM{Source: "a", Medium: "b", Campaign: "c", Term: "d", Content: "e"}})
}

// described is a link as text, to compare two of them.
func described(link Link) string {
	at := func(t *time.Time) string {
		if t == nil {
			return "never"
		}
		return t.UTC().Format(time.RFC3339Nano)
	}
	return fmt.Sprintf("%d %d %q %q %q %q %q %q, created %s, off %s, held %s %q %q, expires %s, fallback %q, password %t, clicks %d",
		link.ID, link.OwnerID, link.OwnerName, link.Slug, link.Destination, link.Title, link.Tags, link.UTM.Params(),
		at(&link.CreatedAt), at(link.DisabledAt), at(link.HeldAt), link.HeldBy, link.HeldReason, at(link.ExpiresAt),
		link.FallbackURL, link.HasPassword, link.Clicks)
}

func TestPatchChangesOnlyWhatWasSent(t *testing.T) {
	s, _, ali, _ := start(t)
	atFixedTime(s)
	text := func(text string) *string { return &text }
	later := time.Date(2098, 6, 1, 12, 34, 56, 789, time.FixedZone("ahead", 2*60*60))
	laterStored := time.Date(2098, 6, 1, 10, 34, 0, 0, time.UTC)
	for name, tc := range map[string]struct {
		patch Patch
		want  func(*Link)
	}{
		"nothing":            {Patch{}, func(*Link) {}},
		"destination":        {Patch{Destination: text(" https://example.com/new ")}, func(l *Link) { l.Destination = "https://example.com/new" }},
		"title":              {Patch{Title: text(" New ")}, func(l *Link) { l.Title = "New" }},
		"no title":           {Patch{Title: text("")}, func(l *Link) { l.Title = "" }},
		"tags":               {Patch{Tags: &[]string{"B", "a", "b"}}, func(l *Link) { l.Tags = []string{"b", "a"} }},
		"no tags":            {Patch{Tags: &[]string{}}, func(l *Link) { l.Tags = []string{} }},
		"source":             {Patch{UTMSource: text(" New ")}, func(l *Link) { l.UTM.Source = "New" }},
		"no source":          {Patch{UTMSource: text("")}, func(l *Link) { l.UTM.Source = "" }},
		"medium":             {Patch{UTMMedium: text("New")}, func(l *Link) { l.UTM.Medium = "New" }},
		"no campaign":        {Patch{UTMCampaign: text("")}, func(l *Link) { l.UTM.Campaign = "" }},
		"term":               {Patch{UTMTerm: text("New")}, func(l *Link) { l.UTM.Term = "New" }},
		"content":            {Patch{UTMContent: text("New")}, func(l *Link) { l.UTM.Content = "New" }},
		"expiry":             {Patch{SetExpiry: true, ExpiresAt: &later}, func(l *Link) { l.ExpiresAt = &laterStored }},
		"no expiry":          {Patch{SetExpiry: true}, func(l *Link) { l.ExpiresAt = nil }},
		"an unsent expiry":   {Patch{ExpiresAt: &later}, func(*Link) {}},
		"fallback":           {Patch{Fallback: text("https://example.com/other")}, func(l *Link) { l.FallbackURL = "https://example.com/other" }},
		"no fallback":        {Patch{Fallback: text("")}, func(l *Link) { l.FallbackURL = "" }},
		"password":           {Patch{Password: text(" another one ")}, func(*Link) {}},
		"no password":        {Patch{RemovePassword: true}, func(l *Link) { l.HasPassword = false }},
		"active, unchanged":  {Patch{Status: text(StatusActive)}, func(*Link) {}},
		"disabled":           {Patch{Status: text(StatusDisabled)}, func(l *Link) { l.DisabledAt = &fixedNow }},
		"title and disabled": {Patch{Title: text("New"), Status: text(StatusDisabled)}, func(l *Link) { l.Title, l.DisabledAt = "New", &fixedNow }},
	} {
		link := full(t, s, ali, "")
		if _, err := s.pool.Exec(t.Context(), "UPDATE links SET click_count = 7, created_at = '2026-01-02 03:04:05.123456Z' WHERE id = $1",
			link.ID); err != nil {
			t.Fatal(err)
		}
		hash := *storedHash(t, s, link.ID)
		want := get(t, s, ali, link.ID)
		tc.want(&want)
		got, err := s.Patch(t.Context(), ali, link.ID, tc.patch)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if described(got) != described(want) {
			t.Errorf("%s:\ngot  %s\nwant %s", name, described(got), described(want))
		}
		if now := get(t, s, ali, link.ID); described(now) != described(got) {
			t.Errorf("%s: saved another link than returned:\n%s\n%s", name, described(now), described(got))
		}
		switch after := storedHash(t, s, link.ID); {
		case tc.patch.RemovePassword:
			if after != nil {
				t.Errorf("%s: the password is still there", name)
			}
		case tc.patch.Password != nil:
			if ok, err := s.hasher.Verify(t.Context(), *after, *tc.patch.Password); !ok || err != nil {
				t.Errorf("%s: the new password does not fit: %v", name, err)
			}
		case after == nil || *after != hash:
			t.Errorf("%s: the password changed", name)
		}
	}
	if n := count(t, s, "SELECT count(*) FROM audit_log"); n != 0 {
		t.Errorf("%d audit entries for the owner's own changes", n)
	}
}

func TestAPatchIsSavedAsAWholeOrNotAtAll(t *testing.T) {
	s, admin, ali, sara := start(t)
	atFixedTime(s)
	link := full(t, s, ali, "sale")
	before := snapshot(t, s, link.ID)
	title, empty, bad, short, long, expired := "New", "", "nope", "abc", strings.Repeat("a", 201), StatusExpired
	past := fixedNow
	for name, tc := range map[string]struct {
		field string
		patch Patch
	}{
		"no destination":     {"destination", Patch{Destination: &empty}},
		"a bad destination":  {"destination", Patch{Destination: &bad}},
		"many tags":          {"tags", Patch{Tags: &[]string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k"}}},
		"a comma in a tag":   {"tags", Patch{Tags: &[]string{"a,b"}}},
		"a long campaign":    {"utm_campaign", Patch{UTMCampaign: &long}},
		"a past expiry":      {"expires_at", Patch{SetExpiry: true, ExpiresAt: &past}},
		"a bad fallback":     {"fallback_url", Patch{Fallback: &bad}},
		"an empty password":  {"password", Patch{Password: &empty}},
		"a short password":   {"password", Patch{Password: &short}},
		"password and none":  {"password", Patch{Password: &long, RemovePassword: true}},
		"an empty status":    {"status", Patch{Status: &empty}},
		"a status expired":   {"status", Patch{Status: &expired}},
		"an unknown status":  {"status", Patch{Status: &bad}},
		"a bad status alone": {"status", Patch{Status: &bad, RemovePassword: true, SetExpiry: true}},
	} {
		tc.patch.Title = &title
		_, err := s.Patch(t.Context(), ali, link.ID, tc.patch)
		wantProblem(t, name, err, tc.field)
		if checked := s.Check(link, "", tc.patch); len(checked) != 1 || checked[tc.field] == "" {
			t.Errorf("%s: Check says %v", name, checked)
		}
		if snapshot(t, s, link.ID) != before {
			t.Fatalf("%s: something was saved", name)
		}
	}

	// Who is asking comes before the input, and only the owner may.
	for name, tc := range map[string]struct {
		actor users.User
		id    int64
		want  error
	}{
		"another user":        {sara, link.ID, users.ErrNotFound},
		"an admin":            {admin, link.ID, ErrOwnerOnly},
		"an admin with a key": {ownOnly(admin), link.ID, users.ErrNotFound},
		"an unknown link":     {ali, 999999, users.ErrNotFound},
	} {
		for what, p := range map[string]Patch{"right": {Title: &title}, "wrong": {Title: &long}, "empty": {}} {
			if _, err := s.Patch(t.Context(), tc.actor, tc.id, p); !errors.Is(err, tc.want) {
				t.Errorf("%s, %s: %v", name, what, err)
			}
		}
	}
	if snapshot(t, s, link.ID) != before || count(t, s, "SELECT count(*) FROM audit_log") != 0 {
		t.Error("a refused change was saved")
	}
}

// Only the fields that were sent can be wrong. What was stored under older
// rules or settings does not stop other changes.
func TestStoredValuesDoNotStopAPatch(t *testing.T) {
	s, _, ali, _ := start(t)
	link := full(t, s, ali, "sale")
	// BASE_URL now has the host that the link leads to, and the expiry is beyond
	// what a link may have.
	s.ownHost = "example.com"
	beyond := time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)
	if _, err := s.pool.Exec(t.Context(), "UPDATE links SET title = 'a' || chr(9), tags = '{Old,\"a,b\"}', expires_at = $2 WHERE id = $1",
		link.ID, beyond); err != nil {
		t.Fatal(err)
	}
	stored := get(t, s, ali, link.ID)
	same, fallback, disabled, active := stored.Destination, stored.FallbackURL, StatusDisabled, StatusActive
	title, source, password := "New", "new", "another one"
	for name, p := range map[string]Patch{
		"disabled": {Status: &disabled}, "active": {Status: &active}, "title": {Title: &title}, "source": {UTMSource: &source},
		"password": {Password: &password}, "no password": {RemovePassword: true}, "nothing": {},
	} {
		if problems := s.Check(stored, "", p); len(problems) != 0 {
			t.Errorf("%s: Check says %v", name, problems)
		}
		got, err := s.Patch(t.Context(), ali, link.ID, p)
		if err != nil {
			t.Errorf("%s: %v", name, err)
		} else if got.Destination != same || got.FallbackURL != fallback || !slices.Equal(got.Tags, []string{"Old", "a,b"}) ||
			!got.ExpiresAt.Equal(beyond) {
			t.Errorf("%s: other fields changed: %s", name, described(got))
		}
	}
	for field, p := range map[string]Patch{
		"destination": {Destination: &same, Title: &title}, "fallback_url": {Fallback: &fallback, Status: &active},
	} {
		if problems := s.Check(stored, "", p); len(problems) != 1 || problems[field] == "" {
			t.Errorf("sending the %s: Check says %v", field, problems)
		}
		_, err := s.Patch(t.Context(), ali, link.ID, p)
		wantProblem(t, "sending the "+field, err, field)
	}
	// The form sends every field, so it is refused.
	var problems users.FieldErrors
	if err := s.Edit(t.Context(), ali, link.ID, Input{Destination: same, Fallback: fallback}); !errors.As(err, &problems) ||
		len(problems) != 2 || problems["destination"] == "" || problems["fallback_url"] == "" {
		t.Errorf("edit: %v", err)
	}
}

func TestPatchTheExpiry(t *testing.T) {
	s, _, ali, _ := start(t)
	link := full(t, s, ali, "sale")
	expiry := *link.ExpiresAt
	now := expiry.Add(time.Hour)
	s.now = func() time.Time { return now }
	title := "New"
	patch := func(at time.Time) error {
		_, err := s.Patch(t.Context(), ali, link.ID, Patch{Title: &title, SetExpiry: true, ExpiresAt: &at})
		return err
	}
	check(t, "the same past expiry", patch(expiry))
	check(t, "in another zone, with seconds", patch(expiry.Add(59*time.Second).In(time.FixedZone("ahead", 60*60))))
	if got := get(t, s, ali, link.ID); !got.ExpiresAt.Equal(expiry) || got.Status(now) != StatusExpired {
		t.Errorf("after sending the same: %v", got.ExpiresAt)
	}
	for what, at := range map[string]time.Time{
		"another past one": expiry.Add(time.Minute), "an earlier one": expiry.Add(-time.Minute), "now": now, "this minute": now.Add(59 * time.Second),
	} {
		wantProblem(t, what, patch(at), "expires_at")
	}
	check(t, "a later one", patch(now.Add(time.Minute)))
	if got := get(t, s, ali, link.ID); !got.ExpiresAt.Equal(now.Add(time.Minute)) || got.Status(now) != StatusActive {
		t.Errorf("after moving it later: %v", got.ExpiresAt)
	}
}

// When the clocks go back, two moments have the same text. The form cannot tell
// them apart, so it must not replace one by the other.
func TestEditKeepsAnExpiryThatOnlyAProgramCanSend(t *testing.T) {
	s, _, ali, _ := start(t)
	s.zone = zone(t, "Europe/Berlin")
	second := time.Date(2099, 10, 25, 1, 30, 0, 0, time.UTC) // 02:30 for the second time that night
	link := create(t, s, ali, Input{})
	if _, err := s.Patch(t.Context(), ali, link.ID, Patch{SetExpiry: true, ExpiresAt: &second}); err != nil {
		t.Fatal(err)
	}
	typed := ExpiryText(&second, s.zone)
	if first, _ := readExpiry(typed, s.zone); first == nil || first.Equal(second) {
		t.Fatalf("%s is not the time of two moments", typed)
	}
	check(t, "edit", s.Edit(t.Context(), ali, link.ID, Input{Destination: page, Title: "New", Expires: " " + typed + " "}))
	if got := get(t, s, ali, link.ID); got.Title != "New" || !got.ExpiresAt.Equal(second) {
		t.Errorf("after the edit: %q, %v", got.Title, got.ExpiresAt)
	}
}

func TestPatchTheStatus(t *testing.T) {
	s, _, ali, _ := start(t)
	atFixedTime(s)
	link := create(t, s, ali, Input{Slug: "sale", Expires: "2027-01-03T18:01"})
	set := func(status string) Link {
		t.Helper()
		got, err := s.Patch(t.Context(), ali, link.ID, Patch{Status: &status})
		check(t, status, err)
		return got
	}
	if got := set(StatusDisabled); !got.Disabled() || got.Held() || !got.DisabledAt.Equal(fixedNow) {
		t.Errorf("disabled: %s", described(got))
	}
	if _, err := s.Follow(t.Context(), "sale"); !errors.Is(err, ErrDisabled) {
		t.Errorf("visitors of a disabled link: %v", err)
	}
	s.now = func() time.Time { return fixedNow.Add(30 * time.Second) }
	if got := set(StatusDisabled); !got.DisabledAt.Equal(fixedNow) {
		t.Errorf("disabled again: %v", got.DisabledAt)
	}
	if got := set(StatusActive); got.Status(s.now()) != StatusActive {
		t.Errorf("active: %s", described(got))
	}
	if to, err := s.Follow(t.Context(), "sale"); err != nil || to != page {
		t.Errorf("visitors of an active link: %q, %v", to, err)
	}
	s.now = func() time.Time { return fixedNow.Add(time.Hour) }
	set(StatusDisabled)
	if got := set(StatusActive); got.Status(s.now()) != StatusExpired {
		t.Errorf("an expired link that is activated: %s", got.Status(s.now()))
	}
}

func TestPatchAHeldLink(t *testing.T) {
	s, admin, ali, _ := start(t)
	link := full(t, s, ali, "sale")
	check(t, "hold", s.Disable(t.Context(), admin, link.ID, "Old offer"))
	before := snapshot(t, s, link.ID)
	entries := count(t, s, "SELECT count(*) FROM audit_log")
	title, active, disabled, another := "New", StatusActive, StatusDisabled, "another one"
	for _, actor := range []users.User{ali, ownOnly(ali)} {
		_, err := s.Patch(t.Context(), actor, link.ID, Patch{
			Title: &title, Tags: &[]string{}, SetExpiry: true, Password: &another, Status: &active})
		if !errors.Is(err, ErrHeld) {
			t.Errorf("activate: %v", err)
		}
		if snapshot(t, s, link.ID) != before {
			t.Fatal("something was saved with the refused status")
		}
	}

	held := get(t, s, ali, link.ID)
	for name, p := range map[string]Patch{"title": {Title: &title}, "disabled": {Status: &disabled}, "nothing": {}} {
		got, err := s.Patch(t.Context(), ali, link.ID, p)
		if err != nil || !got.Held() || !got.HeldAt.Equal(*held.HeldAt) || got.HeldReason != "Old offer" || got.HeldBy != "Admin" ||
			!got.DisabledAt.Equal(*held.DisabledAt) {
			t.Errorf("%s: %s, %v", name, described(got), err)
		}
	}
	if got := get(t, s, ali, link.ID); got.Title != "New" {
		t.Errorf("the title of a held link: %q", got.Title)
	}

	// Removing Ali moves the link, hold included, to the admin.
	if _, err := s.pool.Exec(t.Context(), "UPDATE links SET user_id = $1 WHERE id = $2", admin.ID, link.ID); err != nil {
		t.Fatal(err)
	}
	got, err := s.Patch(t.Context(), ownOnly(admin), link.ID, Patch{Status: &active})
	if err != nil || got.Held() || got.Disabled() || got.HeldBy != "" || got.HeldReason != "" {
		t.Errorf("activated by its admin: %s, %v", described(got), err)
	}
	if n := count(t, s, "SELECT count(*) FROM links WHERE held_at IS NOT NULL OR held_by IS NOT NULL OR held_reason <> ''"); n != 0 {
		t.Error("activating left hold details behind")
	}
	if n := count(t, s, "SELECT count(*) FROM audit_log"); n != entries {
		t.Error("changes by the owner were written to the audit log")
	}
}

// whileLocked starts change while another transaction holds the link's row and
// makes a change of its own, which is saved first.
func whileLocked(t *testing.T, s *Service, id int64, first string, change func() error) error {
	t.Helper()
	tx, err := s.pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := tx.Exec(t.Context(), first, id); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- change() }()
	const waiting = `SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`
	for deadline := time.Now().Add(10 * time.Second); count(t, s, waiting) == 0; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the change does not wait for the row")
		}
	}
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	return <-done
}

// What was sent goes into the link as it is once the row is free, and not into
// the link as it was read before.
func TestAPatchKeepsAChangeMadeMeanwhile(t *testing.T) {
	s, admin, ali, _ := start(t)
	link := full(t, s, ali, "sale")
	to, medium, active := "https://example.com/new", "new", StatusActive
	expiry := *link.ExpiresAt
	err := whileLocked(t, s, link.ID, `UPDATE links SET title = 'Theirs', tags = '{theirs}', utm = utm || '{"source": "theirs"}',
		expires_at = '2098-01-01', fallback_url = 'https://example.com/theirs', password_hash = NULL, disabled_at = now() WHERE id = $1`,
		func() error {
			_, err := s.Patch(t.Context(), ali, link.ID, Patch{Destination: &to, UTMMedium: &medium})
			return err
		})
	check(t, "patch", err)
	got := get(t, s, ali, link.ID)
	if want := (destination.UTM{Source: "theirs", Medium: "new", Campaign: "c", Term: "d", Content: "e"}); got.Destination != to ||
		got.UTM != want || got.Title != "Theirs" || !slices.Equal(got.Tags, []string{"theirs"}) || got.HasPassword || !got.Disabled() ||
		got.ExpiresAt.Year() != 2098 || got.FallbackURL != "https://example.com/theirs" {
		t.Errorf("a change was lost: %s", described(got))
	}

	// The later one wins for the same field, also if it sent what it had read.
	check(t, "expiry", whileLocked(t, s, link.ID, "UPDATE links SET expires_at = '2097-01-01' WHERE id = $1", func() error {
		_, err := s.Patch(t.Context(), ali, link.ID, Patch{SetExpiry: true, ExpiresAt: got.ExpiresAt})
		return err
	}))
	if after := get(t, s, ali, link.ID); !after.ExpiresAt.Equal(*got.ExpiresAt) {
		t.Errorf("the expiry is %v, want the one sent last, %v", after.ExpiresAt, got.ExpiresAt)
	}

	// An expiry is only unchanged if the row still has it.
	s.now = func() time.Time { return expiry.Add(time.Hour) }
	err = whileLocked(t, s, link.ID, "UPDATE links SET expires_at = '2999-01-01' WHERE id = $1", func() error {
		_, err := s.Patch(t.Context(), ali, link.ID, Patch{Destination: &to, SetExpiry: true, ExpiresAt: got.ExpiresAt})
		return err
	})
	wantProblem(t, "a past expiry that was changed meanwhile", err, "expires_at")

	// A hold or a new owner that arrives meanwhile counts too.
	err = whileLocked(t, s, link.ID, "UPDATE links SET held_at = now(), disabled_at = now() WHERE id = $1", func() error {
		_, err := s.Patch(t.Context(), ali, link.ID, Patch{Status: &active, Destination: &to})
		return err
	})
	if !errors.Is(err, ErrHeld) {
		t.Errorf("held meanwhile: %v", err)
	}
	err = whileLocked(t, s, link.ID, "UPDATE links SET user_id = 1 WHERE id = $1", func() error {
		_, err := s.Patch(t.Context(), ali, link.ID, Patch{Destination: &to})
		return err
	})
	if !errors.Is(err, users.ErrNotFound) || get(t, s, admin, link.ID).OwnerID != admin.ID {
		t.Errorf("moved meanwhile: %v", err)
	}
}

func TestSimultaneousPatches(t *testing.T) {
	s, _, ali, _ := start(t)
	link := full(t, s, ali, "sale")
	for round := range 20 {
		text := fmt.Sprintf("round-%d", round)
		to := page + "/" + text
		status := []string{StatusActive, StatusDisabled}[round%2]
		var wg sync.WaitGroup
		for _, p := range []Patch{
			{Destination: &to}, {Title: &text}, {Tags: &[]string{text}}, {UTMSource: &text}, {UTMContent: &text}, {Status: &status},
		} {
			wg.Go(func() {
				if _, err := s.Patch(t.Context(), ali, link.ID, p); err != nil {
					t.Error(err)
				}
			})
		}
		wg.Wait()
		got := get(t, s, ali, link.ID)
		if want := (destination.UTM{Source: text, Medium: "b", Campaign: "c", Term: "d", Content: text}); got.Destination != to ||
			got.Title != text || !slices.Equal(got.Tags, []string{text}) || got.UTM != want || got.Status(s.now()) != status {
			t.Fatalf("round %d lost a change: %s", round, described(got))
		}
	}
}
