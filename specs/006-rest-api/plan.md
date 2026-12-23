# Implementation Plan: REST API

**Branch**: `feature/006-rest-api` | **Date**: 2026-12-23 | **Spec**: [spec.md](spec.md)

**Input**: Feature specification from `/specs/006-rest-api/spec.md`

## Summary

People create API keys in the settings, and programs use them to reach the same services as the dashboard through JSON. The API is a thin
layer in `internal/web`; keys belong to `internal/users`, next to sessions. `internal/links` gains partial changes and a list that
continues after a given link. There is one new table, one optional setting, and one dependency that only tests use. The reasons behind
each choice are in [research.md](research.md).

## Technical Context

**Language/Version**: Go 1.27

**Primary Dependencies**: as in 005; for tests only, `github.com/goccy/go-yaml` 1.19.2

**Storage**: PostgreSQL 18; new table `api_keys`

**Testing**: `go test` with `net/http/httptest`, against a real Postgres container

**Target Platform**: Linux containers on amd64 and arm64; development also on Windows

**Project Type**: Web service with server-rendered pages and a JSON API

**Performance Goals**: with 1,000 links, 95% of requests that create, read, list or change links within half a second; redirects as fast as
before

**Constraints**: a key reaches only its owner's own links; no keys, slugs, destinations or search texts in logs; answers never stored by a
CDN; one app instance

**Scale/Scope**: tens of users, a few keys each, thousands of links; 7 actions and a description, 2 new pages (new key, revoke key), 3
changed pages (settings, remove user, set-password link)

## Constitution Check

*GATE: checked before research and again after design. Constitution v1.1.2.*

| Principle | Result | How the design meets it |
| --- | --- | --- |
| I. Simplest design | Pass | Existing services, router and limiter are reused. No API framework and no code generation. Sorting, bulk changes and repeat protection are not built |
| II. One binary, one database | Pass | The description is embedded. The table arrives by a start-up migration |
| III. One service layer | Pass | Handlers only translate JSON. Field rules, partial changes, key rules and the own-links-only limit live in the services. The dashboard's edit uses the same code as the API's change |
| IV. Links always work | Pass | The redirect route does not change. Slugs cannot be changed through the API, and deleted ones stay taken |
| V. Private and safe to publish | Pass | Keys are stored as SHA-256 and shown once. Logs keep to route patterns. The description uses an example domain |
| VI. Core logic is tested | Pass | Every area in FR-036 has tests; keys, permissions, changes and paging use real Postgres |
| Technical constraints | Pass | The listed stack. The rate limit is held in memory, as allowed for one instance |

**New dependency**

| Dependency | Why | Simpler option rejected |
| --- | --- | --- |
| `goccy/go-yaml` 1.19.2 (MIT), in tests only | Reads the description to compare it with the routes. Already in `go.mod` through another package | Searching the file as text, which breaks with harmless changes of layout; writing it as JSON, which is hard to maintain by hand |

**PRD**: three changes before any code. The audit log has no source `api`, password changes do not affect keys (both decided during
specify), and `api_keys.expires_at` became `expires_on`, because it holds a day.

## Project Structure

### Documentation (this feature)

```text
specs/006-rest-api/
├── spec.md
├── plan.md
├── research.md
├── data-model.md
├── quickstart.md
├── contracts/
│   ├── api.md           # addresses, fields, answers, errors
│   ├── pages.md         # settings pages for keys and changed texts
│   └── settings.md      # API_RATE_LIMIT
├── checklists/requirements.md
└── tasks.md             # created by /speckit-tasks
```

### Source Code (repository root)

