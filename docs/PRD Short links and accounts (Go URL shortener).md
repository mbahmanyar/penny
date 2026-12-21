# PRD: Short links and accounts (Go URL shortener)

Dec 20, 2026 · @Bita

## Overview

Version 1 is a self-hostable link shortener written in Go and open-sourced on GitHub. Registered users sign in with email or Google, create short links, protect or expire them, get a QR code for each, and see click analytics. They can also create links from their own apps through a REST API, or from an AI assistant through an MCP server.

### Problem

- Hosted shorteners keep your links and click data on someone else’s platform and lock key features behind paid plans.
- Most open-source shorteners are either minimal (no analytics, no accounts) or heavy to deploy.
- There is no simple way to create tracked short links straight from an AI assistant.

### Goals

1. Ship a single Go binary plus Postgres that anyone can deploy with Docker Compose in under 10 minutes.
2. Serve redirects fast: p95 under 20 ms at the server, with click logging that never blocks a redirect.
3. Give each user a dashboard to manage links and read analytics, with no feature behind a paywall.
4. Make link creation available programmatically: REST API with API keys, and an MCP server for AI clients.
5. Serve as a clean, well-tested portfolio codebase: idiomatic Go, documented API, CI on every push.

### Non-goals (v1)

- Guest (anonymous) shortening; every link has an owner.
- Custom domains, geo or device targeting, link rotation, bulk import, UTM builder.
- Link-in-bio pages, teams and roles, tracking pixels, browser extensions, bots.
- Billing, plans or quotas beyond abuse rate limits.
- Persian UI or RTL layout (the UI is English only).

## Users and success metrics

The primary user is a developer or creator who shares links and wants to own their data. Every persona below needs an account.

| Persona | Main need | Uses |
| --- | --- | --- |
| Creator or marketer | Short, trackable links for posts and campaigns | Dashboard, analytics, QR codes |
| Developer | Create links from their own app or scripts | REST API with API keys |
| AI-assistant user | Ask Claude or another assistant to shorten and track a link | MCP server |
| Self-hoster | Run the whole thing on their own server | Docker Compose, config, docs |

### Success metrics

| Metric | Target for v1 |
| --- | --- |
| Redirect latency, server side | p95 under 20 ms, p99 under 50 ms |
| Click events lost under normal load | under 0.1% |
| Sign-up to first link created | under 2 minutes, at least 70% of new users |
| Time to self-host from a fresh clone | under 10 minutes with Docker Compose |
| Test coverage of core packages | at least 80% |
| GitHub traction, 3 months after launch | 100 stars, 5 outside contributors (stretch goal) |

## Scope and user stories

Nine feature areas make up v1. P0 items block launch; P1 items ship in v1 if time allows, otherwise in v1.1.

| ID | Feature area | Priority | Summary |
| --- | --- | --- | --- |
| A | Email and password accounts | P0 (must have) | Register, verify email, log in, reset password, log out |
| B | Google sign-in | P1 (should have) | OAuth 2.0 / OpenID Connect; link to an existing email account |
| C | Short link creation | P0 (must have) | Random or custom slug, title, destination validation |
| D | Link dashboard | P0 (must have) | List, search, sort, edit destination, disable, delete |
| E | Password and expiry | P0 (must have) | Password gate; expire by date or click count, with fallback URL |
| F | QR code per link | P0 (must have) | PNG and SVG download, encodes the short URL so it stays dynamic |
| G | Click analytics | P1 (should have) | Totals, time series, country, device, OS, browser, referrer |
| H | REST API with API keys | P0 (must have) | Scoped, revocable keys; links CRUD and stats endpoints |
| I | MCP server | P1 (should have) | Tools for AI clients to create, list and inspect links |

### User stories

