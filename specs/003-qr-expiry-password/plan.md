# Implementation Plan: QR codes, expiry and link passwords

**Branch**: `feature/003-qr-expiry-password` | **Date**: 2026-12-22 | **Spec**: [spec.md](spec.md)

**Input**: Feature specification from `/specs/003-qr-expiry-password/spec.md`

## Summary

Links get a page of their own with a QR code, an optional expiry with a fallback address, and an optional password. The rules stay
in `internal/links`, and `internal/web` stays a thin layer over it. QR codes get a small package of their own. The password hasher and
the attempt limiter move out of `internal/users` so that links can use them too. There are three new columns, one new setting and
one new dependency. The reasons behind each choice are in [research.md](research.md).

## Technical Context

**Language/Version**: Go 1.27

**Primary Dependencies**: as in 002, plus `github.com/boombuler/barcode` 1.2.0 for QR codes, and `github.com/makiuchi-d/gozxing`
0.1.1 in tests only

**Storage**: PostgreSQL 18; three new columns on `links`

**Testing**: `go test` with `net/http/httptest`, against a real Postgres container; QR codes are decoded back from the images

**Target Platform**: Linux containers on amd64 and arm64; development also on Windows

**Project Type**: Web service with server-rendered pages

**Performance Goals**: Redirects stay under 20 ms p95 at 100 per second, also while visitors enter passwords. A QR code is drawn
in well under 100 ms

**Constraints**: One database lookup per redirect and no cache; nothing from third parties; no inline scripts or styles; no slugs,
addresses, passwords or visitor addresses in logs; the unlock proof is kept in the visitor's browser only

**Scale/Scope**: Tens of users, thousands of links; 2 new pages (link page, password page) and 1 changed form

## Constitution Check

*GATE: checked before research and again after design. Constitution v1.1.1.*

| Principle | Result | How the design meets it |
| --- | --- | --- |
| I. Simplest design | Pass | The unlock proof needs no table and no new secret. QR codes are drawn when asked for and not kept. Expiry is a column, and "expired" is worked out from it. One dependency is justified below |
| II. One binary, one database | Pass | Time zone data is built into the binary, since the image has none. The columns arrive by a start-up migration. `TIMEZONE` is optional |
| III. One service layer | Pass | `internal/links` checks expiry, fallback and password, and follows the redirect order for both visits and submitted passwords. The link page and QR codes use the existing permission query |
| IV. Links always work | Pass | Every answer on `/{slug}`, the password page included, sends `private, no-store`. Existing links get empty columns and work as before. Removal moves the new columns with the row |
| V. Private and safe to publish | Pass | Link passwords are stored as argon2id hashes and never logged. Visitor addresses stay in memory for the limit. Audit entries name only the slug. Examples use `example.com` |
| VI. Core logic is tested | Pass | Every area in FR-026 has tests; the redirect order and passwords use real Postgres |
| Technical constraints | Pass | The listed stack. The PRD names a QR library that supports PNG and SVG; Penny writes both formats with the standard library from one library's output |

**New dependencies**

| Dependency | Why | Simpler option rejected |
| --- | --- | --- |
| `github.com/boombuler/barcode` 1.2.0 | QR encoding with error correction and mask selection. MIT, no dependencies of its own, released 2026-12-16 | Writing a QR encoder; `rsc.io/qr`, last released in 2018, which always uses the same mask and so can produce codes that are harder to read |
| `github.com/makiuchi-d/gozxing` 0.1.1, tests only | Reads the codes back from the images, so a test fails if a code would not scan (FR-026). It is not built into the binary | Comparing against stored images, which proves only that nothing changed, not that the code is readable |

**PRD**: one line under "Open questions" is corrected first. The time zone is now needed before the first expiry, not the first
analytics use.

## Project Structure

### Documentation (this feature)

```text
specs/003-qr-expiry-password/
├── spec.md
├── plan.md
├── research.md
├── data-model.md
├── quickstart.md
├── contracts/
│   ├── http.md          # link page, QR codes, password page, form fields, statuses
│   └── settings.md      # TIMEZONE
├── checklists/requirements.md
└── tasks.md             # created by /speckit-tasks
```

### Source Code (repository root)

