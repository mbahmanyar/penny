package main

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestPercentiles(t *testing.T) {
	const ms = time.Millisecond
	// upTo returns the times 1 ms to n ms, the longest first.
	upTo := func(n int) (times []time.Duration) {
		for i := n; i > 0; i-- {
			times = append(times, time.Duration(i)*ms)
		}
		return times
	}
	for _, tc := range []struct {
		name  string
		times []time.Duration
		want  timings
	}{
		{"none", nil, timings{}},
		{"one", upTo(1), timings{ms, ms, ms, ms}},
		{"ten", upTo(10), timings{5 * ms, 10 * ms, 10 * ms, 10 * ms}},
		{"a hundred", upTo(100), timings{50 * ms, 95 * ms, 99 * ms, 100 * ms}},
		{"a thousand", upTo(1000), timings{500 * ms, 950 * ms, 990 * ms, 1000 * ms}},
	} {
		given := slices.Clone(tc.times)
		if got := summarize(tc.times); got != tc.want {
			t.Errorf("%s: %+v, want %+v", tc.name, got, tc.want)
		}
		if !slices.Equal(tc.times, given) {
			t.Errorf("%s: the given times were changed", tc.name)
		}
	}
}

// met is a measurement that meets every target, each of them only just.
func met() measurement {
	return measurement{
		seconds: 600, requests: 60000, onTime: 59400, rate: 100,
		times:    timings{p50: 2 * time.Millisecond, p95: 20*time.Millisecond - time.Microsecond, p99: 30 * time.Millisecond, max: time.Second},
		expected: 60000, recorded: 59940, counted: 59940,
	}
}

func TestMeasurementLines(t *testing.T) {
	m := met()
	m.times = timings{1200 * time.Microsecond, 3400 * time.Microsecond, 7 * time.Millisecond, 41 * time.Millisecond}
	m.recorded, m.counted = 60000, 60000
	lines, misses := m.report()
	want := []string{
		"rate        100.0 per second (60000 requests in 600 s)",
		"times       p50 1.2 ms   p95 3.4 ms   p99 7.0 ms   max 41.0 ms",
		"failures    0",
		"clicks      60000 expected, 60000 recorded",
	}
	if !slices.Equal(lines, want) || len(misses) != 0 {
		t.Errorf("lines %q, misses %q", lines, misses)
	}
}

func TestMeasurementTargets(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*measurement)
		// want is what the one line about a missed target says; empty if none.
		want []string
	}{
		{"all just met", func(*measurement) {}, nil},
		{"rate just missed", func(m *measurement) { m.onTime = 59399 },
			[]string{"rate:", "the computer was too busy", "59399 of 60000", "99.0%"}},
		{"time just missed", func(m *measurement) { m.times.p95 = 20 * time.Millisecond },
			[]string{"time:", "p95 was 20.0 ms", "under 20 ms"}},
		{"one failure", func(m *measurement) { m.failures, m.firstFailure = 1, "status 503" },
			[]string{"failures:", "1 of 60000", "status 503"}},
		{"clicks just missed", func(m *measurement) { m.recorded, m.counted = 59939, 59939 },
			[]string{"clicks:", "59939 recorded", "60000 expected"}},
		{"all clicks", func(m *measurement) { m.recorded, m.counted = 60000, 60000 }, nil},
		{"a click too many", func(m *measurement) { m.recorded, m.counted = 60001, 60001 },
			[]string{"clicks:", "60001 recorded", "60000 expected"}},
		{"click_count behind", func(m *measurement) { m.counted = 59939 },
			[]string{"click_count:", "59939", "59940"}},
		{"click_count ahead", func(m *measurement) { m.counted = 59941 },
			[]string{"click_count:", "59941", "59940"}},
	} {
		m := met()
		tc.change(&m)
		_, misses := m.report()
		wantMisses(t, tc.name, misses, tc.want)
	}
}

