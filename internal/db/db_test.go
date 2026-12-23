package db_test

import (
	"errors"
	"os"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"penny/internal/db"
	"penny/internal/db/dbtest"
)

func TestMain(m *testing.M) { os.Exit(dbtest.Main(m)) }

func TestMigrateTwice(t *testing.T) {
	pool := dbtest.Empty(t)
	for range 2 {
		if err := db.Migrate(pool); err != nil {
			t.Fatal(err)
		}
	}
	var tables int
	err := pool.QueryRow(t.Context(), `SELECT count(*) FROM information_schema.tables
		WHERE table_name IN ('users', 'sessions', 'password_tokens', 'audit_log', 'links')`).Scan(&tables)
	if err != nil || tables != 5 {
		t.Fatalf("tables = %d, err = %v", tables, err)
	}
}

func TestFailedMigrationNamesItsVersionAndBlocksTheNextStart(t *testing.T) {
	pool := dbtest.Empty(t)
	files := fstest.MapFS{
		"0001_ok.up.sql":     {Data: []byte("BEGIN; CREATE TABLE one (id int); COMMIT;")},
		"0002_broken.up.sql": {Data: []byte("BEGIN; CREATE TABLE two (id int); SELECT nonsense; COMMIT;")},
	}
	for range 2 {
		err := db.MigrateFrom(pool, files)
		if err == nil || !strings.Contains(err.Error(), "migration 2") {
			t.Fatalf("got %v", err)
		}
	}
	var exists bool
	if err := pool.QueryRow(t.Context(), "SELECT to_regclass('two') IS NOT NULL").Scan(&exists); err != nil {
		t.Fatal(err)
	}
	if exists {
		t.Error("the failed migration left a table behind")
	}
}

func TestConnectGivesUp(t *testing.T) {
	start := time.Now()
	_, err := db.Connect(t.Context(), "postgres://penny:hunter2secret@127.0.0.1:1/penny", time.Second)
	if err == nil || strings.Contains(err.Error(), "hunter2secret") {
		t.Fatalf("got %v", err)
	}
	if time.Since(start) > 10*time.Second {
		t.Error("waited too long")
	}
}