1. As a visitor, I can register with email and password so that my links are saved to my account.
2. As a visitor, I can sign in with Google so that I don’t need another password.
3. As a user, I can paste a long URL and get a short link in one step, optionally with my own slug.
4. As a user, I can see all my links, find one by title or URL, and change where it points without changing the short link.
5. As a user, I can put a password on a link so only people I tell can open it.
6. As a user, I can make a link stop working after a date or a number of clicks, and send late visitors to another page.
7. As a user, I can download a QR code for any link, and it keeps working if I change the destination.
8. As a user, I can see how many people clicked a link, when, and from which countries, devices and sites.
9. As a developer, I can create an API key and shorten links from my own code.
10. As an AI-assistant user, I can connect the MCP server and ask my assistant to shorten a link and report its clicks.

## Requirements: accounts and sign-in

Accounts use email as the unique identity, with password and Google as two ways to prove it. Only verified accounts can create links.

### A. Email and password

1. **Register** with email, password and an optional display name.
   - Email is normalized (trimmed, lowercased) and must be unique.
   - Password: at least 10 characters, checked against a list of common passwords. No other composition rules.
   - Passwords are hashed with argon2id (bcrypt cost 12 is acceptable as a fallback).
2. **Verify email**: after registering, the user receives a link with a single-use token valid for 24 hours. Unverified users can log in but cannot create links or API keys; a banner offers to resend the email (at most once per minute).
3. **Log in** with email and password.
   - Errors never reveal whether the email exists (“Email or password is incorrect”).
   - Rate limit: 5 failed attempts per account per 15 minutes, and 20 per IP per 15 minutes, then a cooldown.
   - “Remember me” extends the session from 1 day to 30 days.
4. **Forgot password**: entering an email always shows the same confirmation. If the account exists, it receives a reset link valid for 1 hour, single use. A successful reset ends all other sessions.
5. **Change password** from settings; requires the current password. Accounts created through Google can set a password here.
6. **Log out** ends the current session; “Log out everywhere” ends all sessions.
7. **Delete account** removes the user, their links, analytics and API keys after typing the email to confirm. Deleted slugs are held for 30 days before they can be reused, to prevent hijacking old printed QR codes.

### B. Google sign-in

1. “Continue with Google” on both the login and register pages, using OAuth 2.0 authorization code flow with PKCE and OpenID Connect (scopes: openid, email, profile).
2. The server validates the ID token (issuer, audience, expiry, signature) and the `state` parameter.
3. Only Google accounts with `email_verified = true` are accepted; such accounts count as verified.
4. **Account linking**: if a verified local account already has the same email, sign the user in and link the Google identity to it. Store links in a separate `oauth_identities` table keyed by provider and the Google `sub`, not by email.
5. A user can unlink Google from settings only if a password is set, so they never lock themselves out.
6. Google sign-in is optional for self-hosters: the button is hidden when no client ID is configured.

### Sessions and security

- Server-side sessions stored in Postgres (or Redis if configured), referenced by a random 256-bit token in a cookie that is `HttpOnly`, `Secure` and `SameSite=Lax`.
- CSRF protection on every state-changing form and dashboard request.
- The session ID is rotated on login and on password change.
- Settings shows active sessions (device, IP, last seen) with a revoke button for each.
- Every auth event (register, login success and failure, reset, Google link) is written to an audit log table.

### Acceptance criteria (sample)

- [ ] Registering with an existing email shows the same “check your inbox” screen, and the existing owner gets a “someone tried to register” email instead of a verification link.
- [ ] A reset link used twice fails the second time; a reset link older than 1 hour fails.
- [ ] The sixth wrong password within 15 minutes is rejected even when correct, with a “try again in N minutes” message.
- [ ] Signing in with Google using the email of an existing verified account lands in that same account, with its links.

## Requirements: links, QR codes and analytics

A short link is a slug mapped to a destination URL and owned by one user. Every rule below (password, expiry) is checked at redirect time in a fixed order.

### C. Creating short links

