# Tasks: QR codes, expiry and link passwords

**Input**: Design documents from `/specs/003-qr-expiry-password/`

**Prerequisites**: [plan.md](plan.md), [spec.md](spec.md), [research.md](research.md), [data-model.md](data-model.md),
[contracts/](contracts/), [quickstart.md](quickstart.md)

**Tests**: Required by FR-026 and constitution principle VI. Write each story's tests first and see them fail.

**Organization**: Grouped by user story, in priority order.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: can run at the same time as other [P] tasks next to it (different files, nothing unfinished needed)
- **[Story]**: the user story in spec.md that the task belongs to

---

## Phase 1: Setup

**Purpose**: The dependency and the time zone data that the plan allows.

- [X] T001 [P] Add `github.com/boombuler/barcode` v1.2.0 and `github.com/makiuchi-d/gozxing` v0.1.1 to `go.mod` and `go.sum`. gozxing may be imported only from `_test.go` files, so that it is not built into the binary
- [X] T002 [P] Import `time/tzdata` in `cmd/penny/main.go`, with a comment that the Alpine image has no zone data

**Checkpoint**: `go build ./...` succeeds and all 002 tests still pass.

---

## Phase 2: Foundational

**Purpose**: Shared code, columns, the setting and the link fields that every story uses. No pages yet.

### Shared code moves

- [X] T003 Move the argon2id hasher from `internal/users/password.go` to `internal/password/password.go`, with its tests from `internal/users/password_test.go` to `internal/password/password_test.go`. Export `Hasher`, `NewHasher(slots int)`, `Hash`, `Verify` and the dummy hash for missing accounts; keep the parameters of 001 and the wait for a free slot. The password rules (10 to 128 characters, common passwords) stay in `internal/users/password.go`. `internal/users/service.go` creates its hasher with 4 slots, as now. No change in behaviour: every 001 test passes unchanged
- [X] T004 Move the limiter from `internal/users/limiter.go` to `internal/attempts/attempts.go`, with its tests to `internal/attempts/attempts_test.go`. Make it general: `New(window, now)`, and `Reserve` taking rules of a key and a limit. Keep reserving before the check, `Failed` returning newly reached limits, `Succeeded` clearing the failures of chosen keys only, `Cancelled`, sweeping, and the IPv6 /64 block (exported as `AddressBlock`). Move `TooManyAttempts` there and use it in `internal/users/signin.go`, `internal/web/login.go` and `internal/web/settings.go`. Sign-in keeps "5 per email and address, 20 per address in 15 minutes", and its tests pass unchanged (needs T003, which also edits `internal/users/service.go`)

### Database

- [X] T005 Write `internal/db/migrations/0003_expiry_password.up.sql`, wrapped in a transaction, adding to `links`: `expires_at` timestamptz, nullable, "Whole minutes" (check that it equals `date_trunc('minute', expires_at)`); `fallback_url` text not null default `''`, "Up to 2,048 characters; empty when there is none"; `password_hash` text, nullable, "argon2id in the format of 001; null when there is no password". No new index
- [X] T006 Test in `internal/db/db_test.go` that a 002 database with links migrates, that existing links get no expiry, an empty fallback address and no password, and that the checks reject a fallback address of 2,049 characters and an expiry with seconds (needs T005)
- [X] T007 Extend `internal/db/queries/links.sql` and generate `internal/db/sqlc/` with the command in `README.md`: `CreateLink` and `UpdateLink` take `expires_at` and `fallback_url`; `SetLinkPassword` sets or clears `password_hash` (after `LockLink`, like the other changes); `ListLinks` and `CountLinks` take `@now` and accept the status `expired`, where expired means "`expires_at` is set and not after now" and not disabled, and `active` excludes expired links (needs T005)

### Setting

- [X] T008 [P] Test `TIMEZONE` in `internal/config/config_test.go`: empty gives UTC, `Europe/Berlin` is accepted, `Local` and an unknown name are refused and listed with other problems
- [X] T009 Read `TIMEZONE` into a `*time.Location` in `internal/config/config.go`, refusing `Local` (contracts/settings.md). Pass it from `cmd/penny/main.go` to `links.NewService` and to `web.Options`, and add it to `compose.yaml` and `.env.example` with an example of `Europe/Berlin` (needs T008)

