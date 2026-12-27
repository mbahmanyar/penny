# PRD: Penny, a small self-hosted link shortener

Dec 20, 2026 · updated Dec 27, 2026

## Overview

Penny is a self-hosted link shortener written in Go, for one person or a small team to manage marketing links next to an existing site. An admin sets it up and creates the other users. Users create short links, tag them by campaign, download QR codes and read click analytics. They can do the same from their own code through a REST API. From an AI assistant, they can create links with UTM fields and read their analytics, through an MCP server.

It is a personal project first. The code may be published on GitHub, so the repository must be safe to make public at any time.

### Goals

1. One Go binary plus Postgres, deployed with Docker Compose.
2. Redirects are fast, and click logging never blocks them.
3. Marketing links are easy to organise (tags, UTM fields) and measure (analytics, CSV).
4. A printed QR code never breaks or points somewhere unexpected.
5. Small, readable, tested code. When two designs work, pick the simpler one.

### Non-goals (v1)

- Public registration, guest links, billing or quotas.
- Sending email. Nothing in v1 needs an SMTP server.
- Teams, or roles beyond admin and user.
- More than one app instance, or Redis.
- Persian UI or RTL layout (the UI is English only).

### Success criteria

| Check | Target for v1 |
| --- | --- |
| Redirect latency at the server | p95 under 20 ms at 100 redirects per second, with the processor and memory of a small VPS |
| Click events lost under normal load | under 0.1% |
| Fresh clone to running app | under 10 minutes with Docker Compose |
| Tests | Redirect rules, permissions, auth and click counting are covered; all checks pass before a merge |

## Scope

Everything below is in v1. The features are built in the order given under Milestones.

| ID | Feature area | Summary |
| --- | --- | --- |
| A | Setup, users and sign-in | First-run admin, admin-created users, password login |
| B | Links | Random or custom slug, tags, UTM fields, dashboard |
| C | Redirects | Fixed order of checks, never cached |
| D | Expiry and password | Expire by date with a fallback URL; optional password |
| E | QR codes | PNG and SVG, black on white |
| F | Click analytics | Totals, time series, breakdowns, CSV export |
| G | REST API | API keys, links and stats endpoints |
| H | MCP server | Local stdio server that uses the REST API |

## Roles

There are two roles. Permissions are enforced in the service layer, not in the UI.

| Action | User | Admin |
| --- | --- | --- |
| Create links | Yes | Yes |
| See links and analytics | Own only | All |
| Disable and enable links | Own only | All |
| Edit and delete links | Own only | Own only |
| Manage own password and API keys | Yes | Yes |
| Create, edit, deactivate and remove users, change roles | No | Yes |

- A user who requests someone else’s link gets a 404, so the link’s existence is not revealed.
- An admin oversees other people’s links but does not change them: switching a link off is enough to stop it, and can be undone. A link an admin switched off stays off until an admin switches it on, even for its owner. Only the owner edits or deletes a link. The links of a removed user become the admin’s own.
- The admin’s dashboard has a “My links / All links” switch and an owner filter.
- **API keys and MCP reach only the key owner’s own links, even when the owner is an admin.** A leaked key can then never touch everyone’s links.
- There can be more than one admin. The last active admin cannot be removed, deactivated or demoted.

## Requirements

### A. Setup, users and sign-in

**First run**

1. While no admin exists, every dashboard page redirects to `/setup`, which asks for name, email and password.
2. `/setup` also requires a one-time setup token that the server prints to its log at startup. Without it, the first stranger to find a new server could make themselves admin.
3. Once an admin exists, `/setup` returns 404 for good.
4. The command `penny admin reset-password <email>` prints a new set-password link. It is the way back in for a locked-out admin.

**Users**

1. The admin adds a user with name, email and role. The app shows a set-password link once (single use, valid 72 hours), and the admin passes it on.
2. Forgotten password: the admin generates a new set-password link. The login page says to ask the admin. A user's unused link stops working when their password or email changes. When an admin is removed, deactivated or demoted, every unused link stops working, and open invitations need a new one.
3. **Edit**: the admin can correct a user’s name and email. The account, its links and its password stay the same.
4. **Deactivate**: the user cannot log in and their API keys stop working, but their links keep working. Reversible.
5. **Remove**: the user’s links, with their stats, move to the admin doing the removal and keep working. Their sessions and API keys are deleted. The confirmation page shows how many links move and how many active API keys will stop.

