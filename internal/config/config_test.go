package config

import (
	"strings"
	"testing"
)

func env(values map[string]string) func(string) string {
	return func(name string) string { return values[name] }
}

func valid() map[string]string {
	return map[string]string{
		"BASE_URL":     "https://links.example.com",
		"DATABASE_URL": "postgres://penny:hunter2secret@db:5432/penny",
	}
}

func TestLoadDefaults(t *testing.T) {
	cfg, err := Load(env(valid()))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ListenAddr != ":8080" {
		t.Errorf("ListenAddr = %q", cfg.ListenAddr)
	}
	if got := cfg.BaseURL.String(); got != "https://links.example.com" {
		t.Errorf("BaseURL = %q", got)
	}
}

func TestLoadNormalizesBaseURL(t *testing.T) {
	for in, want := range map[string]string{
		"https://Links.Example.com/":    "https://links.example.com",
		"https://links.example.com:443": "https://links.example.com",
		"http://localhost:80":           "http://localhost",
		"http://localhost:8080":         "http://localhost:8080",
		"http://[::1]:8080":             "http://[::1]:8080",
	} {
		v := valid()
		v["BASE_URL"] = in
		cfg, err := Load(env(v))
		if err != nil {
			t.Errorf("%s: %v", in, err)
			continue
		}
		if got := cfg.BaseURL.String(); got != want {
			t.Errorf("%s: got %s, want %s", in, got, want)
		}
	}
}

func TestLoadReportsEveryProblemAtOnce(t *testing.T) {
	_, err := Load(env(map[string]string{"LISTEN_ADDR": "nonsense"}))
	if err == nil {
		t.Fatal("expected an error")
	}
	for _, name := range []string{"BASE_URL", "DATABASE_URL", "LISTEN_ADDR"} {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("message does not name %s: %v", name, err)
		}
	}
}

func TestLoadRejectsInvalidValues(t *testing.T) {
	for _, tc := range []struct{ name, value string }{
		{"BASE_URL", "links.example.com"},
		{"BASE_URL", "ftp://links.example.com"},
		{"BASE_URL", "https://links.example.com/path"},
		{"BASE_URL", "https://links.example.com?q=1"},
		{"BASE_URL", "https://links.example.com?"},
		{"BASE_URL", "https://links.example.com#x"},
		{"BASE_URL", "https://user@links.example.com"},
		{"BASE_URL", "https://:8080"},
		{"BASE_URL", "https://links.example.com:99999"},
		{"DATABASE_URL", "mysql://db/penny"},
		{"DATABASE_URL", "postgres://penny:hunter2secret@db:notaport/penny"},
		{"LISTEN_ADDR", ":0"},
		{"LISTEN_ADDR", ":70000"},
	} {
		v := valid()
		v[tc.name] = tc.value
		_, err := Load(env(v))
		if err == nil || !strings.Contains(err.Error(), tc.name) {
			t.Errorf("%s=%s: got %v", tc.name, tc.value, err)
		}
		if err != nil && strings.Contains(err.Error(), "hunter2secret") {
			t.Errorf("%s: message contains the database password: %v", tc.name, err)
		}
	}
}

