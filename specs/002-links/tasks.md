# Tasks: Links

**Input**: Design documents from `/specs/002-links/`

**Prerequisites**: [plan.md](plan.md), [spec.md](spec.md), [research.md](research.md), [data-model.md](data-model.md),
[contracts/](contracts/), [quickstart.md](quickstart.md)

**Tests**: Required by FR-035 and constitution principle VI. Write each story's tests first and see them fail.

**Organization**: Grouped by user story, in priority order.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: can run at the same time as other [P] tasks next to it (different files, nothing unfinished needed)
- **[Story]**: the user story in spec.md that the task belongs to

---

## Phase 1: Setup

**Purpose**: The two additions the plan allows. The project itself exists since 001.

- [X] T001 [P] Make `golang.org/x/net` a direct dependency in `go.mod`, at the version already used there (0.65)
- [X] T002 [P] Add htmx 2.0.11 as `internal/web/static/htmx.min.js` and check it against the SHA-256 in research.md. Put its licence and origin in `internal/web/htmx.LICENSE`, outside `static/` so that it is not served

**Checkpoint**: `go build ./...` succeeds and all 001 tests still pass.

---

## Phase 2: Foundational

**Purpose**: The table and the rules that every story uses. No pages yet.

### Database

- [X] T003 Write `internal/db/migrations/0002_links.up.sql`, wrapped in a transaction, with the `links` table and both indexes from data-model.md. `user_id`: "References `users` without a cascade". `slug`: "Unique, deleted links included. 3 to 50 characters from `a-z`, `0-9`, `-` and `_`, enforced by a check". `destination`: "1 to 2,048 characters". `title`: "Up to 200 characters; empty when there is none". `tags`: "Up to 10; empty when there are none". `utm`: a jsonb object. Nullable `disabled_at` and `deleted_at`
- [X] T004 Add `links` to the tables that `internal/db/dbtest/dbtest.go` empties. Test in `internal/db/db_test.go` that a 001 database with a user migrates without changing the user, that the checks reject bad rows, that a slug cannot be used twice even when the first row is deleted, and that a user with links cannot be deleted (needs T003)

### Addresses

- [X] T005 [P] Test `internal/destination/destination_test.go`. **Check**: exactly 2,048 and 2,049 characters, non-Latin characters counted as characters, other schemes, no host, control characters, and Penny's own host in capitals, with a port, with a final dot and in full-width letters. **Final**: a table of at least 20 destinations with repeated parameters, parameters without a value, empty parts, existing `%` codes, spaces, non-Latin paths and domains, fragments that contain `?`, an empty UTM field that keeps the destination's own value, and no UTM fields at all, which leaves the query byte for byte the same (SC-006)
- [X] T006 Implement in `internal/destination/destination.go`, without a database: the `UTM` type with its five fields; `Check`, which returns a message for the form; and `Final`, which edits the text of the address as described in research.md under "Building the final address" and "Checking destinations" (FR-002, FR-014; needs T001, T005)

### Links core

- [X] T007 [P] Test `internal/links/slug_test.go`: random slugs have 7 characters from the 31 allowed, every allowed character turns up in a large sample, custom slugs of 2, 3, 50 and 51 characters, other characters refused, capitals lowercased, and reserved words refused in any letter case
- [X] T008 Implement random slugs from `crypto/rand` (throwing away bytes of 248 and above), slug rules and the reserved words from `contracts/http.md` in `internal/links/slug.go` (FR-003 to FR-006; needs T007)
- [X] T009 Write the queries for creating, looking up by slug and getting one link in `internal/db/queries/links.sql`, and generate `internal/db/sqlc/`. Creating uses `ON CONFLICT (slug) DO NOTHING`. Getting one link includes "not deleted, and owned by this person unless they are an admin" (FR-022; needs T003)

**Checkpoint**: All rules are tested. Nothing is visible yet.

---

## Phase 3: User Story 1 - Create a short link that works (Priority: P1) 🎯 MVP

**Goal**: A signed-in user gets a short address, and visitors arrive at its destination.

**Independent Test**: Create one link with a random slug and one with a custom slug, then open both without being signed in.

### Tests

