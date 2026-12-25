package links

import (
	"errors"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"penny/internal/db/dbtest"
	"penny/internal/destination"
	"penny/internal/users"
)

func TestMain(m *testing.M) { os.Exit(dbtest.Main(m)) }

const page = "https://example.com/page"

// start returns a service with an admin (ID 1) and two users.
func start(t *testing.T) (s *Service, admin, ali, sara users.User) {
	t.Helper()
	s = NewService(dbtest.Pool(t), "links.example.com", time.UTC)
	add := func(name, role string) users.User {
		u := users.User{Name: name, Role: role}
		if err := s.pool.QueryRow(t.Context(), "INSERT INTO users (email, name, role) VALUES ($1, $2, $3) RETURNING id",
			strings.ToLower(name)+"@example.com", name, role).Scan(&u.ID); err != nil {
			t.Fatal(err)
		}
		return u
	}
	return s, add("Admin", users.RoleAdmin), add("Ali", users.RoleUser), add("Sara", users.RoleUser)
}

func create(t *testing.T, s *Service, owner users.User, in Input) Link {
	t.Helper()
	if in.Destination == "" {
		in.Destination = page
	}
	link, err := s.Create(t.Context(), owner, in)
	if err != nil {
		t.Fatal(err)
	}
	return link
}