### Link fields

- [X] T010 [P] Test in `internal/links/links_test.go` the worked-out status from the "Status" table in data-model.md, at a fixed time: active, disabled, expired at exactly the expiry minute and not one minute before, and disabled taking precedence over expired
- [X] T011 Add `ExpiresAt`, `FallbackURL` and `HasPassword` to `Link` in `internal/links/links.go`, filled in `fromRow`, and `Status(now)` with the constants `active`, `disabled` and `expired`. The password hash is never copied into `Link`. Give `Service` the time zone and the current time (`now`) (needs T007, T009, T010)

**Checkpoint**: The columns exist and every 002 test still passes. Nothing new is visible yet.

---

## Phase 3: User Story 1 - Put a link on paper (Priority: P1) 🎯 MVP

**Goal**: Each link has a page with its QR code, in PNG and SVG, and saving a link ends there.

**Independent Test**: Download one link's code in every format and size, and read each with a phone and with a second QR reader. Then
change the destination and scan the first download again.

### Tests

- [ ] T012 [P] [US1] Test `internal/qrcode/qrcode_test.go`: the content is exactly `BASE_URL` + `/` + slug + `?src=qr`; for a 3-character slug and a 50-character slug, on a short host and on a 200-character host, every PNG size (256, 512, 1,024) is exactly that many pixels, has two colours, a margin of at least 4 modules and decodes with gozxing to exactly the content at error correction level M; the SVG has the same module grid as the PNG and a white background; any other size is refused
- [ ] T013 [P] [US1] Test the print warning in `internal/qrcode/warning_test.go` with every case from research.md "The print warning": `http`, `localhost`, `x.localhost`, a name without a dot, `.local`, `.internal`, `.lan`, `.home.arpa`, `127.0.0.1`, `10.1.2.3`, `192.168.1.1`, `169.254.1.1`, `100.64.0.1`, `[::1]`, `[fd00::1]`; and no warning for `https://links.example.com` or a public IP over HTTPS
- [ ] T014 [P] [US1] Test the link page and QR codes in `internal/web/links_test.go`: the owner and an admin see the page; another user, a deleted link and an unknown ID get the 404 of 002 for the page and for `/qr`; `format` and `size` from contracts/http.md, with other values a 404; `image/png` and `image/svg+xml`; `download=1` with file names `summer-sale-qr-512.png` and `summer-sale-qr.svg`; `private, no-store`; the warning appears with an `http` `BASE_URL`; the image has alternative text naming the address. Update the 002 tests: creating and saving answer 303 to `/app/links/{id}?done=created` and `?done=saved`; disabling and enabling accept `back=/app/links/{id}`; the delete page's "Cancel" leads to the link page

### Implementation