- [X] T010 [P] [US1] Test creating and looking up in `internal/links/links_test.go`: only a destination is needed; a taken slug is refused in any letter case, also for deleted and other people's links, with the same message; of two simultaneous saves of one slug exactly one succeeds; a taken or reserved random slug leads to another try; title of 200 and 201 characters; and lookups of active, disabled, deleted and unknown slugs
- [X] T011 [P] [US1] Test redirects in `internal/web/redirect_test.go`: 302, 404 and 410 for GET and HEAD with the same headers; `/AbC` equals `/abc`; `/abc/` is a 404; extra and malformed parameters (`?x=%zz`) are ignored; `private, no-store` on every answer; no cookie; no `Referrer-Policy` on a 302; error pages without destination, title, owner or a link to `/app`; 503 when the database fails; and no slug or destination in the log
- [X] T012 [P] [US1] Test public routes in `internal/web/routes_test.go` by walking through Gin's registered routes: each first path part is reserved (FR-006), and on another host every route is a 404 except `/{slug}`, `/`, `/static` and `/healthz`. With no admin yet, an unknown short link is a 404 and not a redirect to setup
- [X] T013 [P] [US1] Test the create pages in `internal/web/links_test.go`: 303 to the link's page with its full short address, 422 beside the field with the other values kept, and sign-in required

### Implementation

- [X] T014 [US1] Implement the service in `internal/links/links.go`: the `Link` type with its worked-out status, creating with up to 10 tries for a random slug, getting one link for a person, and `Lookup` for visitors, which answers "not found" without a query when the text does not have the form of a slug. Reuse `users.ErrNotFound` and `users.FieldErrors` (FR-001, FR-005, FR-007; needs T006, T008, T009)
- [X] T015 [US1] Let public routes skip the host check, form parsing and the redirect to setup, as described under "Request flow" in plan.md, in `internal/web/middleware.go` and `internal/web/setup.go`. Recognise them by the matched route pattern. Update the 001 tests that expect a 404 on other hosts (FR-030)
- [X] T016 [US1] Add a page for visitors in `internal/web/templates/visitor.html`, a layout without the link to the dashboard in `internal/web/templates/layout.html`, and use it for unknown pages, other hosts and short links in `internal/web/render.go` (FR-032)
- [X] T017 [US1] Implement GET and HEAD `/{slug}` in `internal/web/redirect.go`, with a 3-second limit on the lookup, and register it in `internal/web/server.go` (FR-027 to FR-031, FR-034, FR-037; needs T014 to T016)
- [X] T018 [US1] Extend the form field in `internal/web/render.go` and `internal/web/templates/partials.html` for optional fields and longer text, without changing the 001 forms
- [X] T019 [US1] Implement `/app/links/new`, POST `/app/links` and a first `/app/links/{id}/edit` that shows the short address with the copy button, in `internal/web/links.go` and `internal/web/templates/link_form.html`. Add a "Create link" button to `internal/web/templates/home.html`, and connect the service in `internal/web/server.go` and `cmd/penny/main.go` (FR-008; needs T014, T018)

**Checkpoint**: Penny is a working link shortener. This is the MVP.

---

## Phase 4: User Story 2 - Find and manage my links (Priority: P1)

**Goal**: The dashboard lists a user's links, and each can be corrected, stopped or deleted.

**Independent Test**: With 60 links, search, filter, sort and page, then edit, disable, enable and delete one, visiting it after each change.

### Tests

- [X] T020 [P] [US2] Test the list in `internal/links/list_test.go`: 25 per page; a page past the end shows the last one; the four sort orders, with untitled links last by title; search in slug, title and destination in any letter case; `%` and `_` matched as typed; tag and status filters combined with search; deleted links absent; and 1,000 links answered well under a second
- [X] T021 [P] [US2] Test changes in `internal/links/change_test.go`: an edit, disabling, enabling and deleting each show in the next lookup; repeating the current state is harmless; a deleted link can be neither changed nor enabled; and the slug never changes
- [X] T022 [P] [US2] Test the pages in `internal/web/links_test.go`: the address carries every list parameter through pages; unknown values count as the default; `back` is limited to paths under `/app`; opening the confirmation page deletes nothing; a slug sent with an edit is ignored; and an htmx request after the session ended gets `HX-Redirect: /login`

### Implementation