// A "/" in a password ends the user and password early, so that the rest of the
// password would be read as the database's name, which connection errors quote.
func TestDatabaseURL(t *testing.T) {
	for _, address := range []string{
		"postgres://penny:12/hunter2secret@penny-postgres:5432/penny?sslmode=disable",
		"postgres://penny:/hunter2secret@penny-postgres:5432/penny?sslmode=disable",
		"postgres://penny:hunter2@12/secret@penny-postgres:5432/penny?sslmode=disable",
		"postgres://penny-postgres:5432/penny", "postgres:///penny", "postgres://:hunter2secret@penny-postgres:5432/penny",
		"postgres://penny:hunter2secret@:5432/penny", "postgres://penny:hunter2secret@/penny",
		"postgres://penny:hunter2secret@db/penny?dbname=a%40b",
		// An "@" in a password ends it early too, and the rest of it is read as the
		// host, a parameter or something that is dropped.
		"postgres://penny:x@hunter2secret@penny-postgres:5432/penny?sslmode=disable",
		"postgres://penny:x@db,hunter2secret@penny-postgres:5432/penny?sslmode=disable",
		"postgres://penny:x@db?hunter2secret@penny-postgres:5432/penny?sslmode=disable",
		"postgres://penny:x@db?hunter2secret=1&@penny-postgres:5432/penny?sslmode=disable",
		"postgres://penny:x@db?user=hunter2secret&@penny-postgres:5432/penny?sslmode=disable",
		"postgres://penny:x@db:5432#hunter2secret@penny-postgres:5432/penny?sslmode=disable",
	} {
		v := valid()
		v["DATABASE_URL"] = address
		_, err := Load(env(v))
		if err == nil || !strings.Contains(err.Error(), "DATABASE_URL must be a valid postgres:// URL") {
			t.Errorf("%s: got %v", address, err)
		} else if strings.Contains(err.Error(), "secret") {
			t.Errorf("%s: the message shows the address: %v", address, err)
		}
	}
	for _, address := range []string{
		"postgres://penny:hunter2secret@penny-postgres:5432/penny?sslmode=disable", // compose.yaml
		"postgres://postgres:postgres@127.0.0.1:55432/postgres?sslmode=disable",
		"postgresql://penny@localhost/penny", "postgres://penny:x@db", "postgres://penny:x@db:5432",
		"postgres://penny:x@[::1]:5432/penny", "postgres://penny:x@db1:5432,db2:5432/penny",
		"postgres://penny:a%2Fb@db/penny", "postgres://penny:a?b#c:d@db/penny", "postgres://penny:x@db?sslmode=disable",
		"postgres://penny:x@db/penny?application_name=a%40b", "postgres://penny:a%40b@db/penny",
		"postgres://penny:a%40b@db1:5432,db2:5432/penny?sslmode=disable",
		// A socket on this computer has no host, and the parameters can name both.
		"postgres://penny@/penny?host=/run/postgresql", "postgres:///penny?host=/run/postgresql&user=penny",
		"postgres://db/penny?user=penny&password=x",
	} {
		v := valid()
		v["DATABASE_URL"] = address
		if cfg, err := Load(env(v)); err != nil || cfg.DatabaseURL != address {
			t.Errorf("%s: %v", address, err)
		}
	}
}

func TestRootRedirect(t *testing.T) {
	for in, want := range map[string]string{
		"": "", " https://www.example.com ": "https://www.example.com", "https://example.com/کتاب": "https://example.com/%DA%A9%D8%AA%D8%A7%D8%A8",
	} {
		v := valid()
		v["ROOT_REDIRECT_URL"] = in
		if cfg, err := Load(env(v)); err != nil || cfg.RootRedirect != want {
			t.Errorf("%q: got %q, %v", in, cfg.RootRedirect, err)
		}
	}
	for _, in := range []string{"www.example.com", "ftp://example.com", "https://links.example.com/app", "http://LINKS.example.com:8080"} {
		v := valid()
		v["ROOT_REDIRECT_URL"], v["LISTEN_ADDR"] = in, "nonsense"
		if _, err := Load(env(v)); err == nil || !strings.Contains(err.Error(), "ROOT_REDIRECT_URL") || !strings.Contains(err.Error(), "LISTEN_ADDR") {
			t.Errorf("%s: got %v", in, err)
		}
	}
}

func TestTimeZone(t *testing.T) {
	for in, want := range map[string]string{"": "UTC", "UTC": "UTC", "Europe/Berlin": "Europe/Berlin", " Asia/Tehran ": "Asia/Tehran"} {
		v := valid()
		v["TIMEZONE"] = in
		cfg, err := Load(env(v))
		if err != nil || cfg.TimeZone == nil || cfg.TimeZone.String() != want {
			t.Errorf("%q: got %v, %v", in, cfg.TimeZone, err)
		}
	}
	for _, in := range []string{"Local", "Nowhere/City", "../etc/passwd", "+03:30"} {
		v := valid()
		v["TIMEZONE"], v["LISTEN_ADDR"] = in, "nonsense"
		if _, err := Load(env(v)); err == nil || !strings.Contains(err.Error(), "TIMEZONE") || !strings.Contains(err.Error(), "LISTEN_ADDR") {
			t.Errorf("%q: got %v", in, err)
		}
	}
}

func TestAPIRateLimit(t *testing.T) {
	for in, want := range map[string]int{"": 120, "1": 1, "60": 60, "120": 120, "100000": 100000} {
		v := valid()
		v["API_RATE_LIMIT"] = in
		if cfg, err := Load(env(v)); err != nil || cfg.APIRateLimit != want {
			t.Errorf("%q: got %d, %v", in, cfg.APIRateLimit, err)
		}
	}
	for _, in := range []string{"0", "-1", "1.5", "abc", "99999999999999999999"} {
		v := valid()
		v["API_RATE_LIMIT"], v["LISTEN_ADDR"] = in, "nonsense"
		if _, err := Load(env(v)); err == nil || !strings.Contains(err.Error(), "API_RATE_LIMIT") || !strings.Contains(err.Error(), "LISTEN_ADDR") {
			t.Errorf("%q: got %v", in, err)
		}
	}
}