1. Input: destination URL (required), custom slug, title, password, expiry, all optional except the URL.
2. Destination validation: only `http` and `https`; maximum 2,048 characters; must not point to the shortener’s own domain (no redirect loops); checked against a blocklist and, if configured, Google Safe Browsing.
3. Random slugs: 7 characters from base62 (about 3.5 trillion combinations), generated with a crypto-safe random source and retried on collision.
4. Custom slugs: 3 to 50 characters, letters, digits, `-` and `_`; case-insensitive uniqueness; reserved words are refused (`login`, `register`, `api`, `mcp`, `dashboard`, `settings`, `admin`, `static`, `health` and similar).
5. The page fetches the destination’s `<title>` in the background to prefill the link’s title (timeout 3 s, never blocks creation).
6. Rate limit: 60 links per user per hour by default, configurable.

### Redirect behaviour

The redirect handler `GET /{slug}` runs these checks in order:

1. Slug not found or link deleted → 404 page.
2. Link disabled by its owner → 410 page “This link is no longer active”.
3. Expired by date or click limit → 302 to the fallback URL if one is set, otherwise a 410 page.
4. Password set and no valid unlock cookie → password page; a correct password sets a signed cookie for that link, valid 24 hours. 5 wrong tries per IP per 10 minutes, then a cooldown.
5. Otherwise → **302** to the destination (302 rather than 301, so browsers don’t cache it and edits and analytics keep working), with `Cache-Control: private, max-age=0` and `Referrer-Policy: unsafe-url` only if the owner turned referrer forwarding on.

The click event is queued after the response is written; it is never awaited on the request path.

### D. Link dashboard

- Paginated list, 25 per page, newest first; sort by created date, clicks or title.
- Search by slug, title or destination; filter by status (active, disabled, expired, password-protected).
- Each row: title, short URL with a copy button, destination (truncated), clicks, created date, status badges.
- Edit destination, title, password, expiry and fallback; the slug cannot change after creation.
- Disable or enable a link; delete with confirmation (soft delete, purged after 30 days).
- Empty state with one input field to create a first link.

### E. Password and expiry

| Rule | Options | Behaviour when triggered |
| --- | --- | --- |
| Password | Any string of 4 to 128 characters, stored as an argon2id hash | Password page before redirect |
| Expire at date | Date and time, shown in the user’s time zone, stored in UTC | Fallback URL or 410 page |
| Expire after clicks | A whole number from 1 to 10,000,000 | Same as date expiry; counted from redirects, not from visits to the password page |

The click limit is enforced with an atomic counter (Redis `INCR`, or a Postgres `UPDATE … RETURNING`), so a burst of traffic can’t exceed it by more than the number of in-flight requests.

### F. QR codes

- Every link has a QR code that encodes the short URL, so changing the destination never changes the code.
- Download as PNG (256, 512 or 1,024 px) or SVG; error correction level M by default.
- Options in v1: foreground and background colour, with a contrast check that warns below 4:1.
- Generated on request and cached by link ID and options; endpoint `GET /api/v1/links/{id}/qr?format=svg&size=512`.
- Scans count as normal clicks. A `?src=qr` parameter added to the encoded URL lets analytics show QR scans separately.

### G. Click analytics

Each recorded click stores: timestamp, link ID, country (from a local GeoLite2 database), device type, OS, browser (from the user agent), referrer domain, a `qr` flag, and whether it looks like a bot.

- IP addresses are never stored. A daily-salted hash of IP plus user agent gives an approximate unique-visitor count.
- Known bots and link-preview crawlers (Slackbot, Telegram, WhatsApp, Twitterbot and similar) are flagged and excluded from totals by default.
- Per-link page: total and unique clicks; a time series by hour (24-hour range) or by day; top countries, devices, OS, browsers, referrers; QR versus direct.
- Date ranges: last 24 hours, 7 days, 30 days, 90 days, and a custom range. Account overview: clicks across all links and the top 10 links.
- Export the selected range as CSV.
- Data freshness: new clicks appear within 60 seconds. Raw events are kept for 12 months; daily rollups are kept until the link is deleted.

## Requirements: REST API and MCP server

The dashboard, the public API and the MCP server all call the same Go service layer, so a link behaves the same whichever way it was created.

### H. REST API with API keys

**Keys**