- [X] T023 [US2] Add the queries for the list, its count, editing, disabling, enabling and deleting to `internal/db/queries/links.sql`, each with the permission condition, and generate again (FR-019, FR-021)
- [X] T024 [US2] Implement listing in `internal/links/list.go` (FR-016, FR-018, FR-019; needs T023)
- [X] T025 [US2] Implement editing, disabling, enabling and deleting in `internal/links/change.go` (FR-009, FR-010, FR-038; needs T023)
- [X] T026 [US2] Load htmx on signed-in pages only, with the four settings from research.md in a `<meta>` tag, in `internal/web/templates/layout.html`. Answer htmx requests without a session with `HX-Redirect` in `internal/web/session.go` (needs T002)
- [X] T027 [US2] Rewrite `internal/web/static/copy.js` with one listener on the document and the text to copy in the button, and move the set-password page in `internal/web/templates/user_link.html` to it
- [X] T028 [US2] Replace the start page with the list: search, tag, status and sort in an ordinary GET form that htmx improves, pages, copy buttons, status badges and the empty state, in `internal/web/links.go` and `internal/web/templates/links.html`. Remove `internal/web/home.go` and `internal/web/templates/home.html` (FR-016, FR-017, FR-020; needs T024, T026, T027)
- [X] T029 [US2] Complete the edit page and add disabling, enabling and deleting with its confirmation page in `internal/web/links.go`, `internal/web/templates/link_form.html` and `internal/web/templates/link_delete.html` (needs T025, T028)

**Checkpoint**: Stories 1 and 2 work: one person can use Penny every day.

---

## Phase 5: User Story 3 - Organise links and label campaigns (Priority: P2)

**Goal**: Tags and UTM fields, with a preview of the final address.

**Independent Test**: Create a link with tags and UTM fields to a destination with a query and a fragment, compare the preview with the address reached, then filter by tag.

### Tests

- [X] T030 [P] [US3] Test tags and UTM fields in `internal/links/tags_test.go`: "Split at commas, trimmed, lowercased; empty ones and duplicates dropped"; 10 and 11 tags; a tag of 50 and 51 characters; a UTM field of 200 and 201 characters, with letter case kept; control characters refused; and suggestions only from the owner's links that are not deleted
- [X] T031 [P] [US3] Test in `internal/web/links_test.go` that the preview equals the `Location` of the redirect for every destination in the table from T005, gives a hint for an invalid one, and saves nothing

### Implementation

- [X] T032 [US3] Implement tag and UTM input and tag suggestions in `internal/links/input.go` and `internal/links/list.go`, with their query in `internal/db/queries/links.sql`, and save them when creating and editing in `internal/links/links.go` and `internal/links/change.go` (FR-011 to FR-013)
- [X] T033 [US3] Add the tag and UTM fields to `internal/web/templates/link_form.html` and show tags in `internal/web/templates/links.html`, each leading to the list filtered by it (needs T032)
- [X] T034 [US3] Add POST `/app/links/preview` in `internal/web/links.go`, requested by htmx 300 ms after the last change and also filled in when the form opens (FR-015; needs T033)
- [X] T035 [P] [US3] Suggest tags in `internal/web/static/tags.js` with a `datalist`, keeping the tags already typed in front (FR-012; needs T033)

**Checkpoint**: Penny is ready for marketing campaigns.

---

## Phase 6: User Story 4 - Keep users apart and let admins oversee (Priority: P2)

**Goal**: Users see only their own links, and admins can manage everyone's.

**Independent Test**: With an admin and two users who have links, open and change one user's link as the other, then as the admin, and check the audit log.

### Tests

- [X] T036 [P] [US4] Test permissions in `internal/links/access_test.go`: every read and change of someone else's link gives a user `ErrNotFound` and changes nothing; a user asking for all links or another owner's gets only their own; an admin can do everything and the owner stays the same; the owner can enable a link an admin disabled; and an audit entry is written only for other people's links, with the ID and slug but no destination, and none when the state does not change
- [X] T037 [P] [US4] Test in `internal/web/links_test.go` that every link route answers a user exactly as for an unknown ID, that `owner` is ignored for users, and that the owner filter works together with search and pages

### Implementation

- [X] T038 [US4] Add the owner filter for admins to `internal/links/list.go` (FR-022, FR-023)
- [X] T039 [US4] Write `link_edited`, `link_disabled`, `link_enabled` and `link_deleted` in the same transaction as the change in `internal/links/change.go` (FR-024)
- [X] T040 [US4] Add the "My links / All links" switch, the owner filter and the owner column in `internal/web/links.go` and `internal/web/templates/links.html`, and suggest the owner's tags, not the admin's, in the edit form (needs T038)

**Checkpoint**: A team can share one Penny.

---

## Phase 7: User Story 5 - Keep links alive when people leave (Priority: P2)

**Goal**: Deactivating or removing someone never breaks a link.