**Sign-in and sessions**

1. Emails are trimmed, lowercased and unique. Passwords have at least 10 characters, are checked against a common-password list, and are hashed with argon2id.
2. Login errors never reveal whether an email exists.
3. Failed logins are limited to 5 per email and IP pair, and 20 per IP, in 15 minutes. An IPv6 /64 block counts as one IP, and all of an IPv6 /48 block together may fail 60 times. The limit is not per email alone, so a stranger cannot lock the admin out.
4. Sessions are stored in Postgres and last 30 days. The cookie holds a random 256-bit token (only its hash is stored) and is `HttpOnly`, `SameSite=Lax`, and `Secure` when the base URL is HTTPS.
5. Changing or resetting a password ends all other sessions. Settings has “Log out everywhere”. Neither affects API keys, which are revoked one by one; Settings says so.
6. Every state-changing browser request has CSRF protection.
7. Logins, reached login limits, user management, API key changes and admins disabling or enabling other users’ links are written to an audit log table. A reached limit is written once, without the IP or the email that was typed.

### B. Links

1. A link has a destination (required), and optionally a custom slug, title, tags, UTM fields, expiry, fallback URL and password.
2. Destinations and fallback URLs must be `http` or `https`, at most 2,048 characters, and must not point to Penny’s own host.
3. **Slugs are case-insensitive** and stored in lowercase.
   - Random: 7 characters from `a-z` and `2-9` without the look-alikes `i`, `l` and `o`, from a crypto-safe source, retried on collision (about 27 billion combinations).
   - Custom: 3 to 50 letters, digits, `-` or `_`. Reserved words are refused (`app`, `api`, `login`, `setup`, `static`, `healthz` and similar).
   - A slug cannot change after creation and is **never reused**, even after the link is deleted. An old printed QR code can then never lead to someone else’s page.
4. **Tags**: up to 10 per link, lowercase, free text, with suggestions from the user’s existing tags. A campaign is simply a tag.
5. **UTM fields**: source, medium, campaign, term and content. They are stored separately and added to the destination at redirect time. They replace the same parameter if the destination already has it, and keep its other parameters and `#fragment`. The form previews the final URL.
6. **Dashboard list**: 25 per page, newest first; sort by date, clicks or title; search by slug, title or destination; filter by tag and status (active, disabled, expired). Each row has a copy button.
7. Links can be edited, disabled, enabled and deleted with confirmation. Deletion is a soft delete.

### C. Redirects

`GET /{slug}` runs these checks in order:

1. Not found or deleted → 404 page.
2. Disabled → 410 page.
3. Expired → 302 to the fallback URL if set, otherwise a 410 page.
4. Password set and not yet unlocked → password page.
5. Otherwise → 302 to the destination with its UTM parameters.

Rules:

- Every response from this route, errors included, sends `Cache-Control: private, no-store`. Otherwise a CDN could serve old destinations and hide clicks.
- Each redirect reads the link from Postgres with one indexed lookup. There is no cache in v1, so edits apply immediately.
- The click goes into an in-memory buffer after the response, and a worker writes batches to Postgres. A full buffer drops events and logs a count; shutdown flushes it.
- Only a redirect to the destination counts as a click. Password pages, fallback redirects, error pages and `HEAD` requests do not.
- `/` redirects to `ROOT_REDIRECT_URL` if set (for example the main website), otherwise to the dashboard. The dashboard lives under `/app`.

### D. Expiry and password

- **Expiry**: a date and time entered in the instance time zone and stored in UTC.
- **Password**: 4 to 128 characters, stored as an argon2id hash. A correct password sets a signed cookie for that link, valid 24 hours; changing the password invalidates it. The limit is 5 wrong tries per link and IP in 10 minutes, and 20 per link from one IPv6 /48 block. The form advises a longer password, because short ones can be guessed.
- An existing link password can be replaced or removed, never viewed, not even by the admin.

### E. QR codes

- Each link has a QR code for its short URL plus `?src=qr`, so scans can be counted separately. Editing the destination never changes the code.
- PNG (256, 512 or 1,024 px) or SVG, black on white, error correction level M, generated on request.
- QR codes contain the base URL. If it is not HTTPS or is a local address, the page warns not to print the code.

