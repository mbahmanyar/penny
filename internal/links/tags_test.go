package links

import (
	"slices"
	"strings"
	"testing"

	"penny/internal/destination"
)

func TestTags(t *testing.T) {
	s, _, ali, sara := start(t)
	link := create(t, s, ali, Input{Tags: "Spring,  spring , Email,, بهار "})
	if want := []string{"spring", "email", "بهار"}; !slices.Equal(link.Tags, want) {
		t.Errorf("got %q", link.Tags)
	}
	create(t, s, ali, Input{Tags: "a,b,c,d,e,f,g,h,i,j,J"})
	create(t, s, ali, Input{Tags: strings.Repeat("ب", 50)})
	for name, tags := range map[string]string{
		"11 tags": "a,b,c,d,e,f,g,h,i,j,k", "51 characters": strings.Repeat("ب", 51), "control character": "a\tb", "invalid text": "a\xff",
	} {
		_, err := s.Create(t.Context(), ali, Input{Destination: page, Tags: tags})
		wantProblem(t, name, err, "tags")
	}

	create(t, s, sara, Input{Tags: "secret, email"})
	gone := create(t, s, sara, Input{Tags: "old"})
	check(t, "delete", s.Delete(t.Context(), sara, gone.ID))
	if got, err := s.Tags(t.Context(), sara, Filter{Everyone: true, OwnerID: ali.ID}); err != nil || !slices.Equal(got, []string{"email", "secret"}) {
		t.Errorf("suggestions: %q, %v", got, err)
	}
}

func TestUTMFields(t *testing.T) {
	s, _, ali, _ := start(t)
	all := destination.UTM{Source: "News", Medium: "b", Campaign: "c d", Term: "e", Content: strings.Repeat("ب", 200)}
	link := create(t, s, ali, Input{UTM: all})
	if got, err := s.Get(t.Context(), ali, link.ID); err != nil || got.UTM != all {
		t.Errorf("got %+v, %v", got.UTM, err)
	}
	_, err := s.Create(t.Context(), ali, Input{Destination: page, UTM: destination.UTM{Content: strings.Repeat("ب", 201)}})
	wantProblem(t, "201 characters", err, "utm_content")

	address, problems := s.Preview(Input{Destination: page, Title: strings.Repeat("a", 201), UTM: destination.UTM{Source: "x"}})
	if address != page+"?utm_source=x" || len(problems) != 0 {
		t.Errorf("preview: %q, %v", address, problems)
	}
	if address, problems = s.Preview(Input{Destination: "nope"}); address != "" || problems["destination"] == "" {
		t.Errorf("preview of an invalid address: %q, %v", address, problems)
	}
}