// Every missed target gets a line of its own.
func TestEveryMissHasItsLine(t *testing.T) {
	m := met()
	m.onTime, m.times.p95, m.failures, m.recorded, m.counted = 0, time.Second, 7, 10, 11
	_, misses := m.report()
	var names []string
	for _, line := range misses {
		name, _, _ := strings.Cut(strings.TrimPrefix(line, "missed      "), ":")
		names = append(names, name)
	}
	if want := []string{"rate", "time", "failures", "clicks", "click_count"}; !slices.Equal(names, want) {
		t.Errorf("missed %q", misses)
	}
}

// stopped is a stop phase that meets every target: Penny was away for a while.
func stopped() stopping {
	return stopping{answered: 1012, early: 900, last: 100, unanswered: 3, recorded: 1012}
}

func TestStop(t *testing.T) {
	s := stopped()
	s.resent, s.recorded = 2, 1014
	lines, misses := s.report()
	want := []string{"stop        1012 answered, 1014 recorded, 3 not answered, 0 wrong answers, 2 sent again"}
	if !slices.Equal(lines, want) || len(misses) != 0 {
		t.Errorf("lines %q, misses %q", lines, misses)
	}
	for _, tc := range []struct {
		name   string
		change func(*stopping)
		want   []string
	}{
		{"all that were answered", func(*stopping) {}, nil},
		{"the unanswered ones too", func(s *stopping) { s.recorded = 1015 }, nil},
		{"one lost", func(s *stopping) { s.recorded = 1011 }, []string{"stop:", "1011 recorded", "1012 to 1015"}},
		{"one too many", func(s *stopping) { s.recorded = 1016 }, []string{"stop:", "1016 recorded", "1012 to 1015"}},
		// Requests can wait for Penny to be back, so all of them may be answered.
		{"all answered", func(s *stopping) { s.answered, s.unanswered, s.recorded = 2000, 0, 2000 }, nil},
		// Penny may have counted a request each time that it was sent.
		{"sent again and counted twice", func(s *stopping) { s.resent, s.recorded = 2, 1017 }, nil},
		{"one more than was sent", func(s *stopping) { s.resent, s.recorded = 2, 1018 }, []string{"stop:", "1018 recorded", "1012 to 1017"}},
		{"sent again does not excuse a lost one", func(s *stopping) { s.resent, s.recorded = 2, 1011 }, []string{"stop:", "1011 recorded", "1012 to 1017"}},
		{"one wrong answer", func(s *stopping) { s.wrong, s.firstWrong = 1, "status 503" }, []string{"stop answers:", "1 were not a 302", "status 503"}},
		{"nothing answered before the stop", func(s *stopping) { s.early = 0 }, []string{"before the stop:", "no request"}},
		{"one answered before the stop", func(s *stopping) { s.early = 1 }, nil},
		{"one of the last not answered", func(s *stopping) { s.last = 99 }, []string{"after the start:", "99 of the last 100"}},
		{"Penny does not come back", func(s *stopping) { s.answered, s.unanswered, s.recorded, s.last = 1000, 1000, 1000, 0 },
			[]string{"after the start:", "0 of the last 100"}},
	} {
		s := stopped()
		tc.change(&s)
		_, misses := s.report()
		wantMisses(t, tc.name, misses, tc.want)
	}
	if _, misses := (stopping{unanswered: 2000}).report(); len(misses) != 2 {
		t.Errorf("nothing answered at all: missed %q", misses)
	}
}

func TestSortingTheStop(t *testing.T) {
	const ms = time.Millisecond
	right := answer{answered: true, sends: 1, took: 2 * ms}
	answers := slices.Repeat([]answer{right}, stopSeconds*perSecond)
	const second = perSecond
	if got, want := sortStop(answers), (stopping{answered: 2000, early: 1000, last: 100}); got != want {
		t.Errorf("all right: %+v, want %+v", got, want)
	}
	answers[9*second] = answer{answered: true, sends: 1, took: time.Second} // too late for "before the stop"
	answers[11*second] = answer{problem: "connection refused"}
	answers[12*second] = answer{problem: "EOF", sends: 2}
	answers[13*second] = answer{answered: true, sends: 3, took: 2 * ms}
	answers[14*second] = answer{answered: true, problem: "status 503", sends: 1}
	answers[15*second] = answer{answered: true, problem: "status 500", sends: 1}
	answers[19*second] = answer{problem: "timeout", sends: 1} // the first of the last second
	want := stopping{answered: 1995, early: 999, last: 99, unanswered: 3, wrong: 2, firstWrong: "status 503", resent: 3}
	if got := sortStop(answers); got != want {
		t.Errorf("%+v, want %+v", got, want)
	}
}

