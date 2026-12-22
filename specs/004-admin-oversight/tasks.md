# Tasks: Admin oversight of links

**Input**: Design documents from `/specs/004-admin-oversight/`

**Prerequisites**: [plan.md](plan.md), [spec.md](spec.md), [research.md](research.md), [data-model.md](data-model.md),
[contracts/](contracts/), [quickstart.md](quickstart.md)

**Tests**: Required by FR-011 and constitution principle VI. Write each story's tests first and see them fail.

**Organization**: Grouped by user story. Both P1 stories come first; US2 goes before US1, because it is the change that was
asked for and US1's pages build on its "may change" flags.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: can run at the same time as other [P] tasks next to it (different files, nothing unfinished needed)
- **[Story]**: the user story in spec.md that the task belongs to

---

## Phase 1: Setup

**Purpose**: Start from 003, merged (research.md R8).

- [ ] T001 Have the `git-flow` subagent create `feature/004-admin-oversight` from `dev` once 003 is merged there, and commit `docs/prd.md` and `specs/004-admin-oversight/` as the first commit. Check with `git log dev` that the 003 commits are on `dev` first
- [ ] T002 Run the full test suite and `golangci-lint` on the new branch and see them pass before changing anything

**Checkpoint**: the 003 code, all tests passing, on the 004 branch.

---

## Phase 2: Foundational

**Purpose**: The hold columns and the "who may do what" rules that both P1 stories use.

**⚠️ CRITICAL**: No story work starts before this phase is done.

- [ ] T003 [P] Test the migration in `internal/db/db_test.go`: existing links get `held_at` null, `held_by` null and `held_reason` empty; `held_at` without `disabled_at` is refused; `held_by` or a non-empty `held_reason` without `held_at` is refused; a reason of 201 characters is refused and of 200 accepted; deleting the user in `held_by` sets it to null and keeps `held_at`
- [ ] T004 Write `internal/db/migrations/0004_link_holds.up.sql` exactly as in data-model.md: `held_at timestamptz`, `held_by bigint REFERENCES users (id) ON DELETE SET NULL`, `held_reason text NOT NULL DEFAULT '' CHECK (char_length(held_reason) <= 200)`, and the constraints `links_held_only_when_off CHECK (held_at IS NULL OR disabled_at IS NOT NULL)` and `links_hold_details_only_when_held CHECK (held_at IS NOT NULL OR (held_by IS NULL AND held_reason = ''))`, inside `BEGIN; … COMMIT;` like 0003
- [ ] T005 Change `internal/db/queries/links.sql`: `GetLink` returns `held_at`, `held_reason` and the holder's name as `holder_name` through `LEFT JOIN users h ON h.id = l.held_by`; `ListLinks` returns `held_at`; new `HoldLink :exec` sets `held_at = @held_at`, `held_by = @held_by`, `held_reason = @held_reason` and `disabled_at = COALESCE(disabled_at, @held_at)`; `SetLinkDisabled` also sets `held_at = NULL, held_by = NULL, held_reason = ''`. Regenerate with sqlc 1.31.1 and check `sqlc diff` is clean
- [ ] T006 In `internal/links/links.go`, add `HeldAt *time.Time`, `HeldBy string` (empty when the holder was removed) and `HeldReason string` to `Link`, filled in `fromRow` and from the list rows; add `ErrOwnerOnly` ("only the owner can change this link") and `ErrHeld` ("an admin switched this link off"); add `Link.MayChange(actor users.User) bool` (the actor owns it) and `Link.MayEnable(actor users.User) bool` (not held, or the actor is an admin)
- [ ] T007 [P] Test `MayChange` and `MayEnable` in `internal/links/links_test.go` with a table: owner, owner who is admin, admin, other user; held and not held

**Checkpoint**: migration and queries in place; all earlier tests still pass.

---

## Phase 3: User Story 2 - Owners keep control of their links (Priority: P1) 🎯 MVP

**Goal**: An admin cannot edit, change the password of or delete someone else's link, and is told why (FR-004 to FR-009).

**Independent Test**: As an admin, open another user's link: no Edit or Delete. Open its edit and delete addresses and post both
forms directly: 403 each time, the link and the audit log unchanged.

### Tests

