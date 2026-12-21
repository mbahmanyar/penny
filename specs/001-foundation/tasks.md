# Tasks: Foundation

**Input**: Design documents from `/specs/001-foundation/`

**Prerequisites**: [plan.md](plan.md), [spec.md](spec.md), [research.md](research.md), [data-model.md](data-model.md),
[contracts/](contracts/), [quickstart.md](quickstart.md)

**Tests**: Required by FR-048 and constitution principle VI. Write each story's tests first and see them fail.

**Organization**: Grouped by user story, in priority order.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: can run at the same time as other [P] tasks next to it (different files, nothing unfinished needed)
- **[Story]**: the user story in spec.md that the task belongs to

---

## Phase 1: Setup

**Purpose**: A project that builds, tests and runs in containers.

- [ ] T001 Create the Go module `penny` in `go.mod` (Go 1.27) with Gin 1.12, pgx 5.13, golang-migrate 4.20 and `golang.org/x/crypto` 0.62, and a minimal `cmd/penny/main.go` that builds
- [ ] T002 [P] Add `.gitattributes` with `* text=auto eol=lf` and PNG marked binary, and an MIT `LICENSE` without personal data beyond the project name
- [ ] T003 [P] Configure golangci-lint 2.16 in `.golangci.yml`, including a rule that only `internal/web` may import Gin
- [ ] T004 [P] Configure sqlc 1.31 for pgx v5 in `sqlc.yaml`, reading `internal/db/migrations/` and `internal/db/queries/` and writing to `internal/db/sqlc/`
- [ ] T005 [P] Create `compose.test.yaml` with PostgreSQL 18, a health check, a port on `127.0.0.1` and the matching `TEST_DATABASE_URL` in a comment
- [ ] T006 [P] Create a multi-stage `Dockerfile`: cross-compile with `$BUILDPLATFORM` for amd64 and arm64, final Alpine image, non-root user, and a `.dockerignore` that excludes `.env`, `.git` and `*.mmdb`

**Checkpoint**: `go build ./...` and `docker build .` succeed.

---

## Phase 2: Foundational

**Purpose**: What every story needs. No story can start before this is done.

### Settings and database

- [ ] T007 [P] Write tests for the core settings in `internal/config/config_test.go`: missing and invalid values are all reported in one message, and `DATABASE_URL` is never printed
- [ ] T008 Implement `BASE_URL`, `DATABASE_URL` and `LISTEN_ADDR` in `internal/config/config.go` as described in `contracts/settings.md`, collecting every problem before returning (FR-002, FR-003)
- [ ] T009 [P] Write the first migration in `internal/db/migrations/0001_foundation.up.sql`, wrapped in a transaction, with the four tables from data-model.md. `users`: email "Unique; trimmed and lowercase, enforced by a check; at most 254 characters", name "1 to 100 characters after trimming", role "`admin` or `user`", nullable `password_hash` and `deactivated_at`. `sessions` and `password_tokens`: `token_hash` primary key, `user_id` "deleted with the user; indexed". `audit_log`: `user_id` with "No foreign key, so it survives removal", source "`web` or `cli`"
- [ ] T010 Implement connecting with a wait of up to 30 seconds and embedded migrations in `internal/db/db.go`; a failed or unfinished migration returns an error naming its version (FR-004; needs T009)
- [ ] T011 Create a test helper in `internal/db/dbtest/dbtest.go` that makes one migrated database per test package from `TEST_DATABASE_URL`, fails when it is missing, and clears tables between tests (needs T010)
- [ ] T012 Test in `internal/db/db_test.go` that migrations run on an empty database, do nothing the second time, and that the constraints from T009 reject bad rows (needs T011)

### Accounts core

