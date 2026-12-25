package links

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"penny/internal/users"
)

// TestEveryCombination checks the order of FR-019 for every combination of
// the states a link can be in, for a visit and for a right password. Only a
// visit that reaches the destination says which link to count.
func TestEveryCombination(t *testing.T) {
	s, _, ali, _ := start(t)
	atFixedTime(s)
	hash := *storedHash(t, s, create(t, s, ali, Input{Slug: "source", Password: "open sesame"}).ID)
	const fallback = "https://example.com/fallback"
	destination := page + "?utm_source=news"
	both := []bool{false, true}
	n := 0
	for _, deleted := range both {
		for _, disabled := range both {
			for _, expired := range both {
				for _, withFallback := range both {
					for _, withPassword := range both {
						for _, withProof := range both {
							n++
							slug := fmt.Sprintf("combo-%d", n)
							link := create(t, s, ali, Input{Slug: slug, UTM: utm("news")})
							if _, err := s.pool.Exec(t.Context(), `UPDATE links SET
								deleted_at = CASE WHEN $2 THEN $3::timestamptz END,
								disabled_at = CASE WHEN $4 THEN $3::timestamptz END,
								expires_at = CASE WHEN $5 THEN $3::timestamptz - interval '1 minute' ELSE $3::timestamptz + interval '1 day' END,
								fallback_url = CASE WHEN $6 THEN $7 ELSE '' END,
								password_hash = CASE WHEN $8 THEN $9 END
								WHERE id = $1`,
								link.ID, deleted, fixedNow, disabled, expired, withFallback, fallback, withPassword, hash); err != nil {
								t.Fatal(err)
							}
							name := fmt.Sprintf("deleted %t, disabled %t, expired %t, fallback %t, password %t, proof %t",
								deleted, disabled, expired, withFallback, withPassword, withProof)

							// What a right password leads to.
							want, wantErr, opens := destination, error(nil), false
							switch {
							case deleted:
								want, wantErr = "", users.ErrNotFound
							case disabled:
								want, wantErr = "", ErrDisabled
							case expired && withFallback:
								want = fallback
							case expired:
								want, wantErr = "", ErrExpired
							default:
								opens = withPassword
							}
							// A visit stops at the password, unless the proof is valid.
							visit, visitErr := want, wantErr
							if opens && !withProof {
								visit, visitErr = "", ErrLocked
							}
							proof := "1." + strings.Repeat("A", 43) // a stray value has no effect
							if withProof {
								proof = newProof(hash, slug, fixedNow).Value
							}

							arrival := func(address string) Arrival {
								if address == destination {
									return Arrival{Address: address, LinkID: link.ID}
								}
								return Arrival{Address: address}
							}

							if got, err := s.Visit(t.Context(), slug, proof); got != arrival(visit) || !errors.Is(err, visitErr) {
								t.Errorf("%s: visit gives %+v, %v; want %+v, %v", name, got, err, arrival(visit), visitErr)
							}
							if !withProof {
								if got, err := s.Follow(t.Context(), slug); got != visit || !errors.Is(err, visitErr) {
									t.Errorf("%s: follow gives %q, %v", name, got, err)
								}
							}
							got, p, err := s.Unlock(t.Context(), slug, "open sesame", visitorHere)
							if got != arrival(want) || !errors.Is(err, wantErr) || (p.Value != "") != opens {
								t.Errorf("%s: the right password gives %+v, %v, proof %t; want %+v, %v, %t",
									name, got, err, p.Value != "", arrival(want), wantErr, opens)
							}
						}
					}
				}
			}
		}
	}
}

func TestChangesWhileThePasswordPageIsOpen(t *testing.T) {
	s, _, ali, _ := start(t)
	const fallback = "https://example.com/fallback"
	for _, tc := range []struct {
		slug, change string
		want         string
		wantErr      error
	}{
		{"disabled", "UPDATE links SET disabled_at = now() WHERE slug = $1", "", ErrDisabled},
		{"deleted", "UPDATE links SET deleted_at = now() WHERE slug = $1", "", users.ErrNotFound},
		{"expired", "UPDATE links SET expires_at = date_trunc('minute', now()) - interval '1 minute', fallback_url = '" + fallback + "' WHERE slug = $1", fallback, nil},
		{"expired-alone", "UPDATE links SET expires_at = date_trunc('minute', now()) - interval '1 minute' WHERE slug = $1", "", ErrExpired},
	} {
		create(t, s, ali, Input{Slug: tc.slug, Password: "open sesame"})
		if _, err := s.Visit(t.Context(), tc.slug, ""); !errors.Is(err, ErrLocked) {
			t.Fatalf("%s: before: %v", tc.slug, err)
		}
		if _, err := s.pool.Exec(t.Context(), tc.change, tc.slug); err != nil {
			t.Fatal(err)
		}
		if got, p, err := s.Unlock(t.Context(), tc.slug, "open sesame", visitorHere); got != (Arrival{Address: tc.want}) || !errors.Is(err, tc.wantErr) || p.Value != "" {
			t.Errorf("%s: the right password gives %+v, %v, proof %q", tc.slug, got, err, p.Value)
		}
	}
}

// Removing a user gives their links to the admin, on the same rows, which is
// what the UPDATE below does. Visitors who unlocked a link are not affected.
func TestUnlocksOutliveAChangeOfOwner(t *testing.T) {
	s, admin, ali, _ := start(t)
	link := create(t, s, ali, Input{Slug: "sale", Password: "open sesame"})
	_, proof, err := s.Unlock(t.Context(), "sale", "open sesame", visitorHere)
	check(t, "unlock", err)
	if _, err := s.pool.Exec(t.Context(), "UPDATE links SET user_id = $1 WHERE id = $2", admin.ID, link.ID); err != nil {
		t.Fatal(err)
	}
	if to, err := s.Visit(t.Context(), "sale", proof.Value); err != nil || to != (Arrival{Address: page, LinkID: link.ID}) {
		t.Errorf("the proof: %+v, %v", to, err)
	}
	if to, _, err := s.Unlock(t.Context(), "sale", "open sesame", visitorElsewhere); err != nil || to != (Arrival{Address: page, LinkID: link.ID}) {
		t.Errorf("the password: %+v, %v", to, err)
	}
}
