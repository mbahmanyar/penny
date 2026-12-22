# Implementation Plan: Admin oversight of links

**Branch**: `feature/004-admin-oversight` | **Date**: 2026-12-22 | **Spec**: [spec.md](spec.md)

**Input**: Feature specification from `/specs/004-admin-oversight/spec.md`

## Summary

Admins keep seeing every link and switching it off and on, but only the owner edits or deletes it. When an admin switches
off someone else's link, the link is **held**: it stays off until an admin switches it on, and its owner sees who held it,
when, and an optional reason. The rules stay in `internal/links`; `internal/web` maps two new errors to pages and hides the
actions that a person may not use. There are three new columns, no new setting and no new dependency. The reasons behind
each choice are in [research.md](research.md).

## Technical Context

**Language/Version**: Go 1.27

**Primary Dependencies**: as in 003; nothing new

**Storage**: PostgreSQL 18; three new columns on `links`

**Testing**: `go test` with `net/http/httptest`, against a real Postgres container

**Target Platform**: Linux containers on amd64 and arm64; development also on Windows

**Project Type**: Web service with server-rendered pages

**Performance Goals**: unchanged. Redirects read no new column, and the dashboard adds at most one join to a page

**Constraints**: permission checks only in `internal/links`; a user who may not see a link still cannot tell it from a missing
one; the hold reason is shown as plain text and never written to the audit log

**Scale/Scope**: tens of users, thousands of links; no new page, 4 changed pages (link page, list, edit form, delete
confirmation) and 1 new kind of refusal page

## Constitution Check

*GATE: checked before research and again after design. Constitution v1.1.1.*

| Principle | Result | How the design meets it |
| --- | --- | --- |
| I. Simplest design | Pass | A hold is three columns on the link, not a table. "Held" is read from the hold time. No new setting or dependency |
| II. One binary, one database | Pass | The columns arrive by a start-up migration; existing links start without a hold |
| III. One service layer | Pass | Owner-only actions and holds are checked in `internal/links`, under the same row lock as the change. The pages only hide what the service would refuse. "Admins reach all links through the dashboard" still holds: they reach them to see and to switch off and on |
| IV. Links always work | Pass | A held link is a disabled link to visitors: 410, as before. Redirects are unchanged. User removal moves held links with their hold |
| V. Private and safe to publish | Pass | The reason stays out of the audit log and logs. A user still gets 404 for someone else's link. Examples use `example.com` |
| VI. Core logic is tested | Pass | Every refused action, holds, removal and the migration are tested against real Postgres (FR-011) |
| Technical constraints | Pass | The listed stack; nothing new |

**PRD**: changed first, during specify and clarify: the roles table, the note under it, the audit line, one acceptance
criterion, and a new milestone 004 that moves Analytics and the later milestones up by one.

## Project Structure

### Documentation (this feature)

```text
specs/004-admin-oversight/
├── spec.md
├── plan.md
├── research.md
├── data-model.md
├── quickstart.md
├── contracts/
│   └── http.md          # changed pages, refusals, the hold reason field, statuses
├── checklists/requirements.md
└── tasks.md             # created by /speckit-tasks
```

### Source Code (repository root)

```text
internal/
├── db/
│   ├── migrations/0004_link_holds.up.sql
│   ├── queries/links.sql        # changed: hold columns in GetLink and ListLinks; HoldLink; SetLinkDisabled clears a hold
│   └── sqlc/                    # regenerated
├── links/
│   ├── links.go                 # changed: Link gains the hold; ErrOwnerOnly and ErrHeld
│   ├── change.go                # changed: owner-only Edit and Delete; Disable takes a reason; Enable respects a hold
│   └── input.go                 # changed: the reason rules
└── web/
    ├── links.go                 # changed: refusal pages, reason field, owner and hold on the link page
    ├── render.go                # changed only if a small helper is needed for "who may do what"
    └── templates/               # changed: link.html, links.html, partials.html; new: link_refused.html
README.md                        # changed: "Everyone's links" and "Stop a link"
```

Tests sit beside the code they test.

**Structure Decision**: everything fits the packages of 002 and 003. The rules of who may do what stay in one place,
`internal/links/change.go`, next to the row lock that every change takes.

## Rules

Who may do what with a link that is not deleted. The owner is `links.user_id`.

| Action | Owner, not admin | Owner who is admin | Admin, someone else's link | Other user |
| --- | --- | --- | --- | --- |
| See it, its page and QR code | Yes | Yes | Yes | 404 |
| Edit, change the password | Yes | Yes | 403, `ErrOwnerOnly` | 404 |
| Delete | Yes | Yes | 403, `ErrOwnerOnly` | 404 |
| Disable | Yes | Yes | Yes, and it becomes held | 404 |
| Enable, not held | Yes | Yes | Yes | 404 |
| Enable, held | 403, `ErrHeld` | Yes | Yes | 404 |

An admin's disable or enable of someone else's link is written to the audit log, as before. Holding a link that its owner
had already switched off also counts as a change and is written.

## Build order

Each step ends with passing tests.

1. **Data**: migration 0004 with its checks; queries; sqlc.
2. **Owner-only changes** (story 2): `ErrOwnerOnly` for Edit, password changes and Delete, checked before the form; refusal
   pages; Edit and Delete hidden on someone else's link, with the owner named.
3. **Holds** (story 1): Disable with a reason, holds, `ErrHeld`, the owner's view of a held link, the list badge.
4. **Removal** (story 3): held links moving with removal, and removing the admin who held one.
5. **Documentation and final checks**: README, [quickstart.md](quickstart.md), browser check, "Before merging".

## Risks

- **A form or page that 003 added still offers a change.** The link page, the list row and the edit form each get the same
  "may change" flag from the service, and a test opens every action as an admin on someone else's link.
- **Validation before permission leaks nothing but confuses.** Edit checks ownership before it reads the form, so an admin
  gets the refusal, not field errors.
- **Two admins at once.** The hold is set under the row lock, so a second admin's disable sees the hold and does nothing.
- **003 is not merged yet.** 004 branches from `dev` after 003 is merged, so it starts from the link page and password fields
  it changes.

## Complexity Tracking

No violations to justify.
