# Implementation Plan: Foundation

**Branch**: `feature/001-foundation` | **Date**: 2026-12-21 | **Spec**: [spec.md](spec.md)

**Input**: Feature specification from `/specs/001-foundation/spec.md`

## Summary

Build the part of Penny that everything else stands on: one Go binary that reads its settings, migrates
Postgres, serves server-rendered pages, and lets a first admin set up the site and manage users. Links arrive
in 002. The reasons behind each choice are in [research.md](research.md).

## Technical Context

**Language/Version**: Go 1.27

**Primary Dependencies**: Gin 1.12, pgx 5.13, golang-migrate 4.20, `golang.org/x/crypto` 0.62; sqlc 1.31 as a
build-time tool

**Storage**: PostgreSQL 18

**Testing**: `go test` with `net/http/httptest`, against a real Postgres container

**Target Platform**: Linux containers on amd64 and arm64; development also on Windows

**Project Type**: Web service with server-rendered pages and one server command

**Performance Goals**: None specific to 001. The redirect target (p95 under 20 ms) applies from 002

**Constraints**: One instance; no visitor addresses or secrets in the database or logs; no third-party assets; no
inline scripts or styles

**Scale/Scope**: Tens of users, about 10 pages, 4 tables

## Constitution Check

*GATE: checked before research and again after design. Constitution v1.1.0.*

| Principle | Result | How the design meets it |
| --- | --- | --- |
| I. Simplest design | Pass | Four runtime dependencies, justified below. No interfaces with one implementation, no background workers, and no code for later features |
| II. One binary, one database | Pass | Templates, CSS, migrations and the password list are embedded. Postgres is the only service needed; Caddy is an optional profile |
| III. One service layer | Pass | `internal/users` holds every rule and permission check and receives the acting user. `internal/web` only translates HTTP |
| IV. Links always work | Not yet applicable | There is no redirect route. Gin's automatic redirects are already off so they cannot bypass its headers in 002 |
| V. Private and safe to publish | Pass | See "Privacy in logs" in research.md. Tokens are stored as hashes, and examples use `example.com` |
| VI. Core logic is tested | Pass | Every area in FR-048 has tests, using real Postgres where SQL matters |
| Technical constraints | Pass | The listed stack. htmx is left out until 002, the first feature with something for it to do |

**New dependencies**

| Dependency | Why | Simpler option rejected |
| --- | --- | --- |
| Gin | Chosen by the maintainer; named in the PRD and constitution | `net/http` alone |
| pgx, golang-migrate | Named in the PRD and constitution | None |
| `golang.org/x/crypto` | The PRD requires argon2id, which the standard library does not have | PBKDF2 from the standard library is weaker against GPU guessing |

## Project Structure

### Documentation (this feature)

```text
specs/001-foundation/
├── spec.md
├── plan.md
├── research.md
├── data-model.md
├── quickstart.md
├── contracts/
│   ├── http.md          # pages and forms
│   ├── settings.md      # environment variables
│   └── cli.md           # server commands
├── checklists/requirements.md
└── tasks.md             # created by /speckit-tasks
```

### Source Code (repository root)

```text
cmd/penny/main.go        # start the server, or run a command
internal/
├── config/              # read and validate all settings
├── db/
│   ├── dbtest/          # test databases
│   ├── migrations/      # SQL files, embedded
│   ├── queries/         # SQL read by sqlc
│   └── sqlc/            # generated and committed
├── users/               # accounts, passwords, sessions, set-password links, limits, audit
└── web/
    ├── server.go        # Gin setup, routes, middleware
    ├── clientip.go      # visitor address
    ├── templates/       # layouts, partials, pages
    └── static/          # app.css, copy.js
Dockerfile
compose.yaml             # app, postgres, optional caddy profile
compose.test.yaml        # Postgres for tests
Caddyfile
.env.example
.gitattributes           # LF line endings on every system
.golangci.yml
sqlc.yaml
.github/workflows/ci.yml
docs/deployment.md       # proxies and CDN settings
README.md                # short first-run instructions
LICENSE
```

Tests sit beside the code they test.

**Structure Decision**: One Go module named `penny`, with four internal packages. Only `internal/web` imports Gin.
Links and analytics get their own packages when they are built.

## Request flow

Middleware runs in this order for every request:

1. Recover from panics and write one log line.
2. Set security headers and limit the body to 64 KB.
3. Answer `/healthz`, then refuse any other host than the one in `BASE_URL`.
4. Reject cross-origin changes.
5. If no admin exists, send everything except `/setup` and `/static` to `/setup`.
6. On `/app` pages, load the session with its user, or go to sign-in.

Loading the user on each request is what makes deactivation and role changes apply at once.

## Build order

Each step ends with passing tests.

1. **Skeleton**: module, settings, database start-up and migrations, health check, Docker Compose, CI.
2. **Base look**: layouts, CSS variables, shared components, brand settings, error pages.
3. **Accounts core**: password rules and hashing, sessions, set-password links, audit entries.
4. **Setup and sign-in** (stories 1 and 2), including limits and the visitor address (story 7).
5. **User management** (stories 3 and 4).
6. **Own settings and recovery command** (stories 5 and 6).
7. **Documentation and final checks** (story 8 and [quickstart.md](quickstart.md)).

## Risks

- **CI has not run yet.** The workflow is new in this feature, so its first run on GitHub may need fixes. Push the feature branch
  early to find out.
- **ArvanCloud's header is unconfirmed.** Penny refuses that preset without `CLIENT_IP_HEADER` (FR-038).
- **Wrong proxy settings weaken the sign-in limits.** If Penny cannot see real addresses, all visitors share one limit. Penny
  warns in the log, and `docs/deployment.md` shows how to check.
- **A failed migration needs a person.** Penny stops and names the version. Migrations are wrapped in transactions, so
  the schema itself is not left half changed.

## Complexity Tracking

No violations to justify.
