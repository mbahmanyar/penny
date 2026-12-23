# Tasks: REST API

**Input**: Design documents from `/specs/006-rest-api/`

**Prerequisites**: [plan.md](plan.md), [spec.md](spec.md), [research.md](research.md), [data-model.md](data-model.md),
[contracts/](contracts/), [quickstart.md](quickstart.md)

**Tests**: Required by FR-036 and constitution principle VI. Write each story's tests first and see them fail. Where the
foundation or an earlier story already does what a test checks, the test may pass at once. Tests that depend on the database use a
real Postgres.

**Organization**: Grouped by user story, in priority order.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: can run at the same time as other [P] tasks next to it (different files, nothing unfinished needed)
- **[Story]**: the user story in spec.md that the task belongs to

---

## Phase 1: Setup

**Purpose**: The one new setting. The only new dependency, `goccy/go-yaml`, is already in `go.mod`.

- [X] T001 [P] Test `API_RATE_LIMIT` in `internal/config/config_test.go`: 120 when not set or empty; "A whole number from 1 up; anything else stops startup", so `0`, `-1`, `1.5`, `abc` and a number too large for an int are refused and listed with the other problems
- [X] T002 Add `APIRateLimit int` to `Config` and read it in `internal/config/config.go`. Pass it on in `compose.yaml` as `API_RATE_LIMIT: ${API_RATE_LIMIT:-}`. In `.env.example`, describe it (requests per minute for each API key, default 120) and add to `TIMEZONE` that it also decides when the last day of an API key is over (contracts/settings.md; needs T001)

**Checkpoint**: `go test ./...` passes.

---

## Phase 2: Foundational

**Purpose**: The table, the key service, the own-links-only limit and the counting of requests. Nothing new is visible yet.