```text
internal/
├── attempts/                    # new: the limiter, moved from internal/users and made general
├── password/                    # new: the argon2id hasher, moved from internal/users
├── qrcode/                      # new: a link's code as PNG or SVG, and the print warning. No database
├── config/config.go             # changed: TIMEZONE
├── db/
│   ├── migrations/0003_expiry_password.up.sql
│   ├── queries/links.sql        # changed: new columns, "expired" status
│   └── sqlc/                    # regenerated
├── links/
│   ├── input.go                 # changed: expiry, fallback address, password
│   ├── expiry.go                # new: reading and showing times in the instance time zone
│   ├── unlock.go                # new: checking a link password, and the proof kept in the browser
│   ├── links.go                 # changed: the redirect order
│   └── list.go, change.go       # changed: status filter, keeping an unchanged expiry, password changes
├── users/                       # changed: uses internal/attempts and internal/password; password rules stay here
└── web/
    ├── server.go, middleware.go # changed: new routes; POST /{slug} is public
    ├── redirect.go              # changed: expiry, fallback, password page, unlock cookie
    ├── links.go                 # changed: link page, landing after saving, new fields
    ├── qr.go                    # new: QR downloads
    └── templates/               # new: link.html, link_password.html; changed: link_form, links, link_delete, partials
cmd/penny/main.go                # changed: time zone data, TIMEZONE passed on
compose.yaml, .env.example       # changed: TIMEZONE
README.md, docs/deployment.md    # changed: QR codes, expiry, passwords, the warning before printing
docs/prd.md                      # changed: the open question about the time zone
```

Tests sit beside the code they test.

**Structure Decision**: `internal/qrcode` is separate because it needs no database and its tests are about images. `internal/attempts`
and `internal/password` hold code that `internal/users` already has and that links now need too; moving it avoids a second copy.
Links get their own hasher instance, so that guesses on links cannot hold up sign-in.

## Request flow

A visit to `/{slug}`, with `GET` or `HEAD`:

1. Lowercase the slug. If it does not have the form of a slug, answer 404 without a query.
2. Look it up, waiting at most 3 seconds. On an error, answer 503.
3. Unknown or deleted: 404. Disabled: 410.
4. Expired: 302 to the fallback address, or 410 if there is none.
5. Password set and no valid unlock cookie for this slug: the password page, 200.
6. Otherwise: 302 to the destination with its UTM fields.

A submitted password, `POST /{slug}`, runs steps 1 to 4 the same way, then:

5. An empty password: the page again with a message, 422. It does not count as a try.
6. Limit reached for this link and visitor address: 429 with `Retry-After`, and no password is checked.
7. Wrong: 422, and the try counts.
8. Right: set the unlock cookie and answer 303 to the destination.

`/{slug}` stays public: no host check, no setup redirect, and the form is read by the handler itself, so a malformed query still works.
The check against forged cross-site requests from 001 applies to `POST`.

## Build order

Each step ends with passing tests.

1. **Shared code moves**: `internal/password` and `internal/attempts`, with `internal/users` using them and its tests unchanged.
2. **Rules without pages**: migration, `TIMEZONE`, expiry reading and showing, fallback and password rules, the redirect order in
   `internal/links`.
3. **Link page and QR codes** (story 1): `internal/qrcode`, the link page, downloads, the print warning, landing after saving.
4. **Expiry** (story 2): form fields, "expired" status and filter, fallback redirects.
5. **Passwords** (story 3): form fields, password page, unlock cookie, limit.
6. **Combinations and removal** (story 4): every combination of states, user removal, audit entries.
7. **Documentation and final checks**: README, settings, deployment guide, PRD line, and [quickstart.md](quickstart.md).

## Risks

- **Chrome checks a form's redirects against the content policy.** With `form-action 'self'`, the redirect after a right password
  would be blocked. The password page alone sends `form-action 'self' http: https:`. Naming the destination there would reveal it.
- **An expired link must stay editable.** The expiry field is compared as text with the stored time in the instance time zone; if it
  did not change, the stored time is kept, even if it has passed or the time zone changed since.
- **Password checks need CPU and memory.** Link checks have their own 2 slots, and the limit stops most guesses before hashing.
  The quickstart measures redirects while passwords are tried from many addresses.
- **A route added later could hide a slug, also for `POST`.** The route test from 002 is extended to the new methods.
- **Cookies are matched by path in exact letter case.** The unlock cookie uses the path `/` and has the lowercase slug in its name,
  so `/AbC` and `/abc` share it.

## Complexity Tracking

No violations to justify.