### F. Click analytics

Each click stores: time, link, country, device type, OS, browser, referrer domain, a QR flag, a bot flag and a visitor hash.

- **No IP addresses are stored.** The visitor hash combines IP, user agent and a random salt that is replaced daily and not kept. Unique visitors are therefore counted per day, and a longer range shows the sum of daily uniques. The UI says so.
- Known bots and link-preview crawlers are flagged and excluded from all figures. The pages say how many clicks were left out.
- **Per link**: total and unique clicks, clicks over time (hourly for the last 24 hours, otherwise daily), top countries, devices, browsers, operating systems and referrers, and QR versus direct.
- **Overview**: the same figures across all visible links, the top 10 links, and a tag filter to compare campaigns.
- **Ranges**: 24 hours, 7, 30 and 90 days, and custom. Days follow the instance time zone.
- **CSV export**: clicks per link per day for the selected range and filters. Cells starting with `=`, `+`, `-` or `@`, or with one of them after a `;`, a tab or a line break, are escaped so spreadsheets do not run them as formulas.
- New clicks appear within 60 seconds. Raw events are kept until deleted by hand; there are no rollup tables in v1.

### G. REST API

**Keys**: `penny_` plus 32 random characters, shown once and stored as a SHA-256 hash with the last 4 characters. Each has a name, a scope (`read` or `read-write`), an optional expiry date and a “last used” time. They are sent as `Authorization: Bearer <key>` and cannot manage users or keys.

| Method | Path | Scope | Purpose |
| --- | --- | --- | --- |
| POST | /api/v1/links | read-write | Create a link |
| GET | /api/v1/links | read | List links; `q`, `tag`, `status`, cursor pagination |
| GET | /api/v1/links/{id} | read | Get one link |
| PATCH | /api/v1/links/{id} | read-write | Update a link |
| DELETE | /api/v1/links/{id} | read-write | Delete a link |
| GET | /api/v1/links/{id}/stats | read | Totals and breakdowns for a range |
| GET | /api/v1/links/{id}/qr | read | QR code as PNG or SVG |
| GET | /api/v1/stats | read | Overview of the key owner’s links for a range, with the top 10 links; `tag` |

- The API uses the same fields and validation as the dashboard.
- Errors look like `{"error": {"code": "slug_taken", "message": "…"}}` with the right HTTP status.
- The default limit is 120 requests per minute per key, configurable; 429 with `Retry-After` when exceeded.
- An OpenAPI 3.1 file is kept in the repository and served at `/api/openapi.yaml`. A test checks that it matches the routes.
- For another app that creates links, make it a user of its own, so its links and key stay separate from any person’s.

### H. MCP server

`penny mcp` runs on the user’s own computer over stdio and calls the REST API of the deployed server. It is configured with `PENNY_URL` and `PENNY_API_KEY`, and has no database access. The README shows how to build it as a single file for Windows, macOS and Linux.

| Tool | Inputs | Returns |
| --- | --- | --- |
| create\_utm\_link | url, utm (source, medium and campaign required), slug?, title?, tags?, expires\_at? | the new link, with its short URL, link ID and UTM fields |
| list\_links | query?, tag?, status?, limit?, cursor? | links with link ID, slug, title, destination, clicks; how to get the next page |
| get\_link\_stats | link ID, range?, from?, to? | all figures of the link’s page |
| get\_overview\_stats | tag?, range?, from?, to? | the same figures across the person’s own links, and the top 10 links |

The assistant works out the UTM fields from what the person says. The tool’s description holds the naming rules, and the assistant shows the person what it used.

MCP only creates links and reads. No tool changes or deletes a link, and link passwords cannot be set through MCP.

## Deployment

### Behind a CDN

The domain is a setting (`BASE_URL`), and Penny is expected to run behind a CDN. The CDN hides the visitor’s IP, which login limits and unique visitors need.

| `PROXY_PROVIDER` | Visitor IP header | Country header | Published IP ranges |
| --- | --- | --- | --- |
| `none` | Connection address | None | None |
| `cloudflare` | `CF-Connecting-IP` | `CF-IPCountry` | https://www.cloudflare.com/ips-v4 and `/ips-v6` |