- Users create, name and revoke keys in settings; up to 10 active keys per user.
- Format `sk_live_` plus 32 random base62 characters. The full key is shown once; only a SHA-256 hash and the last 4 characters are stored.
- Scopes: `links:read`, `links:write`, `stats:read`. Optional expiry date. “Last used” timestamp shown per key.
- Sent as `Authorization: Bearer <key>`. Keys cannot call account or key-management endpoints.

**Endpoints (v1)**

| Method | Path | Scope | Purpose |
| --- | --- | --- | --- |
| POST | /api/v1/links | links:write | Create a link (same fields and validation as the dashboard) |
| GET | /api/v1/links | links:read | List links; `?q=`, `?status=`, cursor pagination |
| GET | /api/v1/links/{id} | links:read | Get one link |
| PATCH | /api/v1/links/{id} | links:write | Update destination, title, password, expiry, status |
| DELETE | /api/v1/links/{id} | links:write | Delete a link |
| GET | /api/v1/links/{id}/stats | stats:read | Totals and breakdowns for a date range |
| GET | /api/v1/links/{id}/qr | links:read | QR code as PNG or SVG |

**Conventions**

- JSON in and out; errors as `{"error": {"code": "slug_taken", "message": "…"}}` with the right HTTP status.
- `Idempotency-Key` header on POST, kept 24 hours, so retries never create duplicates.
- Rate limit: 120 requests per minute per key, reported in `RateLimit-*` headers; 429 when exceeded.
- An OpenAPI 3.1 spec is generated from the code and served at `/api/docs`; it is the source of truth for clients.

### I. MCP server

An MCP server lets AI assistants such as Claude create and inspect links for the signed-in user.

- **Transports**: Streamable HTTP at `/mcp` on the same server, for remote clients; and a `stdio` mode of the same binary (`shortener mcp`) for local desktop clients.
- **Auth**: remote clients use OAuth 2.1 with the server as authorization server, so the user approves access in the browser; the consent screen shows which scopes are granted. API keys are accepted as a simpler option for `stdio` and self-hosted setups.
- **Tools in v1**

| Tool | Inputs | Returns |
| --- | --- | --- |
| create\_short\_link | url, slug?, title?, expires\_at?, max\_clicks? | short URL, link ID, QR code URL |
| list\_links | query?, status?, limit? | links with slug, title, destination, clicks |
| get\_link\_stats | link ID or slug, range? | totals, unique clicks, top countries, referrers, devices |
| update\_link | link ID, destination?, title?, status? | updated link |

- Passwords cannot be set through MCP in v1, so secrets never pass through an assistant’s context.
- No delete tool in v1; deletions stay in the dashboard and REST API.
- Tool descriptions state clearly what each tool changes, so clients can ask the user before calling `create_short_link` or `update_link`.
- MCP calls count against the same rate limits and appear in the audit log with source `mcp`.

## Technical design

One Go binary serves the web app, the redirect handler, the REST API and the MCP endpoint. Postgres is the only required dependency; Redis is optional, for caching and counters at higher traffic.

### Architecture

The redirect path reads from an in-process cache, falls back to Redis or Postgres, and hands the click to a buffered channel. A background worker batches clicks into Postgres.

*Diagram: One Go binary serves everything; clicks leave the redirect path through a buffer (system architecture · 4 entry points, 1 service layer, 4 dependencies)*

### Non-functional requirements

| Area | Requirement |
| --- | --- |
| Performance | Redirect p95 under 20 ms server side; 1,000 redirects per second on a 2 vCPU / 2 GB server |
| Reliability | Click buffer flushed on graceful shutdown (SIGTERM); a full buffer drops events and increments a metric rather than slowing redirects |
| Availability | Redirects keep working if analytics writes fail; health endpoints `/healthz` and `/readyz` |
| Security | OWASP ASVS level 1 as the baseline; security headers (CSP, HSTS, X-Frame-Options); secrets only from environment variables |
| Privacy | No raw IPs stored; privacy page states what is collected; GDPR-style account export and deletion |
| Accessibility | WCAG 2.1 AA for the dashboard and the password page |
| Observability | Structured JSON logs (`log/slog`); Prometheus metrics at `/metrics` (redirect latency, clicks queued, dropped, errors), ready for a Grafana dashboard |
| Portability | Linux amd64 and arm64 images; config through env vars and an optional YAML file |