- [ ] T008 [P] [US2] In `internal/links/access_test.go`, rewrite the edit and delete parts of `TestAdminsManageEveryLink` and add `TestAdminsCannotChangeOtherPeoplesLinks`: for an admin on Ali's link, `Edit` with valid input, with invalid input (still `ErrOwnerOnly`, not field errors), with `Password` and with `RemovePassword`, and `Delete`, all give `ErrOwnerOnly`; the row is unchanged and no audit entry is written. The same for another admin's link. The admin's own link can be edited and deleted. A user on someone else's link still gets `users.ErrNotFound`. Change `TestOtherPeoplesExpiryAndPassword` so the admin's change is refused with `ErrOwnerOnly` and changes nothing
- [ ] T009 [P] [US2] In `internal/links/passwords_test.go`, change the "remove" step of `TestChangeLinkPassword` so that the owner removes the password, and add that the admin gets `ErrOwnerOnly`
- [ ] T010 [P] [US2] In `internal/web/links_test.go`, change `TestAdminSeesEveryLink`: the admin's view of someone else's link page has no `/edit` or `/delete` link and says "Only Someone can change this link"; in "All links", rows of other people's links have no Edit link and the admin's own rows do; `GET /edit` and `GET /delete` give 403 with that sentence and a link back to the link page; `POST` save and `POST /delete` give 403, nothing changes, and no `link_edited` or `link_deleted` entry is written. `TestOtherPeoplesLinksLookUnknown` stays as it is for users. Add that the admin's own link pages are unchanged

### Implementation

- [ ] T011 [US2] In `internal/links/change.go`, make `Edit` load the link with `Get` and return `ErrOwnerOnly` if `!MayChange(actor)` before reading the form; give `change` an `ownerOnly bool` that, under the row lock, returns `ErrOwnerOnly` when `row.UserID != actor.ID`; use it for `Edit` and `Delete` (FR-004, FR-005, FR-007; research.md R3)
- [ ] T012 [US2] Add `internal/web/templates/link_refused.html` on the dashboard layout: a heading "You cannot do this", one sentence, and a link back to `/app/links/{id}`. In `internal/web/links.go`, add `refused(c, link, text)` answering 403, use it in `editLinkForm` and `deleteLinkForm` when `!link.MayChange(actor)`, and map `ErrOwnerOnly` from `editLink` and `deleteLink` (in `finishLink`) to it with "Only {owner} can change this link. You can switch it off or on." (contracts/http.md "Refusals")
- [ ] T013 [US2] In `internal/web/templates/link.html`, show Edit and Delete only when `.Data.Own` is true, where `Own` comes from `MayChange`; replace "The link belongs to …" with "Only {owner} can change this link." for an admin on someone else's link. In `internal/web/templates/links.html`, show the row's Edit link only when the signed-in person owns the link (FR-006)

**Checkpoint**: US2 tests pass; admins can no longer change or delete other people's links in any way.

---

## Phase 4: User Story 1 - Stop a problem link (Priority: P1)

**Goal**: An admin's stop on someone else's link is a hold: only an admin switches it on, and the owner sees who, when and
why (FR-001 to FR-003, FR-013 to FR-016).

**Independent Test**: As an admin, disable a user's link from its page with a reason. As the owner, see the notice and the
reason, find no Enable, and get 403 when posting it. As another admin, enable it: it redirects again and the reason is gone.

### Tests

