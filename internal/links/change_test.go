package links

import (
	"errors"
	"testing"

	"penny/internal/users"
)

func TestChangesApplyToTheNextVisit(t *testing.T) {
	s, _, ali, _ := start(t)
	link := create(t, s, ali, Input{Slug: "sale"})
	follow := func(what, want string, wantErr error) {
		t.Helper()
		if to, err := s.Follow(t.Context(), "sale"); to != want || !errors.Is(err, wantErr) {
			t.Errorf("%s: %q, %v", what, to, err)
		}
	}
	follow("created", page, nil)
	check(t, "edit", s.Edit(t.Context(), ali, link.ID, Input{Destination: "https://example.com/new", Slug: "other", Title: "New"}))
	follow("edited", "https://example.com/new", nil)
	if got, err := s.Get(t.Context(), ali, link.ID); err != nil || got.Slug != "sale" || got.Title != "New" {
		t.Errorf("after the edit: %+v, %v", got, err)
	}
	for range 2 { // the second time changes nothing
		check(t, "disable", s.Disable(t.Context(), ali, link.ID, ""))
		follow("disabled", "", ErrDisabled)
	}
	for range 2 {
		check(t, "enable", s.Enable(t.Context(), ali, link.ID))
		follow("enabled", "https://example.com/new", nil)
	}
	wantProblem(t, "bad edit", s.Edit(t.Context(), ali, link.ID, Input{Destination: "nope"}), "destination")
	follow("refused edit", "https://example.com/new", nil)

	check(t, "delete", s.Delete(t.Context(), ali, link.ID))
	follow("deleted", "", users.ErrNotFound)
	for what, err := range map[string]error{
		"edit":     s.Edit(t.Context(), ali, link.ID, Input{Destination: page}),
		"bad edit": s.Edit(t.Context(), ali, link.ID, Input{}),
		"disable":  s.Disable(t.Context(), ali, link.ID, ""),
		"enable":   s.Enable(t.Context(), ali, link.ID),
		"delete":   s.Delete(t.Context(), ali, link.ID),
	} {
		if !errors.Is(err, users.ErrNotFound) {
			t.Errorf("%s after deletion: %v", what, err)
		}
	}
	follow("still deleted", "", users.ErrNotFound)
}