func TestAnswers(t *testing.T) {
	const right = "https://www.example.com/load/7"
	var asked atomic.Int64
	breakOff := func(w http.ResponseWriter) {
		conn, _, err := http.NewResponseController(w).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		_ = conn.Close()
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := asked.Add(1)
		switch what := strings.Split(r.URL.Path, "/")[1]; {
		case what == "wrong":
			http.Redirect(w, r, "https://www.example.com/load/8", http.StatusFound)
		case what == "failing":
			http.Error(w, "no", http.StatusServiceUnavailable)
		case what == "gone", what == "breaking" && n == 2:
			breakOff(w)
		default:
			http.Redirect(w, r, right, http.StatusFound)
		}
	}))
	defer server.Close()
	for _, tc := range []struct {
		what    string
		want    answer
		failure string
	}{
		{"right", answer{answered: true, sends: 1}, ""},
		{"wrong", answer{answered: true, sends: 1, problem: "another destination than the link's"}, "another destination than the link's"},
		{"failing", answer{answered: true, sends: 1, problem: "status 503"}, "status 503"},
		{"breaking", answer{answered: true, sends: 2}, "the connection broke, and the request was sent again"},
	} {
		client := &http.Client{
			Transport:     &http.Transport{},
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		}
		// The client sends again only on a connection that was used before.
		asked.Store(0)
		if first := follow(t.Context(), client, server.URL+"/right", 7); first.failure() != "" {
			t.Fatal(first.problem)
		}
		got := follow(t.Context(), client, server.URL+"/"+tc.what, 7)
		if got != tc.want || got.failure() != tc.failure {
			t.Errorf("%s: %+v, %q, want %+v, %q", tc.what, got, got.failure(), tc.want, tc.failure)
		}
		client.CloseIdleConnections()
	}
	client := &http.Client{Transport: &http.Transport{}}
	defer client.CloseIdleConnections()
	if got := follow(t.Context(), client, server.URL+"/gone", 7); got.answered || got.problem == "" || got.sends != 1 {
		t.Errorf("no answer: %+v", got)
	}
}

func TestResult(t *testing.T) {
	for _, tc := range []struct {
		seconds int
		passed  bool
		want    string
	}{
		{600, true, "result      PASSED"},
		{900, false, "result      FAILED"},
		{599, true, "result      PASSED, but does not count for the release: the measurement took 599 s, under 600 s"},
		{60, false, "result      FAILED, but does not count for the release: the measurement took 60 s, under 600 s"},
	} {
		if got := result(tc.seconds, tc.passed); got != tc.want {
			t.Errorf("result(%d, %t) = %q", tc.seconds, tc.passed, got)
		}
	}
}

// wantMisses checks that there is one line about a missed target that holds
// every part of want, or none if want is empty.
func wantMisses(t *testing.T, name string, misses, want []string) {
	t.Helper()
	if len(want) == 0 {
		if len(misses) != 0 {
			t.Errorf("%s: missed %q", name, misses)
		}
		return
	}
	if len(misses) != 1 || !strings.HasPrefix(misses[0], "missed      ") {
		t.Errorf("%s: want one line about a missed target, got %q", name, misses)
		return
	}
	for _, part := range want {
		if !strings.Contains(misses[0], part) {
			t.Errorf("%s: %q does not say %q", name, misses[0], part)
		}
	}
}

func TestLoadSeconds(t *testing.T) {
	for value, want := range map[string]int{"": 600, "60": 60, "900": 900} {
		if got, err := loadSeconds(value); got != want || err != nil {
			t.Errorf("LOAD_SECONDS=%q: %d, %v", value, got, err)
		}
	}
	for _, value := range []string{"0", "-1", "1.5", "a minute"} {
		if _, err := loadSeconds(value); err == nil {
			t.Errorf("LOAD_SECONDS=%q was taken", value)
		}
	}
}