- [X] T003 Write `internal/db/migrations/0006_api_keys.up.sql`, wrapped in a transaction like `0005_clicks.up.sql`. Table `api_keys`: `id` bigint primary key, "Generated"; `user_id` bigint not null references `users` on delete cascade, "The person the key acts for"; `name` text not null, "Trimmed, 1 to 100 characters, no control characters"; `key_hash` bytea not null unique, "SHA-256 of the whole key, 32 bytes"; `last4` text not null, "The last 4 characters"; `scope` text not null, "`read` or `read-write`"; `expires_on` date, may be null, "The last day the key works, in the instance time zone"; `last_used_at` timestamptz, may be null, "Accurate to about a minute"; `revoked_at` timestamptz, may be null, "Never emptied again"; `created_at` timestamptz not null default now(). Enforce the length of the name, the length of the hash, the length of `last4` and the two scopes with checks. Index `(user_id)`. Add `api_keys` to the `TRUNCATE` in `internal/db/dbtest/dbtest.go`, which otherwise fails because of the new reference
- [X] T004 Test in `internal/db/db_test.go` that a 005 database with users, sessions, links and clicks migrates with all of them unchanged, that each check of T003 and the unique hash reject a wrong value, and that deleting a user deletes their keys (needs T003)
- [X] T005 Write `internal/db/queries/api_keys.sql` and generate `internal/db/sqlc/` with the command in `README.md`: insert a key; find by hash the key and its owner, only if `revoked_at` is null, `expires_on` is null or not before `@today`, and the owner's `deactivated_at` is null; set `last_used_at` if it is null or before a given moment; list a person's keys with `revoked_at` null, newest first; get one such key by ID and user ID; set `revoked_at` by ID and user ID, only if still null, returning the name and last 4 characters; count a person's keys that are not revoked, not past their last day, and whose owner is not deactivated. In `sqlc.yaml`, add overrides so that `date` becomes `time.Time`, and `*time.Time` when it may be null (needs T003)
- [X] T006 [P] Test a new method `Take(rule Rule) error` in `internal/attempts/attempts_test.go`: it counts at once; with a limit of 5, the sixth call within the window gets `TooManyAttempts` whose `RetryAfter` is the time until the oldest counted request is a window old; refused calls are not counted; other keys are not affected; never more than the limit in any window of 60 seconds, also with many calls at once (race detector)
- [X] T007 Implement `Limiter.Take` in `internal/attempts/attempts.go` with the existing sliding window and sweep. The existing methods do not change. Widen the package comment, which speaks only of failed password checks (needs T006)
- [ ] T008 [P] Test `internal/users/keys_test.go`: `CreateKey` returns `penny_` and 32 characters from `A-Z` and `2-7`, different each time; only the SHA-256 and the last 4 characters are stored; the name is trimmed, and a missing name, more than 100 characters and control characters give `FieldErrors` under `name`; a scope other than `read` or `read-write` under `scope`; a day that does not exist or is before today in the instance time zone under `expires_on`, while today is accepted; a refused input stores nothing; the audit log gets `api_key_created` with source `web`, the person, and a target of the name and last 4 characters, never the key; a removed person gets `ErrNotFound`. `UserByKey` returns the owner with `OwnLinksOnly` set and the key's ID and scope; `ErrNotFound` for an unknown, malformed (without a query), revoked (set by SQL) or expired key and for a deactivated owner, and works again after reactivation; a key works until the end of its last day in zones ahead of and behind UTC, and follows a new zone. `NoteKeyUse` stores the time when there is none or it is more than a minute old, and otherwise leaves it
- [ ] T009 Implement `internal/users/keys.go`: the type `APIKey` (ID, name, last 4 characters, scope, `ExpiresOn`, `LastUsedAt`, creation time, whether it has expired, and `CanWrite()`), `CreateKey(ctx, actor, KeyInput{Name, Scope, ExpiresOn string})`, `UserByKey` and `NoteKeyUse`. The key is `"penny_" + (rand.Text() + rand.Text())[:32]` from `crypto/rand`, because one `rand.Text()` has only 26 characters. Hash it with SHA-256. Map a foreign key violation (`23503`) to `ErrNotFound`. Insert and audit entry go in one transaction. In `internal/users/service.go`, change `NewService` to `NewService(pool, zone *time.Location)`, add the field `OwnLinksOnly` to `User` and the method `SeesAllLinks()`, true for admins without the mark. Adapt every caller, tests included: `cmd/penny/main.go`, `cmd/penny/admin.go` (both with `cfg.TimeZone`) and the test files that call `NewService` (FR-002 to FR-004, FR-007, FR-010; needs T005, T008)
- [ ] T010 [P] Test in `internal/links/access_test.go` that an admin with `OwnLinksOnly` gets `users.ErrNotFound` for another person's link from `Get`, `Edit`, `Disable`, `Enable` and `Delete`, lists only their own even with `Everyone` or `OwnerID` set, gets only their own tags and no `CountOwned` of others, can still enable a held link that has become their own, and that an admin without the mark behaves as before
- [ ] T011 In `internal/links/links.go`, `internal/links/change.go` and `internal/links/list.go`, use `SeesAllLinks` instead of `IsAdmin` wherever it decides which links can be seen: get, lock, list, count and tags. `MayEnable` and `MayHold` keep `IsAdmin` (FR-014, FR-022; needs T009, T010)

**Checkpoint**: Every earlier test passes, with only the calls of `users.NewService` adapted.

---

## Phase 3: User Story 1 - Create short links from a program (Priority: P1) 🎯 MVP

**Goal**: A person creates a key in the settings, and a program creates links with it.

**Independent Test**: Create a key in the settings, send one request with it that creates a link, open the short address, and find the
link in the dashboard.

### Tests

