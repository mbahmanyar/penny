// Package links holds every rule about short links: who may see and change
// them, which slugs are allowed, and where they lead.
package links

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"penny/internal/attempts"
	"penny/internal/db/sqlc"
	"penny/internal/destination"
	"penny/internal/password"
	"penny/internal/users"
)

// ErrDisabled means that a link exists but is switched off.
var ErrDisabled = errors.New("this link is disabled")

// ErrExpired means that a link has expired and has no fallback address.
var ErrExpired = errors.New("this link has expired")

// ErrOwnerOnly means that an admin tried to edit or delete someone else's link.
var ErrOwnerOnly = errors.New("only the owner can change this link")

// ErrHeld means that the owner tried to switch on a link that an admin held.
var ErrHeld = errors.New("an admin switched this link off")

// ErrSlugTaken means that the chosen slug is or was in use. It comes together
// with a message for the field, as users.FieldErrors.
var ErrSlugTaken = errors.New("this slug is taken")

// Link is a short address that leads to a destination.
type Link struct {
	ID          int64
	OwnerID     int64
	OwnerName   string // empty right after creating the link
	Slug        string
	Destination string
	Title       string
	Tags        []string
	UTM         destination.UTM
	DisabledAt  *time.Time
	CreatedAt   time.Time
	// Clicks counts the visits to the destination since counting began, without
	// those by bots.
	Clicks int64
	// ExpiresAt is when the link stops leading to its destination, or nil.
	ExpiresAt *time.Time
	// FallbackURL is where visitors go once the link has expired, or "".
	FallbackURL string
	// HasPassword says whether visitors must enter a password. The hash itself
	// never leaves the service.
	HasPassword bool
	// HeldAt is when an admin switched the link off while someone else owned
	// it. Until an admin switches it on, only admins can. HeldBy is that
	// admin's name, empty if they were removed, and HeldReason what they
	// typed. Both are filled in by Get only.
	HeldAt     *time.Time
	HeldBy     string
	HeldReason string
}

// MayChange reports whether this person may edit or delete the link: only its
// owner may, admins included.
func (l Link) MayChange(actor users.User) bool { return l.OwnerID == actor.ID }

// MayEnable reports whether this person may switch the link on, given that
// they may see it: a held link only an admin may.
func (l Link) MayEnable(actor users.User) bool { return l.HeldAt == nil || actor.IsAdmin() }

// MayHold reports whether switching the link off holds it: this person is an
// admin, someone else owns it, and it is not held yet. Such an admin may also
// hold a link that its owner already switched off.
func (l Link) MayHold(actor users.User) bool {
	return actor.IsAdmin() && l.OwnerID != actor.ID && l.HeldAt == nil
}

// Held reports whether an admin holds the link off.
func (l Link) Held() bool { return l.HeldAt != nil }

// Disabled reports whether the link is switched off.
func (l Link) Disabled() bool { return l.DisabledAt != nil }

// Status is StatusActive, StatusDisabled or StatusExpired at the time now. A
// link that is disabled and expired counts as disabled, as for visitors.
func (l Link) Status(now time.Time) string {
	switch {
	case l.DisabledAt != nil:
		return StatusDisabled
	case l.ExpiresAt != nil && !l.ExpiresAt.After(now):
		return StatusExpired
	}
	return StatusActive
}

func fromRow(row sqlc.Link, owner string) Link {
	return Link{
		ID: row.ID, OwnerID: row.UserID, OwnerName: owner, Slug: row.Slug, Destination: row.Destination,
		Title: row.Title, Tags: row.Tags, UTM: row.Utm, DisabledAt: row.DisabledAt, CreatedAt: row.CreatedAt,
		Clicks: row.ClickCount, ExpiresAt: row.ExpiresAt, FallbackURL: row.FallbackUrl, HasPassword: row.PasswordHash != nil,
		HeldAt: row.HeldAt, HeldReason: row.HeldReason,
	}
}

// Service is the only way to read or change links.
type Service struct {
	pool    *pgxpool.Pool
	queries *sqlc.Queries
	ownHost string
	zone    *time.Location
	hasher  *password.Hasher
	limiter *attempts.Limiter
	now     func() time.Time
	newSlug func() string
}

// NewService returns a service that stores its data in the given database.
// Links cannot lead to ownHost, the host that Penny itself runs on. Times are
// entered and shown in zone.
func NewService(pool *pgxpool.Pool, ownHost string, zone *time.Location) *Service {
	s := &Service{
		pool: pool, queries: sqlc.New(pool), ownHost: ownHost, zone: zone, hasher: password.NewHasher(hashesAtOnce),
		now: time.Now, newSlug: randomSlug,
	}
	s.limiter = attempts.New(unlockWindow, func() time.Time { return s.now() })
	return s
}

// randomTries is far more than chance needs, with 27 billion slugs.
const randomTries = 10