**Independent Test**: Deactivate and then remove a user with active, disabled and deleted links, opening the links after each step.

Until this phase is done, the database refuses to remove a user who has links, so do not deploy before it.

### Tests

- [X] T041 [P] [US5] Test in `internal/users/access_test.go`: links work after deactivation; removal moves all of them, deleted ones included, with every other field unchanged; a refused removal moves nothing; a deleted link's slug stays taken; and a link created during the removal either moves too or is not created
- [X] T042 [P] [US5] Test in `internal/web/access_test.go` that the removal page counts the links that are not deleted

### Implementation

- [X] T043 [US5] Move the links to the acting admin inside the transaction of `RemoveUser` in `internal/users/access.go`, with its query in `internal/db/queries/links.sql`. When creating a link fails because its owner is gone, return `ErrNotFound` in `internal/links/links.go` (FR-025, FR-026)
- [X] T044 [US5] Say how many links will move in `internal/web/access.go` and `internal/web/templates/user_remove.html`, with the count from `internal/links/list.go` (needs T043)

**Checkpoint**: Every way to withdraw access keeps links working.

---

## Phase 8: User Story 6 - Choose what the bare domain does (Priority: P3)

**Goal**: The operator decides where `/` leads.

**Independent Test**: Open the bare domain with and without the setting.

- [X] T045 [P] [US6] Test `ROOT_REDIRECT_URL` in `internal/config/config_test.go` (empty, valid, wrong scheme, Penny's own host, reported together with other problems) and `/` in `internal/web/redirect_test.go` (both results, GET and HEAD, on another host, not stored, no `Referrer-Policy` when leaving Penny)
- [X] T046 [US6] Read the setting in `internal/config/config.go` with `destination.Check`, use it for `/` in `internal/web/redirect.go`, otherwise go to `/app` on the `BASE_URL` host, and pass it on in `internal/web/server.go` and `cmd/penny/main.go` (FR-033)
- [X] T047 [US6] Add `ROOT_REDIRECT_URL` to `compose.yaml` and `.env.example` (needs T046)

**Checkpoint**: All stories work.

---

## Phase 9: Final checks

- [X] T048 [P] Update `README.md` (what Penny can do now, everyday use of links) and `docs/deployment.md` (short links answer on every host, keeping an old domain, `ROOT_REDIRECT_URL`)
- [X] T049 Have the `browser-check` subagent check every new page in light and dark at 360 pixels, by keyboard, with an automated accessibility check and no console errors. Fix what it finds in `internal/web/static/app.css` and `internal/web/templates/` (FR-036, SC-009)
- [X] T050 Follow every step of `specs/002-links/quickstart.md`, from a fresh clone and on a copy of a 001 database, including the speed check and the search for leaks (SC-001 to SC-008)
- [X] T051 Compare the result with FR-001 to FR-038 in `specs/002-links/spec.md` and fix any gap
- [X] T052 Run all checks under "Before merging" in `README.md` and see them pass

---

## Dependencies & Execution Order

```text
Setup -> Foundational -> US1 (MVP) -> US2 -> US3 -> Final checks
                          |            |
                          |            +-> US4
                          +-> US5, US6
```

- **US1** needs only the foundation.
- **US2** needs links to exist, and extends the page from T019.
- **US3** adds fields to the form and list from US2.
- **US4** extends the list and changes from US2. It does not need US3, except for the owner's tag suggestions in T040.
- **US5** and **US6** need only US1. US5 must be done before anything is deployed.

Within a story: tests, then queries, then the service, then pages.

### Parallel opportunities

- Setup: T001 and T002 together.
- Foundational: T005 and T007 beside T003; the three parts touch separate files.
- Each story's test tasks can be written together.
- After US1: US5 and US6 can run beside US2. US3 and US4 both change `links.go`, `links.html` and `change.go`, so do them one after the other.

### Example: User Story 1

```text
Together: T010 links_test.go, T011 redirect_test.go, T012 routes_test.go, T013 links_test.go in web
Then:     T014, T015, T016 -> T017, and T018 -> T019
```

---

## Implementation Strategy

1. **MVP**: Setup, Foundational and US1, then stop and open a few short links by hand.
2. **Everyday use**: add US2.
3. **Marketing**: add US3.
4. **Team**: add US4 and US5.
5. **Finish**: US6 and the final checks.

Commit after each phase, or sooner at a natural point, through the `git-flow` subagent on `feature/002-links`. Merge only when T052
passes, because a merge to `main` starts a deployment.