- [ ] T013 [P] Add a list of common passwords of 10 characters or more in `internal/users/common_passwords.txt`, with its source and licence in `internal/users/common_passwords.LICENSE`
- [ ] T014 [P] Write tests in `internal/users/password_test.go`: 9, 10, 128 and 129 characters, non-Latin characters counted as characters, common passwords in any letter case, right and wrong verification, and at most 4 hashes at once
- [ ] T015 Implement password rules and argon2id (19 MiB, 2 passes, 1 thread, 16-byte salt, 32-byte key, parameters stored with the hash) in `internal/users/password.go`, with a dummy hash for unknown accounts (FR-022; needs T013)
- [ ] T016 [P] Implement random 32-byte URL-safe tokens and SHA-256 hashing in `internal/users/token.go`, with tests in `internal/users/token_test.go`
- [ ] T017 Write the shared queries in `internal/db/queries/users.sql`, `internal/db/queries/sessions.sql` and `internal/db/queries/audit.sql`, and generate `internal/db/sqlc/` (needs T004, T009)
- [ ] T018 Create the service in `internal/users/service.go`: the `User` type with its worked-out status, errors (`ErrNotFound`, `ErrLastAdmin`, `ErrEmailTaken`, `ErrOwnAccount` and field errors), email and name clean-up, a transaction helper, the advisory lock for admin changes, and audit writing inside the caller's transaction (FR-014, FR-032; needs T017)
- [ ] T019 Test sessions in `internal/users/session_test.go`: valid for exactly 30 days whatever the activity, refused for a deactivated user, only the hash is stored, and creation fails if the password hash changed since it was verified
- [ ] T020 Implement creating, loading and ending sessions in `internal/users/session.go`, deleting expired rows at each sign-in (FR-025; needs T015, T016, T018)

### Web core and base look

- [ ] T021 [P] Create `internal/web/static/app.css`: variables for colour, type and spacing in light and dark; buttons, forms with field errors, tables, badges and notices; visible focus; no sideways scrolling at 360 pixels (FR-040, FR-041, FR-043)
- [ ] T022 Create the layout and partials in `internal/web/templates/layout.html` and `internal/web/templates/partials.html`, the error pages in `internal/web/templates/error.html`, and rendering in `internal/web/render.go`; templates are parsed at start-up and values typed into forms are kept except passwords (FR-045)
- [ ] T023 [P] Write tests in `internal/web/middleware_test.go`: security headers, `private, no-store` outside `/static`, 404 on another host except `/healthz`, 403 for cross-origin changes, a 64 KB body limit, and log lines without address, full path, query, headers or form values, including after a panic, and a plain error page without internal details when the database fails while Penny runs
- [ ] T024 Implement the Gin setup and middleware in `internal/web/server.go` and `internal/web/middleware.go`, in the order given under "Request flow" in plan.md, but only steps 1 to 4 (T027 adds session loading and T033 the setup redirect, each in its planned place), with Gin's logger, recovery, redirects and proxy handling off, and Go's server log discarded (FR-029 to FR-034; needs T022)
- [ ] T025 Serve embedded files under `/static` with a content hash and one-year caching in `internal/web/static.go`, with tests in `internal/web/static_test.go` (FR-044; needs T024)
- [ ] T026 Implement `/healthz` (200 `ok`, or 503 without details) in `internal/web/health.go`, with tests for both in `internal/web/health_test.go` (FR-005; needs T024)
- [ ] T027 Implement the session cookie in `internal/web/session.go`: `__Host-penny_session` on HTTPS and `penny_session` otherwise, `HttpOnly`, `SameSite=Lax`, and loading the user on every `/app` request, with tests in `internal/web/session_test.go` that include a form submitted after the session ended (leads to sign-in, changes nothing) (FR-028; needs T020, T024)
- [ ] T028 Connect settings, database, service and web server in `cmd/penny/main.go`, with server timeouts and a shutdown that gives requests 10 seconds to finish (FR-008; needs T008, T010, T026, T027)

### Continuous checks

- [ ] T029 Create `.github/workflows/ci.yml`, run on every push: golangci-lint, `go test -race ./...` with a Postgres service, `sqlc diff`, gitleaks 8.30 over the full history, and an image build for amd64 and arm64 (FR-046)

**Checkpoint**: Penny starts, migrates, answers `/healthz` and shows a styled 404. All tests pass.

---

## Phase 3: User Story 1 - Deploy and create the first admin (Priority: P1) 🎯 MVP

**Goal**: From a fresh clone to a signed-in admin.

**Independent Test**: Start with `docker compose up`, submit setup with the token from the log, and arrive at `/app`.

### Tests

- [ ] T030 [P] [US1] Test setup rules in `internal/users/setup_test.go`: a wrong or missing token creates nothing, two simultaneous submissions create one admin, a restart replaces the token, and it is refused forever once an admin exists
- [ ] T031 [P] [US1] Test the pages in `internal/web/setup_test.go`: every page leads to `/setup` while no admin exists, 422 with field errors, sign-in after success, and 404 for GET and POST afterwards

### Implementation