// Create adds a link that belongs to the person who creates it. Without a slug
// in the input, it gets a random one.
func (s *Service) Create(ctx context.Context, actor users.User, in Input) (Link, error) {
	link, problems := s.clean(in)
	slug := s.checkNew(link, in.Slug, problems)
	if len(problems) > 0 {
		return Link{}, problems
	}
	return s.add(ctx, actor, slug, link, in.Password)
}

// checkNew adds to problems what only a new link must satisfy, and returns the
// slug as it is stored.
func (s *Service) checkNew(link Link, slug string, problems users.FieldErrors) string {
	if link.ExpiresAt != nil && !link.ExpiresAt.After(s.now()) {
		problems["expires_at"] = pastExpiry
	}
	slug = strings.ToLower(strings.TrimSpace(slug))
	if slug != "" {
		if text := slugProblem(slug); text != "" {
			problems["slug"] = text
		}
	}
	return slug
}

// add stores a new link that has passed the checks.
func (s *Service) add(ctx context.Context, actor users.User, slug string, link Link, password string) (Link, error) {
	hash, err := s.hashPassword(ctx, password)
	if err != nil {
		return Link{}, err
	}

	if slug != "" {
		created, err := s.insert(ctx, actor, slug, link, hash)
		if errors.Is(err, pgx.ErrNoRows) {
			return Link{}, fmt.Errorf("%w: %w", ErrSlugTaken, users.FieldErrors{"slug": slugTaken})
		}
		return created, err
	}
	for range randomTries {
		if slug = s.newSlug(); Reserved(slug) {
			continue
		}
		created, err := s.insert(ctx, actor, slug, link, hash)
		if !errors.Is(err, pgx.ErrNoRows) {
			return created, err
		}
	}
	return Link{}, errors.New("no free random slug found")
}

// insert returns pgx.ErrNoRows if the slug was ever used.
func (s *Service) insert(ctx context.Context, actor users.User, slug string, link Link, hash *string) (Link, error) {
	row, err := s.queries.CreateLink(ctx, sqlc.CreateLinkParams{
		UserID: actor.ID, Slug: slug, Destination: link.Destination, Title: link.Title, Tags: link.Tags, Utm: link.UTM,
		ExpiresAt: link.ExpiresAt, FallbackUrl: link.FallbackURL, PasswordHash: hash,
	})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23503" { // foreign key violation: the owner was just removed
		return Link{}, users.ErrNotFound
	}
	if err != nil {
		return Link{}, err
	}
	return fromRow(row, ""), nil
}

// Get returns one link, for its owner or an admin who sees all links.
func (s *Service) Get(ctx context.Context, actor users.User, id int64) (Link, error) {
	row, err := s.queries.GetLink(ctx, sqlc.GetLinkParams{ID: id, ActorID: actor.ID, IsAdmin: actor.SeesAllLinks()})
	if errors.Is(err, pgx.ErrNoRows) {
		return Link{}, users.ErrNotFound
	}
	if err != nil {
		return Link{}, err
	}
	link := fromRow(row.Link, row.OwnerName)
	if row.HolderName != nil {
		link.HeldBy = *row.HolderName
	}
	return link, nil
}

// Follow returns the address that Visit gives a visitor who has not unlocked
// anything.
func (s *Service) Follow(ctx context.Context, slug string) (string, error) {
	arrival, err := s.Visit(ctx, slug, "")
	return arrival.Address, err
}

// lookUp runs the first checks of a visit, in this order: users.ErrNotFound for
// an unknown or deleted link; ErrDisabled for one that is switched off; for an
// expired one, its fallback address, or ErrExpired without one. Otherwise it
// returns the link, for the password check and the destination.
func (s *Service) lookUp(ctx context.Context, slug string) (row sqlc.Link, fallback string, err error) {
	slug = strings.ToLower(slug)
	if !slugForm.MatchString(slug) {
		return row, "", users.ErrNotFound
	}
	row, err = s.queries.GetLinkBySlug(ctx, slug)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return row, "", users.ErrNotFound
	case err != nil:
		return row, "", err
	case row.DisabledAt != nil:
		return row, "", ErrDisabled
	case row.ExpiresAt != nil && !row.ExpiresAt.After(s.now()):
		if row.FallbackUrl == "" {
			return row, "", ErrExpired
		}
		return row, destination.Final(row.FallbackUrl, destination.UTM{}), nil
	}
	return row, "", nil
}

// Preview returns the address that visitors would be sent to, or what is wrong
// with the input.
func (s *Service) Preview(in Input) (address string, problems users.FieldErrors) {
	link, problems := s.clean(in)
	for name := range problems { // only these change the address
		if name != "destination" && !strings.HasPrefix(name, "utm_") {
			delete(problems, name)
		}
	}
	if len(problems) > 0 {
		return "", problems
	}
	return destination.Final(link.Destination, link.UTM), nil
}

// target describes a link in the audit log, without where it leads.
func target(row sqlc.Link) string { return fmt.Sprintf("%d %s", row.ID, row.Slug) }