- [ ] T014 [P] [US1] New `internal/links/holds_test.go`: an admin's `Disable` of Ali's link with a reason sets `HeldAt`, `HeldBy` (the admin's name) and `HeldReason`, and writes `link_disabled` without the reason; Ali's `Enable` gives `ErrHeld` and the link stays off; Ali's `Edit` and `Delete` still work on it; another admin's `Enable` clears all three; reason rules: trimmed, 200 characters accepted, 201 refused with a problem on `reason`, a control character refused; the owner's own `Disable` ignores a reason and sets no hold; a link Ali switched off and an admin then disables becomes held with `disabled_at` kept and an audit entry written; a second admin's `Disable` of a held link changes nothing, reason and holder included; an owner who is an admin can enable their link held by another admin; a held link that has also expired lists as disabled
- [ ] T015 [P] [US1] New `internal/web/holds_test.go`: the admin's view of someone else's link page has a `reason` field with `maxlength="200"` and the hint "Shown to Someone."; the admin's own link page has none; posting `/disable` with a reason gives 303; the owner's link page then shows "Bita switched this link off on" with the time in the instance time zone and the reason, escaped (`&lt;b&gt;` for `<b>`), and no Enable button; the owner's list shows "Off by admin" and no Enable action; the owner's `POST /enable` gives 403 with "Ask an admin to switch it on" and the link stays off; a reason of 201 characters gives 422 on the link page with the problem under the field and changes nothing; the admin's one-click Disable from the list holds the link without a reason; admins keep Enable on held rows

### Implementation

- [ ] T016 [US1] In `internal/links/input.go`, add `cleanReason(text string) (string, string)` per data-model.md "Input rules": "Optional. Trimmed. At most 200 characters. No control characters, as for titles", with the problems "Use at most 200 characters." and the title rule's message
- [ ] T017 [US1] In `internal/links/change.go`, change `Disable(ctx, actor, id, reason string)`: for an admin on someone else's link, check the reason (returning `users.FieldErrors{"reason": …}`), do nothing if the link is already held, and otherwise call `HoldLink` with `s.now()`, the admin's ID and the reason, as event `link_disabled`; for the owner, behave as before. Make `Enable` return `ErrHeld` when the link is held and the actor is not an admin. Update every caller (research.md R4)
- [ ] T018 [US1] In `internal/web/links.go`, pass `PostFormValue("reason")` to `Disable`; on a reason problem, render the link page again with 422 and the problem; map `ErrHeld` to the refusal page with "{admin} switched this link off on {time}. Ask an admin to switch it on." or, without a holder, "An admin switched this link off on {time}. …"; give `linkPageData` `MayEnable` and whether to offer the reason field (admin and not owner)
- [ ] T019 [US1] In `internal/web/templates/link.html`, add the optional `reason` field (label "Reason (optional)", `maxlength="200"`, hint "Shown to {owner}.") to the Disable form when offered; show the held notice with the holder, time and reason on its own line; hide Enable when `!MayEnable`. In `internal/web/templates/links.html`, add the badge "Off by admin" for held links and hide the row's Enable when the link is held and the signed-in person is not an admin (contracts/http.md "Link page" and "List")

**Checkpoint**: US1 and US2 tests pass together.

---

## Phase 5: User Story 3 - Links that become the admin's own (Priority: P2)

**Goal**: Removal hands links, holds included, to the removing admin; removing a holding admin keeps the hold (FR-010).

**Independent Test**: Remove a user with a held link; as the removing admin, edit, delete and enable it.

### Tests

- [ ] T020 [P] [US3] In `internal/links/holds_test.go`, add: after moving a held link to an admin (`UPDATE links SET user_id`, as removal does), that admin's `MayChange` is true and `Edit`, `Enable` and `Delete` succeed; after deleting the admin in `held_by`, the link stays held, `HeldBy` is empty, and the owner still gets `ErrHeld`
- [ ] T021 [P] [US3] In `internal/users/access_test.go`, extend `TestLinksOutliveTheirOwner` so one link is held, and check that removal keeps `held_at`, `held_by` and `held_reason` unchanged on the moved row. In `internal/web/holds_test.go`, check that the owner's page says "An admin switched this link off on" when the holder was removed

### Implementation

- [ ] T022 [US3] Make T020 and T021 pass; no code is expected beyond fixes (research.md R7)

**Checkpoint**: all stories pass.

---

## Phase 6: Final checks

- [ ] T023 [P] Update `README.md`: "Everyone's links" (admins see and switch off any link; only the owner edits or deletes it) and "Stop a link" (an admin's stop holds the link until an admin switches it on, with an optional reason the owner sees)
- [ ] T024 Have the `browser-check` subagent check the admin's view of someone else's link page, the owner's link page and list for a held link, and the refusal page, in light and dark at 360 pixels, by keyboard, with an automated accessibility check and no console errors. Fix what it finds in `internal/web/static/app.css` and `internal/web/templates/` (FR-012)
- [ ] T025 Follow every step of `specs/004-admin-oversight/quickstart.md`, from a fresh clone and on a copy of a 003 database, including finding and disabling one link among 1,000 in under 30 seconds (SC-002) and the search for reasons in the logs and audit log
- [ ] T026 Compare the result with FR-001 to FR-016 and SC-001 to SC-005 in `specs/004-admin-oversight/spec.md`, and fix any gap
- [ ] T027 Run all checks under "Before merging" in `README.md` and see them pass

---

## Dependencies & Execution Order

```text
Setup -> Foundational -> US2 (MVP) -> US1 -> US3 -> Final checks
```

- **US2** needs only the foundation.
- **US1** needs the foundation and uses US2's `Own` flag and refusal page; both change `change.go`, `links.go` in web and
  `link.html`, so do them one after the other.
- **US3** checks removal against the holds of US1.

Within a story: tests, then the service, then pages.

### Parallel opportunities

- Foundational: T003 and T007 beside the other tasks; T004 before T005 before T006.
- US2: T008, T009 and T010 together.
- US1: T014 and T015 together.
- US3: T020 and T021 together.
- Final: T023 beside T024.

### Example: User Story 2

```text
Together: T008 access_test.go, T009 passwords_test.go, T010 web/links_test.go
Then:     T011 -> T012 -> T013
```

---

## Implementation Strategy

1. **MVP**: Setup, Foundational and US2. Admins can no longer change other people's links.
2. **Holds**: add US1.
3. **Removal**: US3 and the final checks.

Commit after each phase through the `git-flow` subagent on `feature/004-admin-oversight`. Merge only when T027 passes, because
a merge to `main` starts a deployment.