### Data model

| Table | Key columns |
| --- | --- |
| users | id, email (unique, citext), password\_hash (nullable), name, email\_verified\_at, created\_at |
| oauth\_identities | id, user\_id, provider, provider\_subject (unique per provider), email |
| sessions | id (token hash), user\_id, user\_agent, ip\_prefix, expires\_at, last\_seen\_at |
| email\_tokens | token\_hash, user\_id, purpose (verify, reset), expires\_at, used\_at |
| links | id, user\_id, slug (unique, case-insensitive), destination, title, password\_hash, expires\_at, max\_clicks, click\_count, fallback\_url, status, created\_at, deleted\_at |
| clicks | id, link\_id, ts, country, device, os, browser, referrer\_domain, is\_qr, is\_bot, visitor\_hash (partitioned by month) |
| click\_daily | link\_id, day, dimension, value, count (rollup table) |
| api\_keys | id, user\_id, name, key\_hash, last4, scopes, expires\_at, last\_used\_at, revoked\_at |
| oauth\_clients, oauth\_grants | MCP OAuth clients, auth codes and tokens (hashed) |
| audit\_log | id, user\_id, event, source (web, api, mcp), ip\_prefix, ts |

### Suggested stack

- Go 1.23 or later, standard `net/http` router (or chi), `pgx` with `sqlc` for typed queries, `golang-migrate` for migrations.
- Server-rendered templates with htmx and a small amount of Alpine.js; keeps the project a single binary with embedded assets.
- `golang.org/x/oauth2` and `go-oidc` for Google; `skip2/go-qrcode` or similar for QR codes; MaxMind GeoLite2 for country lookup.
- The official Go SDK for MCP if stable at build time, otherwise a maintained community SDK.
- Docker Compose (app, Postgres, optional Redis), GitHub Actions for lint, tests and image builds; MIT licence.

## Milestones, risks and open questions

v1 ships in five milestones, each ending in a tagged release on GitHub. Durations assume one developer working part time.

1. **M1: Foundation (week 1-2)**: repo, CI, Docker Compose, migrations, email and password auth with verification and reset, sessions. Release `v0.1.0`.
2. **M2: Links (week 3-4)**: create, redirect, dashboard, password and expiry, QR codes. Release `v0.2.0`; usable for personal links.
3. **M3: Analytics (week 5-6)**: click pipeline, GeoIP and user-agent parsing, bot filter, analytics pages, CSV export.
4. **M4: Developer access (week 7-8)**: API keys, REST endpoints, OpenAPI docs, Google sign-in, MCP server over stdio and HTTP.
5. **M5: Launch (week 9)**: load test against the latency targets, security review, README with screenshots, demo instance, `v1.0.0` release.

### Risks

| Risk | Impact | Mitigation |
| --- | --- | --- |
| Phishing and malware links on a public demo | Domain blocklisted by browsers and email providers | Verified accounts only, rate limits, Safe Browsing check, a report-abuse link on every interstitial, admin disable switch |
| Click logging slows redirects under load | Missed latency target | Async buffered channel with batch inserts; load test in M5 |
| MCP spec and Go SDKs still changing | Rework of the MCP layer | Keep MCP as a thin adapter over the service layer; pin the SDK version |
| Google OAuth setup is a hurdle for self-hosters | Fewer successful installs | Google sign-in optional; step-by-step setup in the docs |
| Transactional email deliverability | Users can’t verify or reset | Pluggable SMTP; log verification links in development mode |

### Open questions

- Which email provider for the hosted demo (SMTP of your own server, or a service such as Resend or Postmark)?
- Should the hosted demo be open to public registration, or invite-only at launch?
- Is a short domain for the demo needed at launch, or is the personal website’s domain enough?
- Does analytics need a per-hour view beyond 24 hours, or are daily totals enough?
- Project name and licence: MIT assumed; confirm before the first public commit.
