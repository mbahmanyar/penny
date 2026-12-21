package links

import (
	"strings"
	"testing"
)

func TestRandomSlug(t *testing.T) {
	if len(alphabet) != 31 {
		t.Fatalf("%d characters", len(alphabet))
	}
	seen := map[rune]int{}
	slugs := map[string]bool{}
	const n = 10000
	for range n {
		slug := randomSlug()
		if len(slug) != 7 || slugProblem(slug) != "" {
			t.Fatalf("got %q", slug)
		}
		slugs[slug] = true
		for _, r := range slug {
			if !strings.ContainsRune(alphabet, r) {
				t.Fatalf("%q contains %q", slug, r)
			}
			seen[r]++
		}
	}
	if len(slugs) < n-5 {
		t.Errorf("only %d different slugs", len(slugs))
	}
	// Each character is expected about 2,258 times, give or take 50.
	for _, r := range alphabet {
		if seen[r] < 1900 || seen[r] > 2600 {
			t.Errorf("%q appeared %d times", r, seen[r])
		}
	}
}

func TestSlugProblem(t *testing.T) {
	for _, slug := range []string{"abc", strings.Repeat("a", 50), "summer-sale", "a_b", "123", "---"} {
		if text := slugProblem(slug); text != "" {
			t.Errorf("%s: %s", slug, text)
		}
	}
	for _, slug := range []string{"", "ab", strings.Repeat("a", 51), "a b", "a/b", "a.b", "سلام", "abc\n", "app", "set-password", "api"} {
		if slugProblem(slug) == "" {
			t.Errorf("%q was accepted", slug)
		}
	}
	if !Reserved("Admin") {
		t.Error("letter case matters for reserved words")
	}
}