- [ ] T032 [US1] Implement the setup token (memory only, new on each start) and creating the first admin under the advisory lock in `internal/users/setup.go` (FR-009 to FR-011)
- [ ] T033 [US1] Implement GET and POST `/setup` and the redirect to it in `internal/web/setup.go`, with `internal/web/templates/setup.html` (needs T032)
- [ ] T034 [US1] Add the start page at `/app`, the redirect from `/`, and navigation in `internal/web/home.go` and `internal/web/templates/home.html`
- [ ] T035 [US1] Print the setup token and address at start-up only while no admin exists, in `cmd/penny/main.go` (needs T032)
- [ ] T036 [US1] Create `compose.yaml` with `app` and `postgres` 18: data at `/var/lib/postgresql`, no published database port, the app on `127.0.0.1`, health checks using `wget` and `pg_isready`, and 20 seconds to stop. Use `PUBLISH_ADDR` and `NETWORK_RANGE` with their defaults, reach the database as `penny-postgres`, and set no container names (FR-001, FR-006, FR-007)
- [ ] T037 [P] [US1] Create `.env.example` with the settings that work so far (`BASE_URL`, `LISTEN_ADDR`, `POSTGRES_PASSWORD`, `PUBLISH_ADDR`, `NETWORK_RANGE`) and placeholder values only (FR-002)
- [ ] T038 [US1] Write the first-run steps in `README.md` and follow them from a fresh clone (FR-047, SC-001; needs T036, T037)

**Checkpoint**: Story 1 works alone. This is the MVP.

---

## Phase 4: User Story 2 - Sign in and out safely (Priority: P1)

**Goal**: Safe sign-in on a page open to the internet.

**Independent Test**: With one account, sign in, sign out, then go over the failed-attempt limit.

### Tests

- [ ] T039 [P] [US2] Test limits in `internal/users/limiter_test.go` with a controllable clock: 5 per email and address, 20 per address, a sliding 15 minutes, 50 parallel guesses with at most 5 checked, IPv6 counted by /64, the owner still able to sign in from another address, success clears the pair but not the address, and one report per key per 15 minutes
- [ ] T040 [P] [US2] Test sign-in in `internal/users/signin_test.go`: the same error for a wrong password, unknown email and deactivated account, one hash calculated in each case, and the right audit entries, with no address or typed email in `login_limit_reached`
- [ ] T041 [P] [US2] Test the pages in `internal/web/login_test.go`: email in any letter case, 429 with `Retry-After`, `next` limited to paths starting with `/app`, and a copied cookie refused after sign-out

### Implementation

- [ ] T042 [US2] Implement the in-memory limiter, which reserves an attempt before the password check, in `internal/users/limiter.go` (FR-024)
- [ ] T043 [US2] Implement signing in with limits and audit entries in `internal/users/signin.go` (FR-023, FR-032, FR-049; needs T042)
- [ ] T044 [US2] Implement `/login` and `/logout` in `internal/web/login.go` and `internal/web/templates/login.html`, including "ask your admin" for forgotten passwords. Create `internal/web/clientip.go`, which returns only the connection address until T066 (needs T043)

**Checkpoint**: Stories 1 and 2 work: one admin can use Penny safely.

---

## Phase 5: User Story 3 - Add users and hand over access (Priority: P2)

**Goal**: Admins add and edit users and pass on set-password links.

**Independent Test**: Add a user, open the link in another browser, set a password, and see the link stop working.

### Tests

- [ ] T045 [P] [US3] Test set-password links in `internal/users/passwordlink_test.go`: used once even in parallel, expired after 72 hours, replaced by a newer one, not used up by a refused password, other sessions ended, refused for a deactivated account but allowed for one not yet set up, and the old password valid until a new one is saved
- [ ] T046 [P] [US3] Test adding, listing and editing users in `internal/users/manage_test.go`: `ErrNotFound` for a non-admin on every action, duplicate email in any letter case, and an email change that keeps the password and sessions and is audited
- [ ] T047 [P] [US3] Test the pages in `internal/web/users_test.go` and `internal/web/setpassword_test.go`: opening a link does not use it up, 404 for non-admins on every route, and the token never appears in the log

### Implementation