func count(t *testing.T, s *Service, query string, args ...any) int {
	t.Helper()
	var n int
	if err := s.pool.QueryRow(t.Context(), query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func check(t *testing.T, what string, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("%s: %v", what, err)
	}
}

func wantProblem(t *testing.T, what string, err error, field string) {
	t.Helper()
	var problems users.FieldErrors
	if !errors.As(err, &problems) || problems[field] == "" || len(problems) != 1 {
		t.Errorf("%s: got %v, want a problem with %s only", what, err, field)
	}
}

func TestCreate(t *testing.T) {
	s, _, ali, _ := start(t)
	link := create(t, s, ali, Input{Destination: " " + page + " "})
	if len(link.Slug) != 7 || link.Destination != page || link.OwnerID != ali.ID || link.Disabled() || link.Title != "" {
		t.Errorf("link = %+v", link)
	}
	if to, err := s.Follow(t.Context(), link.Slug); err != nil || to != page {
		t.Errorf("follow: %q, %v", to, err)
	}
	link = create(t, s, ali, Input{Slug: " Summer-Sale ", Title: " Sale ", Tags: "a", UTM: destination.UTM{Source: " News "}})
	if link.Slug != "summer-sale" || link.Title != "Sale" || link.UTM.Source != "News" {
		t.Errorf("link = %+v", link)
	}
	for _, slug := range []string{"summer-sale", "Summer-SALE"} {
		if to, err := s.Follow(t.Context(), slug); err != nil || to != page+"?utm_source=News" {
			t.Errorf("follow %s: %q, %v", slug, to, err)
		}
	}
}

func TestCreateProblems(t *testing.T) {
	s, _, ali, _ := start(t)
	for field, in := range map[string]Input{
		"destination":  {Destination: "example.com"},
		"slug":         {Destination: page, Slug: "Admin"},
		"title":        {Destination: page, Title: strings.Repeat("ب", 201)},
		"tags":         {Destination: page, Tags: strings.Repeat("a", 51)},
		"utm_campaign": {Destination: page, UTM: destination.UTM{Campaign: "a\nb"}},
	} {
		_, err := s.Create(t.Context(), ali, in)
		wantProblem(t, field, err, field)
	}
	_, err := s.Create(t.Context(), ali, Input{Destination: "http://Links.Example.com/x"})
	wantProblem(t, "own host", err, "destination")
	if n := count(t, s, "SELECT count(*) FROM links"); n != 0 {
		t.Errorf("%d links were created", n)
	}
	create(t, s, ali, Input{Title: strings.Repeat("ب", 200)})
}

func TestTakenSlugs(t *testing.T) {
	s, _, ali, sara := start(t)
	create(t, s, ali, Input{Slug: "active"})
	deleted := create(t, s, ali, Input{Slug: "deleted"})
	check(t, "delete", s.Delete(t.Context(), ali, deleted.ID))
	for _, actor := range []users.User{ali, sara} {
		for _, slug := range []string{"active", "ACTIVE", "deleted", "Deleted"} {
			_, err := s.Create(t.Context(), actor, Input{Destination: page, Slug: slug})
			wantProblem(t, slug, err, "slug")
			var problems users.FieldErrors
			if errors.As(err, &problems) && problems["slug"] != slugTaken {
				t.Errorf("%s: a different message: %s", slug, problems["slug"])
			}
		}
	}
}

func TestSimultaneousSlugs(t *testing.T) {
	s, _, ali, sara := start(t)
	for _, slug := range []string{"one", "two", "three"} {
		var wg sync.WaitGroup
		var mu sync.Mutex
		created := 0
		for i := range 8 {
			actor := []users.User{ali, sara}[i%2]
			wg.Go(func() {
				if _, err := s.Create(t.Context(), actor, Input{Destination: page, Slug: slug}); err == nil {
					mu.Lock()
					created++
					mu.Unlock()
				}
			})
		}
		wg.Wait()
		if created != 1 {
			t.Errorf("%s: %d links were created", slug, created)
		}
	}
}

func TestRandomSlugIsTriedAgain(t *testing.T) {
	s, _, ali, _ := start(t)
	create(t, s, ali, Input{Slug: "taken"})
	next := []string{"taken", "admin", "free"}
	s.newSlug = func() string {
		slug := next[0]
		next = next[1:]
		return slug
	}
	if link := create(t, s, ali, Input{}); link.Slug != "free" {
		t.Errorf("got %s", link.Slug)
	}
	s.newSlug = func() string { return "taken" }
	if _, err := s.Create(t.Context(), ali, Input{Destination: page}); err == nil {
		t.Error("created without a free slug")
	}
}

func TestFollowUnknown(t *testing.T) {
	s, _, _, _ := start(t)
	for _, slug := range []string{"unknown", "", "ab", "a/b", "سلام", "a\x00bc", strings.Repeat("a", 5000)} {
		if _, err := s.Follow(t.Context(), slug); !errors.Is(err, users.ErrNotFound) {
			t.Errorf("%.20q: %v", slug, err)
		}
	}
}

func TestVisitsSayWhichLinkToCount(t *testing.T) {
	s, _, ali, _ := start(t)
	atFixedTime(s)
	const fallback = "https://example.com/fallback"
	create(t, s, ali, Input{Slug: "first"})
	sale := create(t, s, ali, Input{Slug: "sale", Expires: "2027-01-03T19:00", Fallback: fallback})
	for _, tc := range []struct {
		what string
		now  time.Time
		want Arrival
	}{
		{"before the expiry", fixedNow, Arrival{Address: page, LinkID: sale.ID}},
		{"after the expiry", fixedNow.Add(24 * time.Hour), Arrival{Address: fallback}},
	} {
		s.now = func() time.Time { return tc.now }
		for _, slug := range []string{"sale", "SALE"} {
			if got, err := s.Visit(t.Context(), slug, ""); err != nil || got != tc.want {
				t.Errorf("%s: a visit to %s gives %+v, %v; want %+v", tc.what, slug, got, err, tc.want)
			}
			if got, _, err := s.Unlock(t.Context(), slug, "", visitorHere); err != nil || got != tc.want {
				t.Errorf("%s: unlocking %s gives %+v, %v; want %+v", tc.what, slug, got, err, tc.want)
			}
		}
	}
	if got, err := s.Visit(t.Context(), "unknown", ""); got != (Arrival{}) || !errors.Is(err, users.ErrNotFound) {
		t.Errorf("an unknown link: %+v, %v", got, err)
	}
}

func TestCreateForARemovedOwner(t *testing.T) {
	s, _, _, _ := start(t)
	if _, err := s.Create(t.Context(), users.User{ID: 99}, Input{Destination: page}); !errors.Is(err, users.ErrNotFound) {
		t.Errorf("got %v", err)
	}
}

func TestStatus(t *testing.T) {
	now := time.Date(2027, 1, 3, 18, 0, 0, 0, time.UTC)
	at := func(d time.Duration) *time.Time { t := now.Add(d); return &t }
	for _, tc := range []struct {
		name string
		link Link
		want string
	}{
		{"plain", Link{}, StatusActive},
		{"expires in a minute", Link{ExpiresAt: at(time.Minute)}, StatusActive},
		{"expires right now", Link{ExpiresAt: at(0)}, StatusExpired},
		{"expired a minute ago", Link{ExpiresAt: at(-time.Minute)}, StatusExpired},
		{"disabled", Link{DisabledAt: at(-time.Hour)}, StatusDisabled},
		{"disabled and expired", Link{DisabledAt: at(-time.Hour), ExpiresAt: at(-time.Minute)}, StatusDisabled},
		{"with a password", Link{HasPassword: true}, StatusActive},
	} {
		if got := tc.link.Status(now); got != tc.want {
			t.Errorf("%s: %s, want %s", tc.name, got, tc.want)
		}
	}
}

func TestMayChangeAndMayEnable(t *testing.T) {
	owner := users.User{ID: 2, Role: users.RoleUser}
	adminOwner := users.User{ID: 2, Role: users.RoleAdmin}
	admin := users.User{ID: 1, Role: users.RoleAdmin}
	other := users.User{ID: 3, Role: users.RoleUser}
	off := time.Date(2027, 1, 3, 18, 0, 0, 0, time.UTC)
	plain := Link{OwnerID: 2, DisabledAt: &off}
	held := Link{OwnerID: 2, DisabledAt: &off, HeldAt: &off}
	for _, tc := range []struct {
		name                    string
		actor                   users.User
		link                    Link
		change, mayEnable, hold bool
	}{
		{"owner", owner, plain, true, true, false},
		{"owner, held", owner, held, true, false, false},
		{"owner who is admin", adminOwner, plain, true, true, false},
		{"owner who is admin, held", adminOwner, held, true, true, false},
		{"admin", admin, plain, false, true, true},
		{"admin, held", admin, held, false, true, false},
		{"other user", other, plain, false, true, false}, // Get hides the link from them first
		{"other user, held", other, held, false, false, false},
	} {
		if got := tc.link.MayChange(tc.actor); got != tc.change {
			t.Errorf("%s: MayChange = %v", tc.name, got)
		}
		if got := tc.link.MayEnable(tc.actor); got != tc.mayEnable {
			t.Errorf("%s: MayEnable = %v", tc.name, got)
		}
		if got := tc.link.MayHold(tc.actor); got != tc.hold {
			t.Errorf("%s: MayHold = %v", tc.name, got)
		}
	}
}