- [ ] T015 [P] [US1] Implement `internal/qrcode/qrcode.go`: `Content(base *url.URL, slug string)`, and a code made with `qr.Encode(content, qr.M, qr.Auto)` that writes PNG at 256, 512 or 1,024 pixels (whole pixels per module, at most what leaves a 4-module margin, centred, two-colour palette, `image/png`) and SVG (`viewBox` of modules plus margin, white rectangle, one black `path` of horizontal runs, `shape-rendering="crispEdges"`), as in research.md "Drawing the images" (FR-002, FR-003; needs T001, T012)
- [ ] T016 [P] [US1] Implement `PrintWarning(base *url.URL) string` in `internal/qrcode/warning.go`, returning a sentence that says why, or "" (FR-004; needs T013)
- [ ] T017 [US1] Add GET `/app/links/:id/qr` in `internal/web/qr.go`, using `pathLink` for permissions, and register it in `internal/web/server.go` (FR-005; needs T015)
- [ ] T018 [US1] Add GET `/app/links/:id` in `internal/web/links.go` with `internal/web/templates/link.html`: the short address with the copy button, status, tags, final address, owner (for an admin viewing someone else's link), the QR code as an `<img>` of the SVG at 256 CSS pixels, download links for PNG 256, 512, 1,024 and SVG, the print warning, and Edit, Disable or Enable (with `back` set to this page) and Delete. In `internal/web/templates/links.html`, make each row's title or short address lead to this page (FR-001; needs T016, T017)
- [ ] T019 [US1] Land on the link page after creating and saving, in `internal/web/links.go`. Remove the short-address card and the "Stop this link" card from `internal/web/templates/link_form.html`, and add "Back to link" when editing. Point "Cancel" in `internal/web/templates/link_delete.html` to the link page (FR-028; needs T018)

**Checkpoint**: Codes can be printed for any link. This is the MVP of 003.

---

## Phase 4: User Story 2 - End a link on time (Priority: P2)

**Goal**: Links can expire at a time in the instance time zone, and then send visitors to a fallback address or a 410 page.

**Independent Test**: Create one link with a fallback address and one without, both expiring soon. Open them before and after that
moment, then move the expiry later and open them again.

### Tests

- [ ] T020 [P] [US2] Test `internal/links/expiry_test.go`: reading `YYYY-MM-DDTHH:MM` in UTC and `Europe/Berlin`; empty means none; malformed text and seconds refused; the skipped time `2027-03-28T02:30` in `Europe/Berlin` refused; the repeated time `2027-10-31T02:30` gives the earlier moment; a 30-minute change in `Australia/Lord_Howe`; showing a moment as "3 Jan 2027, 18:00" with the zone name
- [ ] T021 [P] [US2] Test expiry and fallback in `internal/links/links_test.go` and `internal/links/change_test.go`, with a fixed `now`: a new expiry must be in the future, and "now" itself is refused; an unchanged expiry text keeps the stored moment even when it has passed or the zone has changed since; changing only the title of an expired link works; removing the expiry makes the link active; the fallback address follows every destination rule, with problems under `fallback_url`; a fallback address without an expiry is saved and has no effect; `Follow` on an expired link returns the fallback address through `destination.Final` without UTM fields, or `ErrExpired` without one
- [ ] T022 [P] [US2] Test the list in `internal/links/list_test.go`: the `expired` filter, `active` without expired links, a link both disabled and expired only under `disabled`, and unknown values still the default
- [ ] T023 [P] [US2] Test in `internal/web/redirect_test.go` and `internal/web/links_test.go`: 302 to the fallback address and 410 without one, for GET and HEAD, with `private, no-store` and no `Referrer-Policy` on the 302; the form shows the zone name beside `expires_at` and keeps both fields on a 422; the note "has no effect until an expiry is set" on the form and the link page; the list shows the expiry in the zone, the "Expired" badge and the creation date in the zone

### Implementation

- [ ] T024 [US2] Implement reading and showing expiry times in `internal/links/expiry.go`, with the rules in research.md "Entering an expiry": a skipped time is refused, a repeated time means the earlier moment (FR-006, FR-007; needs T011, T020)
- [ ] T025 [US2] Add `Expires` and `Fallback` to `Input` in `internal/links/input.go`. In `internal/links/links.go`, refuse a past expiry when creating, and return `ErrExpired` or the fallback address from `Follow`, after the disabled check (FR-019 step 3). In `internal/links/change.go`, compare the typed expiry with the stored one inside the transaction of `Edit`, as in data-model.md, and save both fields. Keep `Preview` limited to the destination and UTM fields (FR-009, FR-010, FR-023; needs T024)
- [ ] T026 [US2] Accept `expired` in `Filter.Clean` and pass the current time to the queries in `internal/links/list.go` (FR-011; needs T025)
- [ ] T027 [US2] Answer an expired link in `internal/web/redirect.go`, with 302 to the fallback address through `sendAway`, or the 410 page (needs T025)
- [ ] T028 [US2] Add `expires_at` (`datetime-local`, `step="60"`, the zone name in the label) and `fallback_url` to `internal/web/templates/link_form.html` and `linkInput` in `internal/web/links.go`. Show the expiry, the fallback address and the note in `internal/web/templates/link.html`. Show the expiry and the "Expired" badge in `internal/web/templates/links.html` and in `link-status` in `internal/web/templates/partials.html`, add "Expired" to the status filter, and show creation dates in the zone with a template function in `internal/web/render.go` (FR-007, FR-011; needs T026)

**Checkpoint**: Campaign links end on time.

---

## Phase 5: User Story 3 - Share a link with a password (Priority: P2)

**Goal**: A link can be protected by a password, which visitors enter once a day.

**Independent Test**: Protect a link, open it in a browser that is not signed in, enter a wrong and then the right password, and open it
again. Then change the password and open it once more.

### Tests

- [ ] T029 [P] [US3] Test the password rules in `internal/links/change_test.go`: 3, 4, 128 and 129 characters counted as characters; spaces and letter case kept; control characters refused; empty keeps the current password; `remove_password` removes it; both together refused; a link created without one has none; `Link` never carries the hash
- [ ] T030 [P] [US3] Test `internal/links/unlock_test.go`, with a fixed `now`: a proof is valid for its link for 24 hours and not a second later; a proof for another slug, an altered one, a malformed one, and one made before the password changed or was removed are all refused; the right password returns the destination and a proof; wrong and empty passwords are refused, and an empty one does not count; after 5 wrong tries for one link from one address in 10 minutes, the 6th is refused even when right, and passes again after the window; another address and another link are unaffected; 10 guesses sent at once lead to at most 5 password checks (count calls to the hasher); a database error counts no try
- [ ] T031 [P] [US3] Test the visitor side in `internal/web/redirect_test.go`: GET and HEAD of a protected link give 200, the same headers, `private, no-store`, no cookie, and a page without the title, destination, owner or a link to `/app`, whose content policy has `form-action 'self' http: https:`; the form has no `action`; POST with the right password gives 303 to the destination without `Referrer-Policy`, and the cookie from data-model.md "Unlock proof" (`__Host-` prefix only with an HTTPS `BASE_URL`, `Path=/`, `HttpOnly`, `SameSite=Lax`, `Max-Age=86400`, `Secure` with HTTPS); a later GET with it gives 302, also on `/AbC`; wrong and empty give 422, the limit 429 with `Retry-After`; a POST from another site is a 403; a POST on another host works; a malformed query still works; a POST to an unknown slug is a 404, and to a link without a password a 303; neither the password nor the slug appears in the log
- [ ] T032 [P] [US3] Test the dashboard side in `internal/web/links_test.go`: the password field is empty when the form opens and after a 422, which says to enter it again if one was typed; `remove_password` is offered only when editing a link that has a password; the link page and the list show that a password is set

### Implementation

- [ ] T033 [US3] Add `Password` and `RemovePassword` to `Input` in `internal/links/input.go` with the rules from data-model.md "Input rules". Give `Service` its own `password.Hasher` with 2 slots. Hash a new password before the transaction, and save, replace or remove it with `SetLinkPassword` in `internal/links/links.go` and `internal/links/change.go` (FR-012 to FR-014, FR-016; needs T003, T011)
- [ ] T034 [US3] Implement `internal/links/unlock.go`: the proof from research.md "Unlock proof" (HMAC-SHA256 with the stored hash as key, over the slug and the expiry); `Follow` taking the visitor's proof and returning `ErrLocked` at FR-019 step 4; and `Unlock(ctx, slug, password, from)`, which runs steps 1 to 3 like `Follow`, then the limit with the key "link ID and address block", 5 in 10 minutes, through `internal/attempts`, then the password check (FR-015, FR-017, FR-020; needs T004, T033)
- [ ] T035 [US3] Add `internal/web/templates/link_password.html` on the visitor layout. In `internal/web/redirect.go`, show it for `ErrLocked`, read the unlock cookie by the name from data-model.md, handle POST `/{slug}` (reading `password` with `PostFormValue`, so a malformed query is ignored), set the cookie, and send `form-action 'self' http: https:` on this page only, in `internal/web/middleware.go`. Register POST on the slug route in `internal/web/server.go`; it stays public and keeps the cross-origin check (FR-018, FR-021, FR-022; needs T034)
- [ ] T036 [US3] Add the `password` text field (`autocomplete="off"`, never filled in) and, when editing a protected link, the `remove_password` checkbox to `internal/web/templates/link_form.html` and `linkInput` in `internal/web/links.go`. Show "Password" on the link page and in the list in `internal/web/templates/link.html` and `internal/web/templates/links.html` (FR-014; needs T033)

**Checkpoint**: Links can be shared with only the people who have the password.

---

## Phase 6: User Story 4 - Combine them without surprises (Priority: P3)

**Goal**: Every combination of states, and every change of owner, gives the result in FR-019.

**Independent Test**: Go through every combination of disabled, expired, fallback address and password, and compare the result with
FR-019. Then remove a user who owns such links and repeat.

### Tests

- [ ] T037 [P] [US4] Test in `internal/links/links_test.go` a table of every combination of deleted, disabled, expired, fallback address, password and a valid proof, for `Follow` and for `Unlock` with the right password, against FR-019 (SC-005). Add the cases of a link that is disabled, deleted or expires between showing the password page and submitting the right password
- [ ] T038 [P] [US4] Test in `internal/users/access_test.go` that removing a user moves expiry, fallback address and password hash unchanged, and that a proof made before the removal and the same password both still work
- [ ] T039 [P] [US4] Test in `internal/links/access_test.go` that an admin's change of another person's expiry, fallback address or password writes one `link_edited` entry whose target is the ID and slug, without the fallback address or password, and that a user changing these fields on someone else's link gets `ErrNotFound` and changes nothing

### Implementation

- [ ] T040 [US4] Make T037 to T039 pass in `internal/links/links.go`, `internal/links/unlock.go` and `internal/links/change.go`. Nothing new is expected beyond fixing the order of checks; removal needs no change, since the columns are on the row that moves (FR-019, FR-024, FR-025)

**Checkpoint**: All stories work together.

---

## Phase 7: Final checks

- [ ] T041 Extend `internal/web/routes_test.go` to every method: the first part of every route is reserved, and on another host every route is a 404 except GET, HEAD and POST `/{slug}`, `/`, `/static` and `/healthz`
- [ ] T042 [P] Update `README.md` (what Penny can do now; everyday use of QR codes, expiry, passwords and `TIMEZONE`; settle the domain before printing) and `docs/deployment.md` (`TIMEZONE`; a printed code depends on the domain for good)
- [ ] T043 Have the `browser-check` subagent check the link page, the changed form, the list and the password page in light and dark at 360 pixels, by keyboard, with an automated accessibility check and no console errors, including arriving at the destination after the right password without a content policy error. Fix what it finds in `internal/web/static/app.css` and `internal/web/templates/` (FR-027, SC-010)
- [ ] T044 Follow every step of `specs/003-qr-expiry-password/quickstart.md`, from a fresh clone and on a copy of a 002 database, including scanning with a phone, the speed check while passwords are tried and the search for leaks (SC-001 to SC-009)
- [ ] T045 Compare the result with FR-001 to FR-028 in `specs/003-qr-expiry-password/spec.md` and fix any gap
- [ ] T046 Run all checks under "Before merging" in `README.md` and see them pass

---

## Dependencies & Execution Order

```text
Setup -> Foundational -> US1 (MVP) -> US2 -> US3 -> US4 -> Final checks
```

- **US1** needs only the foundation.
- **US2** and **US3** both need the foundation, and add their details to the link page from US1 (T018). They change the same files
  (`input.go`, `change.go`, `redirect.go`, `link_form.html`), so do them one after the other.
- **US4** checks the result of US2 and US3 together.

Within a story: tests, then the service, then pages.

### Parallel opportunities

- Setup: T001 and T002 together.
- Foundational: T008 and T010 beside T003 to T007. T003 and T004 one after the other, since both change `internal/users/service.go`.
- Each story's test tasks can be written together.
- US1: T015 and T016 together, in separate files of `internal/qrcode`.
- US4: the three test tasks together.

### Example: User Story 1

```text
Together: T012 qrcode_test.go, T013 warning_test.go, T014 links_test.go in web
Together: T015 qrcode.go, T016 warning.go
Then:     T017 -> T018 -> T019
```

---

## Implementation Strategy

1. **MVP**: Setup, Foundational and US1, then scan a few codes with a phone.
2. **Campaigns that end**: add US2.
3. **Private links**: add US3.
4. **Together**: US4 and the final checks.

Commit after each phase, or sooner at a natural point, through the `git-flow` subagent on `feature/003-qr-expiry-password`. Merge
only when T046 passes, because a merge to `main` starts a deployment.
