package links

import (
	"errors"
	"maps"
	"slices"
	"strings"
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