- [ ] T012 [P] [US1] Test in `internal/web/keys_test.go`: GET `/app/settings/keys/new` shows `name`, `scope` with `read` chosen, and an optional day `expires_on`; the settings page offers "Create API key"; POST `/app/settings/keys` shows the whole key once with a copy button, says it will not be shown again, and sends `private, no-store`; the key is in no other page, address or log line; a missing or too long name, an unknown right and a day that does not exist or is before today give 422, the message beside the field and no key; signed-in people only, and a request from another site is refused
- [ ] T013 [P] [US1] Test in `internal/web/api_test.go`, with a helper that sends a request with a key and a JSON body: no key, a wrong one, a revoked one (set by SQL), an expired one and one of a deactivated user all get the same 401 body with code `invalid_key` and `WWW-Authenticate: Bearer`; a key in the query and a session cookie without a key are refused the same way; a read-only key gets 403 `read_only_key` for creating and nothing changes; another host, an unknown address under `/api/` and an unknown method get 404 `not_found`; before setup, 401 and no redirect; a panic (route added by the test) gives 500 `internal` without details; a body over 64 KB gives 413 `too_large`; every answer has the shape `{"error": {"code", "message"}}`, is JSON, sends `private, no-store` and has no CORS header; a body sent as `application/x-www-form-urlencoded`, as `curl -d` does, is read as JSON; a request with `Sec-Fetch-Site: cross-site` is not refused as a form from another site; a successful call stores the last use; the log holds no key
- [ ] T014 [P] [US1] Test `links.CreateFrom` and `links.Check` in `internal/links/patch_test.go`: every field is saved as `Create` saves the same input (SC-004, a table of accepted and refused values given to both); an expiry is rounded down to the minute and must be in the future; a tag with a comma, `""` as password, and a status are refused; all wrong fields are named at once; a taken slug matches both `errors.Is(err, ErrSlugTaken)` and `errors.As` into `users.FieldErrors`
- [ ] T015 [P] [US1] Test POST `/api/v1/links` in `internal/web/api_links_test.go`: 201 with every field of contracts/api.md "A link", times in UTC, `expires_at` and `disabled_by_admin` `null`, and no password or hash; the short address works; the link belongs to the key's owner and shows in the dashboard; a random slug when it is missing, `null` or `""`; a taken slug gives 409 `slug_taken`; several wrong fields give 422 `invalid_fields` naming each, UTM ones as `utm.source`; wrong fields together with a taken slug give the fields; unknown fields (also inside `utm`), `status`, `id`, `clicks` and `created_at` are refused by name; a wrong JSON type names the field; `password: ""` and an expiry without offset are refused; a body that is empty, not JSON, not one object or followed by more text gives 400 `invalid_request`; an unknown or repeated query parameter gives 422 by name, and an unreadable query 400; no log line holds the slug or destination

### Implementation

- [ ] T016 [US1] Add `internal/links/patch.go` with the type `Patch`, where nil means "not sent": `Destination`, `Title`, `Fallback`, `Status` as `*string`; `Tags *[]string`; the five UTM fields as `*string`; `SetExpiry bool` with `ExpiresAt *time.Time`; `Password *string` and `RemovePassword bool`. Add `CreateFrom(ctx, actor, slug string, p Patch)` and `Check(current Link, slug string, p Patch) users.FieldErrors`, which returns what is wrong without writing (a zero `current` means a new link). In `internal/links/input.go`, change the shared checks to take tags as a list and the expiry as a moment rounded down to the minute, refusing a comma inside a tag; `Create` and `Preview` split and read the typed text as before, and `Input` stays as it is. A `Password` that is set but empty is refused; a `Status` in a new link is refused. In `internal/links/links.go`, add `ErrSlugTaken` and return it together with the field message, wrapped with two `%w`. All existing tests pass unchanged (FR-018; needs T011, T014)
- [ ] T017 [US1] Add `internal/web/keys.go` with GET `/app/settings/keys/new` and POST `/app/settings/keys`, the templates `internal/web/templates/key_new.html` and `internal/web/templates/key_created.html` (`data-copy` button as in `user_link.html`; the key comes straight from the service, with no redirect), the "Create API key" link in `internal/web/templates/settings.html`, and the routes in `internal/web/server.go` (contracts/pages.md; FR-001, FR-004, FR-037; needs T009, T012)
- [ ] T018 [US1] Add `internal/web/api.go` (FR-011 to FR-016, FR-028, FR-029, FR-032; needs T009, T013):
  - One function writes every API error. Codes and statuses as in contracts/api.md "Errors"; `fields` only with `invalid_fields`, with the message "Some fields are not valid.".
  - In `internal/web/render.go`, `errorPage` and `unknownPage` call it when the path starts with `/api/`: 404 `not_found`, 413 `too_large`, 500 `internal`.
  - `checkOrigin` and `readForm` in `internal/web/middleware.go` and `redirectToSetup` in `internal/web/setup.go` skip `/api/`.
  - `requireKey` reads only `Authorization: Bearer <key>`, calls `UserByKey`, stores the user where `currentUser` finds it, and calls `NoteKeyUse`; if that fails, log it and go on.
  - `requireWrite` answers 403 for a read-only key. The order of checks is host, key, (limit, T044), right to write, then the request.
  - Register the group `/api/v1` in `internal/web/server.go`. No CORS headers.