- `CLIENT_IP_HEADER` and `COUNTRY_HEADER` override the preset, so another CDN or a header change needs no code change.
- **These headers are trusted only when the connection comes from `TRUSTED_PROXIES`** (a list of IP ranges). Otherwise anyone could fake their IP and get around the login limits.
- If a local reverse proxy sits between the CDN and Penny, that proxy is the trusted address, and it must accept traffic only from the CDN’s ranges. The docs show this setup.
- **Country**: use the CDN header when present, otherwise the country is unknown. Penny has no country database of its own, which would need a separate licence, an account and regular updates. When no click in the figures has a known country, the pages leave the countries out.
- The docs list the CDN settings to check: no caching except `/static`, no browser challenge on short links (it breaks link previews and API calls), and HTTPS between the CDN and the server.

### Server

- Docker Compose runs `app` and `postgres`, and nothing else. HTTPS comes from a reverse proxy that the operator runs in front of it; Penny brings none and uses neither port 80 nor 443. The docs say what such a proxy must do, with nginx as the example. Postgres is not exposed to the internet.
- The app listens on plain HTTP behind the proxy, runs migrations at startup, and has a `/healthz` endpoint that checks the database.
- Configuration is by environment variables only, with a documented `.env.example`. The app refuses to start if a required one is missing.
- **Domain change**: short links work on any host that reaches the server, so an old domain keeps working while it still points there. The dashboard and API answer only on the `BASE_URL` host.
- **Backups**: a documented nightly `pg_dump` copied off the server, and restore steps tested once before v1.0. Losing the database means losing every printed QR code.

### Public repository

- MIT licence. No real domains, server addresses, keys or data in code, tests, docs, screenshots or git history.
- Lint, tests, a secret scan and an image build pass before every merge. They are run with the commands in the README, and GitHub Actions repeats them on every push and pull request. CI only checks: it holds no secrets, and never deploys, tags or publishes.

## Technical design

Penny is a monolith: one Go binary serves the dashboard, redirects and API, with one Postgres database. All of them call the same service layer, which holds validation and permissions. Inside the binary, code is split into packages by area (users, links, analytics and so on).

### Stack

- Current stable Go, Gin for routing and middleware, `pgx` with `sqlc`, `golang-migrate`, `log/slog` JSON logs.
- Frontend: Go `html/template`, htmx, hand-written CSS and uPlot, embedded in the binary. No Node build step. See Frontend below.
- The official Go SDK for MCP; a QR library that supports both PNG and SVG.
- Linux amd64 and arm64 images.

### Frontend

Pages are rendered on the server. There is no separate frontend app and no JavaScript framework.

| Part | Choice |
| --- | --- |
| Pages | Go `html/template` with shared layouts and partials |
| Interactivity | htmx for search, filters, enable/disable, inline form errors and the UTM preview, which the server works out with the same code as the redirect |
| Small extras | Plain JavaScript for the copy button and tag suggestions |
| Styling | One hand-written CSS file with variables for colour, type and spacing; light and dark follow the system setting |
| Clicks over time | uPlot |
| Other breakdowns | Text rows with SVG bars, because inline styles are forbidden |

All scripts, styles and fonts are served by Penny itself. Nothing loads from a third party, so visitors are not exposed to one and the CSP stays strict.

**Pages**

- Public: setup, login, set password, link password, 404 and 410.
- App: links list, create and edit link, link details (stats and QR code), analytics overview, settings (password, API keys).
- Admin: users, plus the “All links” switch on the links list and overview.

**Look**

- Penny has its own neutral style. `BRAND_ACCENT_COLOR` (a hex colour) and `BRAND_LOGO_PATH` (a mounted PNG or SVG) adapt it to a brand without putting that brand in the repository. Both are optional.
- The app picks light or dark text on the accent colour for readable contrast, and refuses to start if the colour is not valid.
- Colours, type and the main components (buttons, forms, tables, badges, notices) are settled in 001 and reused by later features.

### Data model

