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

	"penny/internal/db/sqlc"
	"penny/internal/destination"
	"penny/internal/users"
)

// ErrDisabled means that a link exists but is switched off.
var ErrDisabled = errors.New("this link is disabled")

// ErrExpired means that a link has expired and has no fallback address.
var ErrExpired = errors.New("this link has expired")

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
	// ExpiresAt is when the link stops leading to its destination, or nil.
	ExpiresAt *time.Time
	// FallbackURL is where visitors go once the link has expired, or "".
	FallbackURL string
	// HasPassword says whether visitors must enter a password. The hash itself
	// never leaves the service.
	HasPassword bool
}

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
		ExpiresAt: row.ExpiresAt, FallbackURL: row.FallbackUrl, HasPassword: row.PasswordHash != nil,
	}
}

// Service is the only way to read or change links.
type Service struct {
	pool    *pgxpool.Pool
	queries *sqlc.Queries
	ownHost string
	zone    *time.Location
	now     func() time.Time
	newSlug func() string
}

// NewService returns a service that stores its data in the given database.
// Links cannot lead to ownHost, the host that Penny itself runs on. Times are
// entered and shown in zone.
func NewService(pool *pgxpool.Pool, ownHost string, zone *time.Location) *Service {
	return &Service{pool: pool, queries: sqlc.New(pool), ownHost: ownHost, zone: zone, now: time.Now, newSlug: randomSlug}
}

// randomTries is far more than chance needs, with 27 billion slugs.
const randomTries = 10

// Create adds a link that belongs to the person who creates it. Without a slug
// in the input, it gets a random one.
func (s *Service) Create(ctx context.Context, actor users.User, in Input) (Link, error) {
	link, problems := s.clean(in)
	if link.ExpiresAt != nil && !link.ExpiresAt.After(s.now()) {
		problems["expires_at"] = pastExpiry
	}
	slug := strings.ToLower(strings.TrimSpace(in.Slug))
	if slug != "" {
		if text := slugProblem(slug); text != "" {
			problems["slug"] = text
		}
	}
	if len(problems) > 0 {
		return Link{}, problems
	}

	if slug != "" {
		created, err := s.insert(ctx, actor, slug, link)
		if errors.Is(err, pgx.ErrNoRows) {
			return Link{}, users.FieldErrors{"slug": slugTaken}
		}
		return created, err
	}
	for range randomTries {
		if slug = s.newSlug(); Reserved(slug) {
			continue
		}
		created, err := s.insert(ctx, actor, slug, link)
		if !errors.Is(err, pgx.ErrNoRows) {
			return created, err
		}
	}
	return Link{}, errors.New("no free random slug found")
}

// insert returns pgx.ErrNoRows if the slug was ever used.
func (s *Service) insert(ctx context.Context, actor users.User, slug string, link Link) (Link, error) {
	row, err := s.queries.CreateLink(ctx, sqlc.CreateLinkParams{
		UserID: actor.ID, Slug: slug, Destination: link.Destination, Title: link.Title, Tags: link.Tags, Utm: link.UTM,
		ExpiresAt: link.ExpiresAt, FallbackUrl: link.FallbackURL,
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

// Get returns one link, for its owner or an admin.
func (s *Service) Get(ctx context.Context, actor users.User, id int64) (Link, error) {
	row, err := s.queries.GetLink(ctx, sqlc.GetLinkParams{ID: id, ActorID: actor.ID, IsAdmin: actor.IsAdmin()})
	if errors.Is(err, pgx.ErrNoRows) {
		return Link{}, users.ErrNotFound
	}
	if err != nil {
		return Link{}, err
	}
	return fromRow(row.Link, row.OwnerName), nil
}

// Follow returns the address that a visitor of this slug is sent to. It checks,
// in this order: users.ErrNotFound for an unknown or deleted link; ErrDisabled
// for one that is switched off; for an expired one, its fallback address, or
// ErrExpired without one; and otherwise the destination with its UTM fields.
func (s *Service) Follow(ctx context.Context, slug string) (string, error) {
	slug = strings.ToLower(slug)
	if !slugForm.MatchString(slug) {
		return "", users.ErrNotFound
	}
	row, err := s.queries.GetLinkBySlug(ctx, slug)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return "", users.ErrNotFound
	case err != nil:
		return "", err
	case row.DisabledAt != nil:
		return "", ErrDisabled
	case row.ExpiresAt != nil && !row.ExpiresAt.After(s.now()):
		if row.FallbackUrl == "" {
			return "", ErrExpired
		}
		return destination.Final(row.FallbackUrl, destination.UTM{}), nil
	}
	return destination.Final(row.Destination, row.Utm), nil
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
