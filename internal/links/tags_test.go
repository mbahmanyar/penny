package links

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"penny/internal/destination"
	"penny/internal/users"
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

// Every text of a link that others may see refuses the characters that change the
// direction of text, and keeps the invisible ones that some scripts and emoji need.
func TestTextDirection(t *testing.T) {
	s, admin, ali, _ := start(t)
	plain := create(t, s, ali, Input{})
	for _, r := range []string{"\u202a", "\u202b", "\u202c", "\u202d", "\u202e", "\u2066", "\u2067", "\u2068", "\u2069"} {
		bad := "a" + r + "b"
		for field, in := range map[string]Input{
			"destination": {Destination: page + "/" + bad}, "fallback_url": {Destination: page, Fallback: page + "/" + bad},
			"title": {Destination: page, Title: bad}, "tags": {Destination: page, Tags: "c," + bad},
			"utm_source":   {Destination: page, UTM: destination.UTM{Source: bad}},
			"utm_medium":   {Destination: page, UTM: destination.UTM{Medium: bad}},
			"utm_campaign": {Destination: page, UTM: destination.UTM{Campaign: bad}},
			"utm_term":     {Destination: page, UTM: destination.UTM{Term: bad}},
			"utm_content":  {Destination: page, UTM: destination.UTM{Content: bad}},
		} {
			_, err := s.Create(t.Context(), ali, in)
			wantProblem(t, fmt.Sprintf("%U in %s", []rune(r)[0], field), err, field)
		}
		wantProblem(t, fmt.Sprintf("%U in a reason", []rune(r)[0]), s.Disable(t.Context(), admin, plain.ID, bad), "reason")
	}
	kept := "می\u200cشود 👩\u200d💻\u200e\u200f"
	link := create(t, s, ali, Input{Title: kept, Tags: kept, UTM: destination.UTM{Source: kept}})
	if link.Title != kept || !slices.Equal(link.Tags, []string{kept}) || link.UTM.Source != kept {
		t.Errorf("got %+q, %+q, %+q", link.Title, link.Tags, link.UTM.Source)
	}
}

// Characters that nobody sees get a message that helps to find them.
func TestMessageForInvisibleCharacters(t *testing.T) {
	s, admin, ali, _ := start(t)
	plain := create(t, s, ali, Input{})
	const text = "This text may hold invisible characters. Type it instead of pasting it."
	const address = "This address may hold invisible characters. Type it instead of pasting it."
	says := func(what string, err error, field, want string) {
		t.Helper()
		var problems users.FieldErrors
		if !errors.As(err, &problems) || problems[field] != want {
			t.Errorf("%s in %s: %v, want %q", what, field, err, want)
		}
	}
	for _, r := range []string{"\t", "\u202e"} {
		bad := "a" + r + "b"
		for field, c := range map[string]struct {
			in   Input
			want string
		}{
			"destination": {Input{Destination: page + "/" + bad}, address},
			"title":       {Input{Destination: page, Title: bad}, text},
			"tags":        {Input{Destination: page, Tags: bad}, text},
			"utm_source":  {Input{Destination: page, UTM: destination.UTM{Source: bad}}, text},
		} {
			_, err := s.Create(t.Context(), ali, c.in)
			says(strconv.QuoteToASCII(r), err, field, c.want)
		}
		says(strconv.QuoteToASCII(r), s.Disable(t.Context(), admin, plain.ID, bad), "reason", text)
	}
	// Text that is not UTF-8 is something else.
	_, err := s.Create(t.Context(), ali, Input{Destination: page, Title: "a\xff", Tags: "a\xff"})
	says("invalid text", err, "title", "Use only letters, digits and common symbols.")
	says("invalid text", err, "tags", "Use only letters, digits and common symbols.")
}