- [ ] T048 [US3] Add queries for set-password links and user management in `internal/db/queries/password_tokens.sql` and `internal/db/queries/users.sql`, and generate again
- [ ] T049 [US3] Implement creating and using links in `internal/users/passwordlink.go` (FR-015, FR-016, FR-026; needs T048)
- [ ] T050 [US3] Implement listing, adding and editing name and email in `internal/users/manage.go` (FR-012, FR-013, FR-020; needs T049)
- [ ] T051 [US3] Implement `/set-password/{token}` in `internal/web/setpassword.go` and `internal/web/templates/setpassword.html` (needs T049)
- [ ] T052 [US3] Implement the list, add, edit and new-link pages in `internal/web/users.go`, `internal/web/templates/users.html`, `internal/web/templates/user_form.html` and `internal/web/templates/user_link.html` (needs T050)
- [ ] T053 [P] [US3] Add the copy button in `internal/web/static/copy.js`; without the script, the link stays selectable

**Checkpoint**: A team can use Penny.

---

## Phase 6: User Story 4 - Change roles, deactivate and remove users (Priority: P2)

**Goal**: Access can be changed or withdrawn at once, without ever losing the last admin.

**Independent Test**: With two admins and one user, change a role, deactivate, reactivate and remove, then try to remove the last admin.

### Tests

- [ ] T054 [P] [US4] Test access changes in `internal/users/access_test.go`: the last active admin is protected from demotion, deactivation and removal; two simultaneous demotions leave one admin; an admin without a password does not count; nobody removes themselves; sessions and links end; the email can be reused; audit entries remain; a refused role change also leaves name and email unchanged
- [ ] T055 [P] [US4] Test the pages in `internal/web/access_test.go`: the next request after deactivation leads to sign-in, a role change applies on the next request, 409 with the reason, and 404 for a user who was just removed

### Implementation

- [ ] T056 [US4] Implement role changes, deactivation, reactivation and removal under the advisory lock in `internal/users/access.go`, with their queries in `internal/db/queries/users.sql` (FR-017 to FR-019)
- [ ] T057 [US4] Add the role to the edit form, saving name, email and role in one transaction in `internal/users/manage.go`, and the deactivate, reactivate and remove actions with a confirmation page, in `internal/web/access.go`, `internal/web/users.go` and `internal/web/templates/user_remove.html` (needs T056)

**Checkpoint**: The whole life of an account is covered.

---

## Phase 7: User Story 5 - Manage my own password and sessions (Priority: P3)

**Goal**: People look after their own access.

**Independent Test**: Sign in on two browsers, change the password in one, and see the other signed out.

- [ ] T058 [P] [US5] Test in `internal/users/account_test.go` and `internal/web/settings_test.go`: a wrong current password changes nothing and counts towards the sign-in limits (429 when reached), a change ends only the other sessions, and "Log out everywhere" ends all
- [ ] T059 [US5] Implement both actions in `internal/users/account.go`, using the limiter from T042 for the current password (FR-026, FR-027)
- [ ] T060 [US5] Implement `/app/settings` and its two forms in `internal/web/settings.go` and `internal/web/templates/settings.html` (needs T059)

**Checkpoint**: Story 5 works alone.

---

## Phase 8: User Story 6 - Recover a locked-out admin (Priority: P3)

**Goal**: One server command restores access.

**Independent Test**: Run the command for an account, open the printed link and set a password.

- [ ] T061 [P] [US6] Test the command in `cmd/penny/main_test.go`: output and exit codes from `contracts/cli.md`, and an audit entry with source `cli`
- [ ] T062 [US6] Implement `penny admin reset-password <email>` in `cmd/penny/admin.go`, using the link code from T049 (FR-021)

**Checkpoint**: Story 6 works with `docker compose exec`.

---

## Phase 9: User Story 7 - Run safely behind a CDN or proxy (Priority: P3)

**Goal**: Penny sees real visitor addresses, and nobody can fake one.

**Independent Test**: Send the same header from a trusted and an untrusted address, and compare which one the limit counts.