```text
internal/
├── users/
│   ├── keys.go                  # new: create, list, revoke, find the person behind a key
│   └── service.go               # changed: the own-links-only mark on a user; the time zone for last days
├── links/
│   ├── patch.go                 # new: partial changes
│   ├── change.go, input.go      # changed: Edit uses the same code; tags as a list, expiry as a moment
│   ├── links.go                 # changed: the own-links-only mark; a taken slug can be told from other problems
│   └── list.go                  # changed: listing after a given link; the mark
├── analytics/period.go          # changed: tells whether a range is known
├── attempts/attempts.go         # changed: counts every request, not only failures
├── config/                      # changed: API_RATE_LIMIT
├── db/
│   ├── migrations/0006_api_keys.up.sql
│   ├── queries/api_keys.sql     # new
│   ├── queries/links.sql        # changed: ListLinksAfter
│   └── sqlc/                    # regenerated
└── web/
    ├── api.go                   # new: key check, limit, right to write, errors
    ├── api_input.go             # new: reads JSON and query parameters strictly
    ├── api_links.go             # new: create, list, get, change, delete
    ├── api_figures.go           # new: figures and QR code
    ├── openapi.yaml             # new, embedded
    ├── keys.go                  # new: settings pages for keys
    ├── qr.go                    # changed: shares choosing format and size
    ├── middleware.go, render.go, setup.go, server.go  # changed: JSON errors under /api/, routes
    ├── settings.go, access.go   # changed: list of keys, number of keys when removing a user
    └── templates/               # new: key_new.html, key_created.html, key_revoke.html
                                 # changed: settings, user_remove, user_link
cmd/penny/main.go                # changed: passes the time zone and the limit
compose.yaml, .env.example       # changed: the new setting
README.md, docs/deployment.md    # changed: using the API, CDN settings
```

Tests sit beside the code they test.

**Structure Decision**: the API stays in `internal/web`, because it shares the router, headers, host check, logging and short addresses with
the pages. Files starting with `api` keep it apart. Keys are in `internal/users`, because they stand for a person, like a session.

## Request flow

A request under `/api/`:

1. The shared middleware sets the headers, limits the body to 64 KB and refuses any host but the configured one. The check for forms from
   other sites, the form parsing and the setup redirect skip `/api/`: the API uses no cookies and reads JSON itself.
2. The key is hashed and looked up together with its owner. Unknown, revoked, expired, or a deactivated owner: 401, the same for all.
3. The request counts towards the key's limit. Beyond it: 429.
4. For an action that changes something, the key must have the right to write. Otherwise: 403.
5. The handler reads the parameters or JSON, collects what is wrong, and calls the service as the key's owner, marked "own links only".
6. The answer is JSON or a picture. Every error goes through one function that gives it the shape of FR-028.

Only `/api/openapi.yaml` skips steps 2 to 4.

## Build order

Each step ends with passing tests.

1. **Keys and limits underneath** (stories 1, 2 and 4): migration, setting, key service, own-links-only mark, counting requests.
2. **Pages for keys** (stories 1 and 2): settings, new key, revoke, number of keys when removing a user, notes about passwords.
3. **Access and creating** (story 1): key check, errors, limit, right to write, create a link.
4. **Finding and changing** (stories 3 and 4): list, get, partial changes, status, delete; the dashboard's edit on the same code.
5. **Figures and QR codes** (story 5).
6. **Description, documentation and final checks** (story 6): OpenAPI file and its check, README, deployment guide,
   [quickstart.md](quickstart.md).

## Risks

- **An admin's key could reach everyone's links.** The mark is checked in the services, not in handlers. One test goes through every API
  route with an admin's key and another person's link, and fails when a route is missing from its list.
- **The dashboard's edit changes underneath.** Its existing tests must pass without being changed.
- **An error page meant for people could slip into the API.** Shared error functions decide by the address. Tests cover an unknown address, a
  wrong host, a body that is too large, and a panic.
- **Two changes at once could overwrite each other.** Sent fields are merged into the link while its row is locked. A test sends two
  changes at the same time.
- **Hashing link passwords is slow on purpose.** It happens before the row is locked, and the existing cap on simultaneous hashes also
  covers the API.
- **The description could go out of date in its fields.** The automated check covers addresses and actions, as the spec asks. Fields are
  compared by hand in the quickstart.

## Complexity Tracking

No violations to justify.