func TestConstraints(t *testing.T) {
	pool := dbtest.Pool(t)
	insertUser := "INSERT INTO users (email, name, role) VALUES ($1, $2, $3)"
	if _, err := pool.Exec(t.Context(), insertUser, "a@example.com", "A", "admin"); err != nil {
		t.Fatal(err)
	}
	for name, args := range map[string][]any{
		"duplicate email": {"a@example.com", "B", "user"},
		"uppercase email": {"B@example.com", "B", "user"},
		"untrimmed email": {" b@example.com", "B", "user"},
		"long email":      {strings.Repeat("b", 243) + "@example.com", "B", "user"},
		"empty name":      {"b@example.com", "", "user"},
		"untrimmed name":  {"b@example.com", " B", "user"},
		"long name":       {"b@example.com", strings.Repeat("b", 101), "user"},
		"unknown role":    {"b@example.com", "B", "owner"},
	} {
		if _, err := pool.Exec(t.Context(), insertUser, args...); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	if _, err := pool.Exec(t.Context(),
		"INSERT INTO audit_log (event, source) VALUES ('login', 'elsewhere')"); err == nil {
		t.Error("unknown audit source was accepted")
	}
}

func TestLinksArriveInAnExistingDatabase(t *testing.T) {
	pool := dbtest.Empty(t)
	first, err := os.ReadFile("migrations/0001_foundation.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.MigrateFrom(pool, fstest.MapFS{"0001_foundation.up.sql": {Data: first}}); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(t.Context(),
		"INSERT INTO users (email, name, role, password_hash) VALUES ('a@example.com', 'A', 'admin', 'x')"); err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(pool); err != nil {
		t.Fatal(err)
	}
	var same bool
	if err := pool.QueryRow(t.Context(), `SELECT count(*) = 1 AND bool_and(email = 'a@example.com' AND role = 'admin'
		AND password_hash = 'x') FROM users`).Scan(&same); err != nil || !same {
		t.Errorf("the existing user changed, %v", err)
	}
}

func TestLinkConstraints(t *testing.T) {
	pool := dbtest.Pool(t)
	exec := func(query string, args ...any) error {
		_, err := pool.Exec(t.Context(), query, args...)
		return err
	}
	insert := "INSERT INTO links (user_id, slug, destination, title, tags) VALUES ($1, $2, $3, $4, $5)"
	const to = "https://example.com"
	for _, err := range []error{
		exec("INSERT INTO users (email, name, role) VALUES ('a@example.com', 'A', 'user')"),
		exec(insert, 1, "taken", to, "", []string{}),
		exec("UPDATE links SET deleted_at = now()"),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	for name, args := range map[string][]any{
		"slug of a deleted link": {1, "taken", to, "", []string{}},
		"uppercase slug":         {1, "Free", to, "", []string{}},
		"short slug":             {1, "ab", to, "", []string{}},
		"long slug":              {1, strings.Repeat("a", 51), to, "", []string{}},
		"slug with a slash":      {1, "a/bc", to, "", []string{}},
		"empty destination":      {1, "free", "", "", []string{}},
		"long destination":       {1, "free", strings.Repeat("a", 2049), "", []string{}},
		"long title":             {1, "free", to, strings.Repeat("a", 201), []string{}},
		"11 tags":                {1, "free", to, "", strings.Split("a b c d e f g h i j k", " ")},
		"unknown owner":          {99, "free", to, "", []string{}},
	} {
		if err := exec(insert, args...); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	if err := exec("DELETE FROM users"); err == nil {
		t.Error("a user with links was deleted")
	}
}

func TestExpiryAndPasswordArriveWithExistingLinks(t *testing.T) {
	pool := dbtest.Empty(t)
	files := fstest.MapFS{}
	for _, name := range []string{"0001_foundation.up.sql", "0002_links.up.sql"} {
		data, err := os.ReadFile("migrations/" + name)
		if err != nil {
			t.Fatal(err)
		}
		files[name] = &fstest.MapFile{Data: data}
	}
	if err := db.MigrateFrom(pool, files); err != nil {
		t.Fatal(err)
	}
	for _, query := range []string{
		"INSERT INTO users (email, name, role, password_hash) VALUES ('a@example.com', 'A', 'admin', 'x')",
		"INSERT INTO links (user_id, slug, destination, tags) VALUES (1, 'old', 'https://example.com', '{spring}')",
	} {
		if _, err := pool.Exec(t.Context(), query); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Migrate(pool); err != nil {
		t.Fatal(err)
	}
	var unchanged bool
	if err := pool.QueryRow(t.Context(), `SELECT count(*) = 1 AND bool_and(slug = 'old' AND destination = 'https://example.com'
		AND tags = '{spring}' AND expires_at IS NULL AND fallback_url = '' AND password_hash IS NULL) FROM links`).Scan(&unchanged); err != nil || !unchanged {
		t.Errorf("the existing link changed or got values, %v", err)
	}
}

func TestExpiryAndPasswordConstraints(t *testing.T) {
	pool := dbtest.Pool(t)
	if _, err := pool.Exec(t.Context(), "INSERT INTO users (email, name, role) VALUES ('a@example.com', 'A', 'user')"); err != nil {
		t.Fatal(err)
	}
	insert := "INSERT INTO links (user_id, slug, destination, expires_at, fallback_url) VALUES (1, $1, 'https://example.com', $2, $3)"
	whole := time.Date(2027, 1, 3, 17, 0, 0, 0, time.UTC)
	for name, args := range map[string][]any{
		"whole minute":              {"a1a", whole, ""},
		"fallback of 2,048":         {"a2a", nil, strings.Repeat("a", 2048)},
		"no expiry and no fallback": {"a3a", nil, ""},
	} {
		if _, err := pool.Exec(t.Context(), insert, args...); err != nil {
			t.Errorf("%s was refused: %v", name, err)
		}
	}
	for name, args := range map[string][]any{
		"expiry with seconds":    {"b1b", whole.Add(time.Second), ""},
		"expiry with a fraction": {"b2b", whole.Add(time.Millisecond), ""},
		"fallback of 2,049":      {"b3b", nil, strings.Repeat("a", 2049)},
		"no fallback at all":     {"b4b", nil, nil},
	} {
		if _, err := pool.Exec(t.Context(), insert, args...); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestHoldsArriveWithExistingLinks(t *testing.T) {
	pool := dbtest.Empty(t)
	files := fstest.MapFS{}
	for _, name := range []string{"0001_foundation.up.sql", "0002_links.up.sql", "0003_expiry_password.up.sql"} {
		data, err := os.ReadFile("migrations/" + name)
		if err != nil {
			t.Fatal(err)
		}
		files[name] = &fstest.MapFile{Data: data}
	}
	if err := db.MigrateFrom(pool, files); err != nil {
		t.Fatal(err)
	}
	for _, query := range []string{
		"INSERT INTO users (email, name, role, password_hash) VALUES ('a@example.com', 'A', 'admin', 'x')",
		"INSERT INTO links (user_id, slug, destination) VALUES (1, 'old', 'https://example.com')",
		"INSERT INTO links (user_id, slug, destination, disabled_at) VALUES (1, 'off', 'https://example.com', now())",
	} {
		if _, err := pool.Exec(t.Context(), query); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Migrate(pool); err != nil {
		t.Fatal(err)
	}
	var unheld bool
	if err := pool.QueryRow(t.Context(), `SELECT count(*) = 2 AND bool_and(held_at IS NULL AND held_by IS NULL
		AND held_reason = '') FROM links`).Scan(&unheld); err != nil || !unheld {
		t.Errorf("an existing link got a hold, %v", err)
	}
}

func TestHoldConstraints(t *testing.T) {
	pool := dbtest.Pool(t)
	exec := func(query string, args ...any) error {
		_, err := pool.Exec(t.Context(), query, args...)
		return err
	}
	for _, query := range []string{
		"INSERT INTO users (email, name, role) VALUES ('a@example.com', 'A', 'user')",
		"INSERT INTO users (email, name, role) VALUES ('b@example.com', 'B', 'admin')",
	} {
		if err := exec(query); err != nil {
			t.Fatal(err)
		}
	}
	insert := `INSERT INTO links (user_id, slug, destination, disabled_at, held_at, held_by, held_reason)
		VALUES (1, $1, 'https://example.com', $2, $3, $4, $5)`
	now := time.Now()
	for name, args := range map[string][]any{
		"held with a reason of 200": {"a1a", now, now, 2, strings.Repeat("a", 200)},
		"held without a reason":     {"a2a", now, now, 2, ""},
		"held by nobody":            {"a3a", now, now, nil, ""},
		"off without a hold":        {"a4a", now, nil, nil, ""},
	} {
		if err := exec(insert, args...); err != nil {
			t.Errorf("%s was refused: %v", name, err)
		}
	}
	for name, args := range map[string][]any{
		"held but on":            {"b1b", nil, now, 2, ""},
		"holder without a hold":  {"b2b", now, nil, 2, ""},
		"reason without a hold":  {"b3b", now, nil, nil, "why"},
		"reason of 201":          {"b4b", now, now, 2, strings.Repeat("a", 201)},
		"no reason at all":       {"b5b", now, now, 2, nil},
		"holder who is not here": {"b6b", now, now, 99, ""},
	} {
		if err := exec(insert, args...); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	if err := exec("DELETE FROM users WHERE id = 2"); err != nil {
		t.Fatal(err)
	}
	var kept bool
	if err := pool.QueryRow(t.Context(), `SELECT held_at IS NOT NULL AND held_by IS NULL AND held_reason = repeat('a', 200)
		FROM links WHERE slug = 'a1a'`).Scan(&kept); err != nil || !kept {
		t.Errorf("removing the holder lost the hold, %v", err)
	}
}

func TestClicksArriveWithExistingLinks(t *testing.T) {
	pool := dbtest.Empty(t)
	files := fstest.MapFS{}
	for _, name := range []string{"0001_foundation.up.sql", "0002_links.up.sql", "0003_expiry_password.up.sql", "0004_link_holds.up.sql"} {
		data, err := os.ReadFile("migrations/" + name)
		if err != nil {
			t.Fatal(err)
		}
		files[name] = &fstest.MapFile{Data: data}
	}
	if err := db.MigrateFrom(pool, files); err != nil {
		t.Fatal(err)
	}
	for _, query := range []string{
		"INSERT INTO users (email, name, role, password_hash) VALUES ('a@example.com', 'A', 'admin', 'x')",
		"INSERT INTO links (user_id, slug, destination, tags) VALUES (1, 'old', 'https://example.com', '{spring}')",
		`INSERT INTO links (user_id, slug, destination, tags, disabled_at, held_at, held_by, held_reason)
			VALUES (1, 'held', 'https://example.com', '{spring}', now(), now(), 1, 'why')`,
		"INSERT INTO links (user_id, slug, destination, tags, deleted_at) VALUES (1, 'gone', 'https://example.com', '{spring}', now())",
	} {
		if _, err := pool.Exec(t.Context(), query); err != nil {
			t.Fatal(err)
		}
	}
	const links = "SELECT string_agg((to_jsonb(l) - 'click_count')::text, ' ' ORDER BY id) FROM links l"
	var before, after string
	if err := pool.QueryRow(t.Context(), links).Scan(&before); err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(pool); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(t.Context(), links).Scan(&after); err != nil || after != before {
		t.Errorf("the existing links changed, %v; before and after:\n%s\n%s", err, before, after)
	}
	var zero bool
	if err := pool.QueryRow(t.Context(), `SELECT count(*) = 3 AND bool_and(click_count = 0)
		AND NOT EXISTS (SELECT 1 FROM clicks) FROM links`).Scan(&zero); err != nil || !zero {
		t.Errorf("an existing link does not start at 0 clicks, %v", err)
	}
}

func TestClickConstraints(t *testing.T) {
	pool := dbtest.Pool(t)
	exec := func(query string, args ...any) error {
		_, err := pool.Exec(t.Context(), query, args...)
		return err
	}
	for _, query := range []string{
		"INSERT INTO users (email, name, role) VALUES ('a@example.com', 'A', 'user')",
		"INSERT INTO links (user_id, slug, destination) VALUES (1, 'sale', 'https://example.com')",
	} {
		if err := exec(query); err != nil {
			t.Fatal(err)
		}
	}
	// Each case changes one value of a click that is accepted.
	insert := func(column string, value any) error {
		click := map[string]any{
			"id": nil, "link_id": 1, "ts": time.Now(), "country": "DE", "device": "mobile", "os": "Android", "browser": "Chrome",
			"referrer_domain": "example.org", "is_qr": false, "is_bot": false, "visitor_hash": make([]byte, 16),
		}
		click[column] = value
		return exec(`INSERT INTO clicks (id, link_id, ts, country, device, os, browser, referrer_domain, is_qr, is_bot, visitor_hash)
			VALUES (COALESCE($1, gen_random_uuid()), $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`,
			click["id"], click["link_id"], click["ts"], click["country"], click["device"], click["os"], click["browser"],
			click["referrer_domain"], click["is_qr"], click["is_bot"], click["visitor_hash"])
	}
	for _, tc := range []struct {
		column string
		value  any
	}{
		{"country", ""}, {"device", "desktop"}, {"device", "tablet"}, {"device", ""}, {"os", ""}, {"browser", ""},
		{"referrer_domain", ""}, {"referrer_domain", strings.Repeat("a", 253)}, {"is_qr", true}, {"is_bot", true},
	} {
		if err := insert(tc.column, tc.value); err != nil {
			t.Errorf("%s %v was refused: %v", tc.column, tc.value, err)
		}
	}
	const taken = "00000000-0000-4000-8000-000000000001"
	if err := insert("id", taken); err != nil {
		t.Fatal(err)
	}
	const check, null = "23514", "23502"
	for name, tc := range map[string]struct {
		column string
		value  any
		code   string
	}{
		"ID used before":         {"id", taken, "23505"},
		"unknown link":           {"link_id", 99, "23503"},
		"lowercase country":      {"country", "de", check},
		"country of 1 letter":    {"country", "D", check},
		"country of 3 letters":   {"country", "DEU", check},
		"country with a digit":   {"country", "T1", check},
		"unknown device":         {"device", "tv", check},
		"uppercase device":       {"device", "Mobile", check},
		"referring site of 254":  {"referrer_domain", strings.Repeat("a", 254), check},
		"visitor mark of 15":     {"visitor_hash", make([]byte, 15), check},
		"visitor mark of 17":     {"visitor_hash", make([]byte, 17), check},
		"empty visitor mark":     {"visitor_hash", []byte{}, check},
		"no link":                {"link_id", nil, null},
		"no time":                {"ts", nil, null},
		"no country":             {"country", nil, null},
		"no device":              {"device", nil, null},
		"no system":              {"os", nil, null},
		"no browser":             {"browser", nil, null},
		"no referring site":      {"referrer_domain", nil, null},
		"nothing about a scan":   {"is_qr", nil, null},
		"nothing about a bot":    {"is_bot", nil, null},
		"no visitor mark at all": {"visitor_hash", nil, null},
	} {
		var pgErr *pgconn.PgError
		if err := insert(tc.column, tc.value); !errors.As(err, &pgErr) || pgErr.Code != tc.code {
			t.Errorf("%s: %v, want code %s", name, err, tc.code)
		}
	}
	if err := exec("UPDATE links SET click_count = -1"); err == nil {
		t.Error("a click count below 0 was accepted")
	}
	if err := exec("DELETE FROM links"); err == nil {
		t.Error("a link with clicks was deleted")
	}
}

func TestAPIKeysArriveInAnExistingDatabase(t *testing.T) {
	pool := dbtest.Empty(t)
	files := fstest.MapFS{}
	for _, name := range []string{"0001_foundation.up.sql", "0002_links.up.sql", "0003_expiry_password.up.sql",
		"0004_link_holds.up.sql", "0005_clicks.up.sql"} {
		data, err := os.ReadFile("migrations/" + name)
		if err != nil {
			t.Fatal(err)
		}
		files[name] = &fstest.MapFile{Data: data}
	}
	if err := db.MigrateFrom(pool, files); err != nil {
		t.Fatal(err)
	}
	for _, query := range []string{
		"INSERT INTO users (email, name, role, password_hash) VALUES ('a@example.com', 'A', 'admin', 'x')",
		"INSERT INTO users (email, name, role, deactivated_at) VALUES ('b@example.com', 'B', 'user', now())",
		"INSERT INTO sessions (token_hash, user_id, expires_at) VALUES ('\\x01', 1, now() + interval '1 day')",
		"INSERT INTO links (user_id, slug, destination, tags, click_count) VALUES (1, 'old', 'https://example.com', '{spring}', 1)",
		"INSERT INTO links (user_id, slug, destination, deleted_at) VALUES (2, 'gone', 'https://example.com', now())",
		`INSERT INTO clicks (id, link_id, ts, country, device, os, browser, referrer_domain, is_qr, is_bot, visitor_hash)
			VALUES (gen_random_uuid(), 1, now(), 'DE', 'mobile', 'Android', 'Chrome', '', false, false, decode(repeat('00', 16), 'hex'))`,
	} {
		if _, err := pool.Exec(t.Context(), query); err != nil {
			t.Fatal(err)
		}
	}
	const rows = `SELECT concat_ws(' ',
		(SELECT string_agg(to_jsonb(u)::text, ' ' ORDER BY id) FROM users u),
		(SELECT string_agg(to_jsonb(s)::text, ' ' ORDER BY token_hash) FROM sessions s),
		(SELECT string_agg(to_jsonb(l)::text, ' ' ORDER BY id) FROM links l),
		(SELECT string_agg(to_jsonb(c)::text, ' ' ORDER BY id) FROM clicks c))`
	var before, after string
	if err := pool.QueryRow(t.Context(), rows).Scan(&before); err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(pool); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(t.Context(), rows).Scan(&after); err != nil || after != before {
		t.Errorf("the existing rows changed, %v; before and after:\n%s\n%s", err, before, after)
	}
	var none int
	if err := pool.QueryRow(t.Context(), "SELECT count(*) FROM api_keys").Scan(&none); err != nil || none != 0 {
		t.Errorf("%d keys, %v", none, err)
	}
}

func TestAPIKeyConstraints(t *testing.T) {
	pool := dbtest.Pool(t)
	exec := func(query string, args ...any) error {
		_, err := pool.Exec(t.Context(), query, args...)
		return err
	}
	for _, query := range []string{
		"INSERT INTO users (email, name, role) VALUES ('a@example.com', 'A', 'user')",
		"INSERT INTO users (email, name, role) VALUES ('b@example.com', 'B', 'user')",
	} {
		if err := exec(query); err != nil {
			t.Fatal(err)
		}
	}
	// Each case changes one value of a key that is accepted.
	var hashes byte
	insert := func(column string, value any) error {
		hashes++
		hash := make([]byte, 32)
		hash[0] = hashes
		key := map[string]any{
			"user_id": 1, "name": "Website", "key_hash": hash, "last4": "ABCD", "scope": "read", "expires_on": nil,
			"created_at": time.Now(),
		}
		key[column] = value
		return exec(`INSERT INTO api_keys (user_id, name, key_hash, last4, scope, expires_on, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7)`,
			key["user_id"], key["name"], key["key_hash"], key["last4"], key["scope"], key["expires_on"], key["created_at"])
	}
	taken := append(make([]byte, 31), 1)
	for _, tc := range []struct {
		column string
		value  any
	}{
		{"name", "a"}, {"name", strings.Repeat("ä", 100)}, {"scope", "read-write"},
		{"expires_on", "2027-01-31"}, {"key_hash", taken},
	} {
		if err := insert(tc.column, tc.value); err != nil {
			t.Errorf("%s %v was refused: %v", tc.column, tc.value, err)
		}
	}
	const check, null = "23514", "23502"
	for name, tc := range map[string]struct {
		column string
		value  any
		code   string
	}{
		"hash used before": {"key_hash", taken, "23505"},
		"unknown person":   {"user_id", 99, "23503"},
		"empty name":       {"name", "", check},
		"name of 101":      {"name", strings.Repeat("a", 101), check},
		"hash of 31":       {"key_hash", make([]byte, 31), check},
		"hash of 33":       {"key_hash", make([]byte, 33), check},
		"ending of 3":      {"last4", "ABC", check},
		"ending of 5":      {"last4", "ABCDE", check},
		"unknown scope":    {"scope", "admin", check},
		"empty scope":      {"scope", "", check},
		"no person":        {"user_id", nil, null},
		"no name":          {"name", nil, null},
		"no hash":          {"key_hash", nil, null},
		"no ending":        {"last4", nil, null},
		"no scope":         {"scope", nil, null},
		"no creation time": {"created_at", nil, null},
	} {
		var pgErr *pgconn.PgError
		if err := insert(tc.column, tc.value); !errors.As(err, &pgErr) || pgErr.Code != tc.code {
			t.Errorf("%s: %v, want code %s", name, err, tc.code)
		}
	}

	if err := insert("user_id", 2); err != nil {
		t.Fatal(err)
	}
	if err := exec("DELETE FROM users WHERE id = 1"); err != nil {
		t.Fatal(err)
	}
	var left, others int
	if err := pool.QueryRow(t.Context(), `SELECT count(*) FILTER (WHERE user_id = 1), count(*) FILTER (WHERE user_id = 2)
		FROM api_keys`).Scan(&left, &others); err != nil || left != 0 || others != 1 {
		t.Errorf("after the removal: %d keys of the removed person and %d of the other, %v", left, others, err)
	}
}