- [ ] T063 [P] [US7] Test in `internal/web/clientip_test.go`: forged header from an untrusted address, single value, list read from right to left, all trusted, invalid and repeated values, IPv6, a forged header having no effect on sign-in limits, and one warning per start, without an address, for a forwarding header that is not used
- [ ] T064 [P] [US7] Test every row of "Address rules" in `contracts/settings.md` in `internal/config/proxy_test.go`
- [ ] T065 [US7] Implement `PROXY_PROVIDER`, `CLIENT_IP_HEADER` and `TRUSTED_PROXIES` in `internal/config/proxy.go`, and add them to `.env.example` with the "Common setups" from `contracts/settings.md` as commented examples (FR-035, FR-038)
- [ ] T066 [US7] Read the trusted header and warn about unused ones in `internal/web/clientip.go` (FR-036, FR-037, FR-050; needs T065)
- [ ] T067 [US7] Add the optional `caddy` profile to `compose.yaml` (off by default, the only service that publishes ports 80 and 443) and a `Caddyfile` without access logs or request error logs. Check sign-in with Caddy on, and with Caddy off behind a separate Traefik container on a shared network (FR-007; needs T066)
- [ ] T068 [US7] Write `docs/deployment.md`: CDN alone, local proxy alone, both together, a server that already has a proxy (with Dokploy steps checked against its current documentation, including how to find the range for `TRUSTED_PROXIES`), passing on the original host, the CDN settings to check, and that HTTPS to the server needs a local proxy (FR-039)

**Checkpoint**: Safe to put on a public domain.

---

## Phase 10: User Story 8 - Fit the brand and any device (Priority: P3)

**Goal**: Optional brand colour and logo, and pages that work for everyone.

**Independent Test**: Start with and without brand settings, then use every page on a phone-sized screen and with only a keyboard.

- [ ] T069 [P] [US8] Test in `internal/config/brand_test.go` and `internal/web/brand_test.go`: invalid colours stop start-up, text on any colour reaches 4.5:1, an unreadable logo only logs a warning, and an SVG logo cannot run scripts
- [ ] T070 [US8] Implement `BRAND_ACCENT_COLOR` and `BRAND_LOGO_PATH` in `internal/config/brand.go`, and add them to `.env.example` (FR-042)
- [ ] T071 [US8] Serve the accent stylesheet and logo from `internal/web/brand.go` and use them in `internal/web/templates/layout.html` (needs T070)
- [ ] T072 [US8] Have the `browser-check` subagent check every page in light and dark at 360 pixels, by keyboard, with an automated accessibility check and no console errors, then fix what it finds in `internal/web/static/app.css` and `internal/web/templates/` (SC-009; needs T071)

**Checkpoint**: All stories work.

---

## Phase 11: Final checks

- [ ] T073 Run lint, all tests with the race detector, `sqlc diff`, gitleaks and both image builds in containers, using the same versions as `.github/workflows/ci.yml`
- [ ] T074 Follow every step of `specs/001-foundation/quickstart.md` from a fresh clone, including the search for leaks in the logs and a database dump (SC-001 to SC-008)
- [ ] T075 Compare the result with FR-001 to FR-050 in `specs/001-foundation/spec.md` and fix any gap
- [ ] T076 Confirm that `.github/workflows/ci.yml` passes on GitHub. The feature is not finished, and is not merged, before this passes (SC-010)

---

## Dependencies & Execution Order

```text
Setup -> Foundational -> US1 (MVP) -> US2 -> US3 -> US4 -> Final checks
                                       |      |
                                       |      +-> US6
                                       +-> US5, US7
                            US1 -> US8 (T072 last, when every page exists)
```

- **US1** needs only the foundation.
- **US2** can be tested with an account made by a test, but needs US1 to be used for real.
- **US3** needs US2, because a new user must be able to sign in.
- **US4** extends the user pages from US3.
- **US5** and **US7** need US2. **US6** needs the links from US3.
- **US8** can start after US1, but T072 waits for every page.

Within a story: tests, then queries, then the service, then pages.

### Parallel opportunities

- Setup: T002 to T006 together, after T001.
- Foundational: T007, T009, T013, T014, T016 and T021 touch separate files.
- Each story's test tasks can be written together.
- After US3: US4, US5, US6 and US7 are mostly separate. T057 and T067 change files that other tasks also touch.

### Example: User Story 2

```text
Together: T039 limiter_test.go, T040 signin_test.go, T041 login_test.go
Then:     T042 -> T043 -> T044
```

---

## Implementation Strategy

1. **MVP**: Setup, Foundational and US1, then stop and check the first run from a fresh clone.
2. **Safe for one person**: add US2.
3. **Ready for a team**: add US3 and US4.
4. **Ready for the internet**: add US5, US6 and US7.
5. **Finish**: US8 and the final checks.

Commit after each phase, or sooner at a natural point, through the `git-flow` subagent on `feature/001-foundation`. Merge only when
T076 passes.