- [ ] T019 [US1] Add `internal/web/api_input.go`: read the body into named raw parts, then each known field into its type, so that all wrong and unknown fields are named at once and `null` differs from missing. For `destination`, `title`, `fallback_url`, `status` and the UTM fields, `null` becomes `""`; `utm: null` empties all five; `tags: null` and `[]` empty the list; `expires_at` is RFC 3339 with offset or `Z`, and `null` or `""` empties it; `password: null` sets `RemovePassword`, and `""` stays a set, empty password. Not one JSON object, or text after it: 400; over the limit: 413. The content type is not checked. Also a reader for query parameters that refuses unknown and repeated ones by name (422) and an unreadable query (400). The adapter holds no field rules of its own (FR-019, FR-020; needs T016, T018)
- [ ] T020 [US1] Add `internal/web/api_links.go` with the JSON shape of a link (contracts/api.md "A link": `short_url` from `shortAddress`, `tags` never `null`, all five `utm` fields, times in UTC, `disabled_by_admin` as `{"at", "reason"}` for a held link) and POST `/api/v1/links`, which needs the right to write. A field `slug` may be a string or `null`. If the reader found problems, add those of `links.Check` (the reader's message wins) and write nothing. Rename `utm_x` to `utm.x`. `ErrSlugTaken` is 409 `slug_taken`, `users.ErrNotFound` is 404. Register the route in `internal/web/server.go` (FR-017, FR-018, FR-021, FR-025; needs T015, T016, T018, T019)

**Checkpoint**: A program can create links. This is the MVP of 006.

---

## Phase 4: User Story 2 - Keep keys under control (Priority: P1)

**Goal**: People see and revoke their keys, and keys stop when their owner is deactivated or removed.

**Independent Test**: Create a read-only key, a key that expires and a third one. Use each, revoke one, deactivate the user,
reactivate them, and try all keys after each step.

### Tests

- [ ] T021 [P] [US2] Test in `internal/users/keys_test.go`: `ListKeys` gives only the person's own keys that are not revoked, newest first, with expired ones marked; `GetKey` and `RevokeKey` give `ErrNotFound` for an unknown, revoked or someone else's ID, an admin's attempt included; a revoked key stops at once; an expired one can be revoked; `api_key_revoked` is in the audit log with name and last 4 characters; `CountActiveKeys` is for admins only, leaves out revoked and expired keys, and is 0 for a deactivated user; `RemoveUser` deletes the user's keys, and their links work and move to the admin
- [ ] T022 [P] [US2] Test in `internal/web/keys_test.go` the rest of contracts/pages.md: the settings list name, last 4 characters, "Read" or "Read and write", last day or "No expiry", "Expired", last use or "Never used", and never the key; the last day shows as typed in a zone behind UTC; the list also appears after a failed password change; revoking asks first, with name and last 4 characters, then returns with a message; another person's key ID is "not found" for both; "API keys keep working; revoke them below." or the like at "Change password" and "Log out everywhere"; the remove-user page says how many active keys will stop and nothing when there are none; a new set-password link says the person's keys keep working and that they should check them after signing in if someone else may have used the account, which the page after "Add user" does not say
- [ ] T023 [P] [US2] Test in `internal/web/api_test.go`: after revoking, after the last day, after deactivating and after removing the user, the very next request gets 401 (SC-003); after reactivating, the same key works; after a password change, a password set by link and "Log out everywhere", it still works

### Implementation

- [ ] T024 [US2] Add `ListKeys`, `GetKey`, `RevokeKey` and `CountActiveKeys` to `internal/users/keys.go`, with the event `api_key_revoked` written in the same transaction (FR-001, FR-005 to FR-008, FR-010; needs T021)
- [ ] T025 [US2] List the keys in `internal/web/templates/settings.html` from `internal/web/settings.go`, with the notes about passwords and logging out. Add GET and POST `/app/settings/keys/:id/revoke` in `internal/web/keys.go` with `internal/web/templates/key_revoke.html`, register them in `internal/web/server.go`, and style the list in `internal/web/static/app.css` if needed. Format the last day without changing its zone; the template function `day` would shift it (FR-005, FR-006, FR-009; needs T022, T024)
- [ ] T026 [US2] Show the number of active keys in `internal/web/templates/user_remove.html` from `internal/web/access.go`, and the note about keys in `internal/web/templates/user_link.html` for a new link of an existing account only, from `internal/web/users.go` (FR-008, FR-009; needs T022, T024)

**Checkpoint**: Every key can be stopped. T023 passes.

---

## Phase 5: User Story 3 - Find and change links from a program (Priority: P2)

**Goal**: A program lists, reads, changes and deletes its owner's links.

**Independent Test**: With 60 links, read all of them page by page with and without filters. Change single fields of one, disable,
enable and delete it, and compare with the dashboard after each step.

### Tests

- [ ] T027 [P] [US3] Test `links.ListAfter` in `internal/links/list_test.go`: newest first by creation time and then ID, also with equal times; pages of 25 by default and 1 to 100; no next marker on the last page; search, tag and status give the same links as `List` with the same filter, also together; 1,000 links are each seen exactly once while others are added between pages (SC-006), and links deleted or changed meanwhile do not disturb the rest; an unknown status and a limit of 0 or 101 give `FieldErrors`; with `OwnLinksOnly`, only own links, whatever the marker says
- [ ] T028 [P] [US3] Test `links.Patch` in `internal/links/patch_test.go`: each field alone changes only that field, also on a link with password, tags and expiry; a UTM field alone keeps the other four; every optional field can be emptied, the destination cannot; an empty patch changes nothing; one wrong field saves nothing; an unchanged expiry, also a past one sent again, is allowed, a changed one must be in the future; `RemovePassword` removes, a new password replaces, `""` is refused; `disabled` and `active` work, an expired link stays expired; a held link gives `ErrHeld` to its owner and nothing else of that patch is saved, while other changes work, and an admin's own held link can be activated with `OwnLinksOnly`; two patches of different fields at the same moment are both kept; slug, owner, clicks and creation time never change
- [ ] T029 [P] [US3] Test in `internal/web/api_links_test.go` GET `/api/v1/links`, GET, PATCH and DELETE `/api/v1/links/:id`: the answers of contracts/api.md; `limit`, `cursor`, `q`, `tag`, `status`, with 422 naming each bad one, a damaged `cursor` included; `next_cursor` `null` on the last page; a read-only key can list and get but gets 403 for PATCH and DELETE; an unknown, deleted or non-numeric ID is 404; PATCH returns the link as it is now; `slug` and other fields that cannot be set are refused by name; `link_held` is 409, and the link shows `disabled_by_admin` with the reason; DELETE gives 204 without a body, the link is gone for visitors, dashboard and API, its slug stays taken, and nothing is added to the audit log; no log line holds a search text, slug or destination

### Implementation

- [ ] T030 [US3] Add `ListLinksAfter` to `internal/db/queries/links.sql`, with the conditions of `ListLinks`, `(created_at, id) <` an optional given pair, newest first, and generate `internal/db/sqlc/`. Add `ListAfter(ctx, actor, Filter, after *Mark, limit int)` to `internal/links/list.go`, with `Mark{CreatedAt, ID}`, which reads one link more than asked to know whether there is a next page, takes the owner from `Filter.Owner`, and checks status and limit in a function that the handler can also call (FR-023; needs T027)
- [ ] T031 [US3] Add `Patch(ctx, actor, id, p Patch)` to `internal/links/patch.go`: read the link first (who is asking comes before the input), check, hash a new password before the lock, then under the row lock put the sent fields into the stored link, check the result, refuse `active` on a held link for non-admins with `ErrHeld`, and save fields, password and status in one transaction. Only the owner may, as for `Edit`. Rewrite `Edit` in `internal/links/change.go` as a patch with every field, keeping the stored expiry when the typed text equals `ExpiryText` of it. The existing tests of `internal/links` and `internal/web` pass without being changed (FR-019, FR-022; needs T016, T028)
- [ ] T032 [US3] Add GET `/api/v1/links` and `/api/v1/links/:id` to `internal/web/api_links.go` and `internal/web/server.go`. The marker is the creation time (to the microsecond) and ID of the last link as URL-safe base64, not signed; one that cannot be decoded is 422 under `cursor`. Filters are sent again with each page (FR-017, FR-023; needs T029, T030)
- [ ] T033 [US3] Add PATCH and DELETE `/api/v1/links/:id` to `internal/web/api_links.go` and `internal/web/server.go`, both needing the right to write. Look the link up before reading the body, so that an ID that may not be seen is 404 whatever was sent. If the reader found problems, add those of `links.Check` and write nothing. `ErrHeld` is 409 `link_held`. DELETE asks nothing and uses `links.Delete` (FR-017, FR-019, FR-022, FR-024; needs T031, T032)

**Checkpoint**: A program can keep its links up to date.

---

## Phase 6: User Story 4 - Reach only one's own links (Priority: P2)

**Goal**: No key reaches another person's link, at any address of the API.

**Independent Test**: With an admin, a user and links of both, call every address of the API with the admin's key and the ID of the
user's link, and compare the answers with those for an ID that does not exist.

### Tests

- [ ] T034 [P] [US4] Test in `internal/web/api_access_test.go`: a table of every route under `/api/v1`, which fails when `s.engine.Routes()` has one that is missing from it; for each, with an admin's key and with a user's key, another person's link gives the same status and body as ID 999999, also with a body or query that is wrong, and nothing changes; each route without a valid key gives 401, and each changing route gives 403 with a read-only key; listing with an admin's key gives only the admin's own, and after a user is removed also the moved links; a key in `Authorization` opens nothing under `/app`; a session cookie alone is refused by every route; a user who became admin, or the other way round, reaches the same links as before
- [ ] T035 [P] [US4] Test in `internal/analytics/access_test.go` that an admin with `OwnLinksOnly` gets `users.ErrNotFound` from `OfLink` for another person's link, and only their own figures from `Overview` with any owner filter

### Implementation

- [ ] T036 [US4] Make T034 and T035 pass, fixing in `internal/links/`, `internal/analytics/` or `internal/web/api_links.go` whatever they find. The limit stays in the services, not in the handlers (FR-014, FR-015, SC-002; needs T033, T034, T035)

**Checkpoint**: A leaked key never exposes anyone else's links.

---

## Phase 7: User Story 5 - Read figures and QR codes from a program (Priority: P3)

**Goal**: A program reads a link's figures and fetches its QR code.

**Independent Test**: For a link with known clicks, read the figures for every range and compare them with the link's page. Fetch the
code in each format and size and compare it with the dashboard's download.

### Tests

- [ ] T037 [P] [US5] Test in `internal/analytics/period_test.go` that `KnownRange` is true for `24h`, `7d`, `30d`, `90d` and `custom` only
- [ ] T038 [P] [US5] Test in `internal/web/api_figures_test.go`: GET `/api/v1/links/:id/stats` has every field of contracts/api.md "Figures", equal to what `OfLink` gives the link's page for every range (SC-005); `30d` without a range; `from`, `to` and values with the offset of a non-UTC instance zone; `unit` `hour` for `24h`, else `day`; empty lists, never `null`; `custom` without or with a bad `from` or `to` is 422 under that name; `from` or `to` with another range, and an unknown range, are 422, the latter naming the allowed values. GET `/api/v1/links/:id/qr` gives byte for byte what the dashboard gives for SVG (default) and PNG at 256, 512 (default) and 1024, with `image/svg+xml` or `image/png`; an unknown format or size, and `size` with SVG, are 422 naming the allowed values. Both work with a read-only key, and another person's or an unknown link is 404 whatever the query

### Implementation

- [ ] T039 [US5] Add `KnownRange(name string) bool` to `internal/analytics/period.go`. `OfLink` and the pages still count an unknown range as `30d` (needs T037)
- [ ] T040 [US5] Add GET `/api/v1/links/:id/stats` in `internal/web/api_figures.go` and `internal/web/server.go`: look the link up first, then check the query, then call `analytics.OfLink`. `from` is the first start and `to` the period's `End`, both `.In(s.zone)`; `range` is the one applied; `time_zone` the zone's name; `Visitors`, `Bots`, `OverTime`, `Systems`, `Sites`, `FromQR` and `Others` become `unique_visitors`, `bot_clicks_left_out`, `clicks_over_time`, `operating_systems`, `referrers`, `qr_clicks` and `other_clicks`. Add the route to the table in `internal/web/api_access_test.go` (FR-017, FR-026; needs T036, T038, T039)
- [ ] T041 [US5] Move the choice of format and size and the making of the picture from `linkQR` into a function in `internal/web/qr.go`, used by the page and by GET `/api/v1/links/:id/qr` in `internal/web/api_figures.go`. The dashboard behaves as before. The API has no `download` parameter. Register the route in `internal/web/server.go` and add it to the table in `internal/web/api_access_test.go` (FR-017, FR-027; needs T038, T040)

**Checkpoint**: Reports and design tools can read from Penny.

---

## Phase 8: User Story 6 - Learn the API and run it safely (Priority: P3)

**Goal**: The server describes its API, and one program cannot take all the capacity.

**Independent Test**: Load the description into a common API tool, and make every call from there. Then send more requests in a minute
than allowed.

### Tests

- [ ] T042 [P] [US6] Test in `internal/web/api_limit_test.go`, with a clock the test controls: with a limit of 5, the sixth request with a key gets 429 `rate_limited` and `Retry-After` in whole seconds, rounded up, and changes nothing; requests that fail for another reason count (403, 404 of a link, 422); refused ones do not; another key of the same person, the dashboard and redirects are not affected; after the wait it works; requests without a valid key are not limited; without a set limit it is 120
- [ ] T043 [P] [US6] Test in `internal/web/openapi_test.go`: GET `/api/openapi.yaml` works without a key on the configured host and is 404 on another; it parses with `github.com/goccy/go-yaml` and says OpenAPI 3.1; its addresses and methods equal the routes under `/api/` in both directions (`:id` is `{id}`), so a missing or extra one fails (FR-034); every error code of `internal/web/api.go` is listed; the only server is `https://links.example.com`

### Implementation

- [ ] T044 [US6] Add `APIRateLimit` to `web.Options` in `internal/web/server.go` (0 means 120) and a limiter `attempts.New(time.Minute, time.Now)`. In `requireKey` in `internal/web/api.go`, after the key check and before the right to write, call `Take` with the key's ID; on refusal answer 429 with `Retry-After`. Pass `cfg.APIRateLimit` in `cmd/penny/main.go` (FR-030, FR-031; needs T002, T007, T018, T042)
- [ ] T045 [US6] Write `internal/web/openapi.yaml` by hand from contracts/api.md and serve it, embedded, at GET `/api/openapi.yaml` outside the key check, registered in `internal/web/server.go`. It covers every address including itself (without security), every parameter, field, answer, header (`Retry-After`, `WWW-Authenticate`) and error code, with the server `https://links.example.com`. It says that `unique_visitors` adds up the days, and warns not to print a QR code while `BASE_URL` is not the final HTTPS address (FR-033; needs T041, T043)
- [ ] T046 [P] [US6] Update `README.md` (what Penny can do now; creating a key and a first link with `curl`; the description's address and replacing the example server in it; `API_RATE_LIMIT`; a user of its own for each connected app; keys survive password changes) and `docs/deployment.md` under "CDN settings to check": never cache `/api/`, and no browser challenge in front of it (FR-035)

**Checkpoint**: All stories work together.

---

## Phase 9: Final checks

- [ ] T047 Run `go mod tidy` and check that `go.mod` only moved `github.com/goccy/go-yaml` to the direct dependencies. Check that `internal/web/routes_test.go` passes with the new routes: the pages need a session, and the pages and `/api/` are 404 on another host
- [ ] T048 [P] Have the `browser-check` subagent check the settings, new key, created key, revoke key, remove user and set-password link pages in light and dark at 360 pixels, by keyboard with visible focus, with an automated accessibility check and no console errors. Fix what it finds in `internal/web/static/` and `internal/web/templates/` (FR-037, SC-011)
- [ ] T049 Follow every step of `specs/006-rest-api/quickstart.md`, from a fresh clone and on a copy of a 005 database, including the speed checks, the search for leaked keys and link passwords, and one run of a public OpenAPI linter from Docker on `internal/web/openapi.yaml` (SC-002 to SC-010). Left to the maintainer: loading the description into an API tool (row 19) and the timed first link (row 22, SC-001)
- [ ] T050 Compare the result with FR-001 to FR-037 in `specs/006-rest-api/spec.md` and fix any gap
- [ ] T051 Run all checks under "Before merging" in `README.md` and see them pass

---

## Dependencies & Execution Order

```text
Setup -> Foundational -> US1 (MVP) -> US2 -> US3 -> US4 -> US5 -> US6 -> Final checks
```

- **US1** needs only the foundation. Every other story needs its access check and errors.
- **US2** and **US3** need only US1 and do not need each other, but both change `server.go`.
- **US4** checks every address that US1 and US3 offer. Its table then makes US5 add its two addresses.
- **US5** needs US1 for access, and US4 for the table. **US6** describes all addresses, so it comes last.
- The limit setting and `Take` are built early, as in the plan, and applied in US6 (T044).

Within a story: tests, then the service, then pages or handlers.

### Parallel opportunities

- Setup: T001 alone, then T002.
- Foundational: T006 and T007 beside T003 to T005; T008 and T010 are in separate files.
- Each story's test tasks together: T012 to T015, T021 to T023, T027 to T029, T034 and T035, T037 and T038, T042 and T043.
- US6: T046 beside T044 and T045.
- Final checks: T048 beside T047.
- Tasks that change `internal/web/server.go`, or generate `internal/db/sqlc/`, never run at the same time.

### Example: User Story 1

```text
Together: T012 keys_test.go, T013 api_test.go, T014 patch_test.go, T015 api_links_test.go
Then:     T016 -> T017 -> T018 -> T019 -> T020
```

---

## Implementation Strategy

1. **MVP**: Setup, Foundational and US1, then create a link with `curl` and open it.
2. **Control**: add US2 before anyone uses a key for real.
3. **Upkeep**: add US3, then US4.
4. **The rest**: add US5 and US6, then the final checks.

Commit after each phase, or sooner at a natural point, through the `git-flow` subagent on `feature/006-rest-api`. The feature is
finished only when T051 passes, and then merges into `dev`. Merging into `main` is left to the maintainer.