| Table | Key columns |
| --- | --- |
| users | id, email (unique), name, role (admin, user), password\_hash (nullable), deactivated\_at, created\_at |
| sessions | token\_hash, user\_id, expires\_at |
| password\_tokens | token\_hash, user\_id, expires\_at, used\_at |
| links | id, user\_id, slug (unique), destination, title, tags (text array), utm (jsonb), password\_hash, expires\_at, fallback\_url, disabled\_at, click\_count, created\_at, deleted\_at |
| clicks | id, link\_id, ts, country, device, os, browser, referrer\_domain, is\_qr, is\_bot, visitor\_hash |
| api\_keys | id, user\_id, name, key\_hash, last4, scope, expires\_on (last day), last\_used\_at, revoked\_at |
| audit\_log | id, user\_id (nullable), event, target, source (web, cli), ts |

`click_count` excludes bots and is updated in the same transaction as each batch of clicks. Changes to a person’s own links are not in the audit log, whether they are made in the dashboard, through the API or through MCP.

### Other requirements

- Security headers on every page (CSP, HSTS on HTTPS, no framing). Secrets, tokens and passwords never appear in logs, except the setup token at first run.
- The dashboard and password page work with a keyboard, have proper labels and contrast, and work on a phone.

## Acceptance criteria (sample)

- [ ] `/setup` without the right token creates nothing; after setup it returns 404.
- [ ] A user cannot see, edit or get stats for another user’s link through the dashboard or API. An admin can see it, get its stats, and disable or enable it through the dashboard, but cannot edit or delete it.
- [ ] An admin’s API key cannot read another user’s link.
- [ ] Removing a user moves their links to the admin, and those links still redirect.
- [ ] The last active admin cannot be removed, deactivated or demoted.
- [ ] A deleted link’s slug cannot be used again.
- [ ] `/AbC` and `/abc` open the same link.
- [ ] A destination with its own query and `#fragment` keeps both after UTM fields are added.
- [ ] A forged `CF-Connecting-IP` from an untrusted address is ignored.

## Milestones

Each milestone is one Spec Kit feature, deployable on its own.

1. **001 Foundation**: project skeleton, config, migrations, Docker Compose, CDN and proxy settings, base styles and components, first-run admin, users, sign-in (A).
2. **002 Links**: create, tags, UTM, redirects, dashboard, admin view (B, C). Usable from here.
3. **003 QR, expiry and password** (D, E).
4. **004 Admin oversight**: admins see every link and can disable or enable it, but only the owner edits or deletes it.
5. **005 Analytics**: click pipeline, countries from the CDN, charts, CSV (F). Until then, clicks are not recorded.
6. **006 REST API** (G).
7. **007 MCP server** (H).
8. **008 Google sign-in**: skipped for v1, see Later. The number stays unused.
9. **009 Release**: load test, security review, backup and restore test, no HTTPS proxy of its own any more, CI, README, `v1.0.0`. The release is the source code at that tag; there are no ready-made downloads or images.

## Later

- Google sign-in, see the rules below.
- Ready-made downloads of the MCP connector and a published server image.
- Expire after a number of clicks, QR colours and logos.
- Email invites and self-service password reset, two-factor login for admins.
- Remote MCP with OAuth.
- Moving a link between users, duplicating a link, bulk import.
- Fetching page titles automatically (needs protection against requests to internal addresses).
- Malware checks such as Google Safe Browsing, needed if users are ever untrusted.
- Analytics rollups, retention limits, Prometheus metrics, Redis.

### Google sign-in

Decided for v1, then postponed. These rules apply when it is built:

- Uses the OAuth 2.0 authorization code flow with PKCE and OpenID Connect, with `golang.org/x/oauth2` and `go-oidc`. The button is hidden unless a client ID is configured.
- It **never creates accounts**. It works only if the admin has already added a user with that email and Google reports it as verified. Otherwise the page says to ask the admin.
- The first sign-in links the Google `sub` to the user (a new unique, nullable column `google_sub`), and later sign-ins match on `sub`. A user who has not set a password yet can use Google instead.
- Deactivated users are refused.

## Open questions

| Question | Decide before |
| --- | --- |
| What is the final domain? Printed QR codes depend on it permanently. | Printing any QR code |
| Which instance time zone (`TIMEZONE`, default UTC)? | Setting the first link expiry |
| What is the GitHub path? The name Penny is final. The Go module is called `penny` until the path is known, then renamed. | Publishing on GitHub |
