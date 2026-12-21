# Implementation Plan: Links

**Branch**: `feature/002-links` | **Date**: 2026-12-21 | **Spec**: [spec.md](spec.md)

**Input**: Feature specification from `/specs/002-links/spec.md`

## Summary

Add short links: create, organise, find and stop them in the dashboard, and redirect visitors. A new service package,
`internal/links`, holds the rules, and `internal/web` stays a thin layer over it. There is one new table, one new setting and
one new script (htmx). The reasons behind each choice are in [research.md](research.md).

## Technical Context

**Language/Version**: Go 1.27

**Primary Dependencies**: as in 001, plus htmx 2.0.11 (embedded file) and `golang.org/x/net/idna`

**Storage**: PostgreSQL 18; one new table, `links`

**Testing**: `go test` with `net/http/httptest`, against a real Postgres container

**Target Platform**: Linux containers on amd64 and arm64; development also on Windows

**Project Type**: Web service with server-rendered pages

**Performance Goals**: Redirects under 20 ms p95 at 100 per second; list, search and filters within 1 second at 1,000 links

**Constraints**: One database lookup per redirect and no cache; nothing from third parties; no inline scripts or styles; no
slugs, destinations or visitor addresses in logs

**Scale/Scope**: Tens of users, thousands of links, 4 new pages

## Constitution Check

*GATE: checked before research and again after design. Constitution v1.1.1.*

| Principle | Result | How the design meets it |
| --- | --- | --- |
| I. Simplest design | Pass | Ordinary forms and full pages; htmx only swaps part of them. No columns, settings or code for 003 to 005. Two additions are justified below |
| II. One binary, one database | Pass | htmx is embedded. The table arrives by a start-up migration. `ROOT_REDIRECT_URL` is optional |
| III. One service layer | Pass | `internal/links` receives the acting user and holds every rule. The permission check is part of each query, so a hidden link and a missing one look the same |
| IV. Links always work | Pass | Every answer sends `private, no-store`. Slugs are unique across deleted rows, and no code changes one. Removing a user moves their links in the same transaction |
| V. Private and safe to publish | Pass | The log keeps route patterns only. Audit entries name the slug, never the destination. Examples use `example.com` |
| VI. Core logic is tested | Pass | Every area in FR-035 has tests, using real Postgres where SQL matters |
| Technical constraints | Pass | The listed stack. The PRD was updated first for the server-side UTM preview |

**New dependencies**

| Dependency | Why | Simpler option rejected |
| --- | --- | --- |
| htmx 2.0.11 | Named in the PRD and constitution; drives search, filters, enable/disable and the UTM preview | Full page loads only, which cannot preview while typing |
| `golang.org/x/net/idna` | Turns non-Latin domains into the form that redirects need, and reveals disguised spellings of Penny's own host. Already an indirect dependency | Refusing such domains, which would exclude real websites |

## Project Structure

### Documentation (this feature)

```text
specs/002-links/
├── spec.md
├── plan.md
├── research.md
├── data-model.md
├── quickstart.md
├── contracts/
│   ├── http.md          # redirects, pages, forms, reserved slugs
│   └── settings.md      # ROOT_REDIRECT_URL
├── checklists/requirements.md
└── tasks.md             # created by /speckit-tasks
```

### Source Code (repository root)

```text
internal/
├── config/config.go             # changed: ROOT_REDIRECT_URL
├── db/
│   ├── migrations/0002_links.up.sql
│   ├── queries/links.sql
│   └── sqlc/                    # regenerated
├── destination/                 # new: check an address, add UTM fields. No database
├── links/                       # new: slugs, tags, create, list, change, look up
├── users/access.go              # changed: removal moves the links
└── web/
    ├── server.go, middleware.go, setup.go   # changed: public routes
    ├── session.go               # changed: expired session during an htmx request
    ├── redirect.go              # new: /{slug} and /
    ├── links.go                 # new: dashboard pages
    ├── templates/               # new: links, link_form, link_delete, visitor; home.html goes
    └── static/                  # new: htmx.min.js, tags.js; copy.js extended
cmd/penny/main.go                # changed: create the links service
compose.yaml, .env.example       # changed: ROOT_REDIRECT_URL
README.md, docs/deployment.md    # changed: links, old domains, root redirect
```

Tests sit beside the code they test.

**Structure Decision**: `internal/destination` is separate from `internal/links` because the settings check needs it too, and it
is easy to test without a database. `internal/links` uses `users.User`, `users.ErrNotFound` and `users.FieldErrors`, so the web layer
handles both services alike.

## Request flow

The middleware order from 001 stays. **Public routes** (`/{slug}`, `/` and `/static`) now skip three steps:

| Step | Why public routes skip it |
| --- | --- |
| Host check | Short links and their error pages work on every host |
| Form parsing | It also parses the query, so a malformed extra parameter would give a 400 instead of a redirect |
| Redirect to setup | A visitor should get "not found", not the setup page |

They are recognised by the matched route pattern, not by the path, so no dashboard page can slip through. `/healthz` keeps its own
exceptions from 001.

A redirect then does this:

1. Lowercase the slug. If it does not have the form of a slug, answer 404 without a query.
2. Look it up, waiting at most 3 seconds. On an error, answer 503.
3. Unknown or deleted: 404. Disabled: 410.
4. Otherwise build the final address, remove `Referrer-Policy` from the response, and answer 302.

## Build order

Each step ends with passing tests.

1. **Rules without pages**: migration, destination checks, UTM merging, slug rules, creating a link.
2. **Redirects** (stories 1 and 6): public routes, `/{slug}`, `/`, visitor error pages, create form, reserved-slug check.
3. **List and changes** (story 2): list, search, filters, pages, edit, disable, enable, delete, htmx, copy button.
4. **Tags and UTM** (story 3): fields, suggestions, preview.
5. **Admin view and removal** (stories 4 and 5): owner filter, audit entries, moving links.
6. **Documentation and final checks**: README, settings, deployment guide and [quickstart.md](quickstart.md).

## Risks

- **Skipping the host check could expose the dashboard on old domains.** A test requests every registered route on another host and
  expects 404 from all but the public ones and `/healthz`.
- **A page added later could hide an existing short link**, because Penny's own pages win over slugs. The reserved list includes the
  addresses planned in the PRD, and a test fails when a route is not reserved.
- **Address handling has many odd cases.** A table of at least 20 destinations covers merging, encoding and non-Latin text (SC-006).
- **Every link is one database lookup away from failing.** This is the PRD's choice; visitors get a 503 that is not stored.

## Complexity Tracking

No violations to justify.
