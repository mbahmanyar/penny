# HTTP contract: Admin oversight of links

Only what changes from 002 and 003. "Someone else's link" means a link the signed-in admin does not own. Every dashboard rule
of 001 still applies: sign-in, the cross-site check on `POST`, `private, no-store`, and the shared layout.

## Refusals

| Request | Admin, someone else's link | Owner, held link | Other user |
| --- | --- | --- | --- |
| `GET /app/links/:id/edit` | 403 refusal page | 200 as before | 404 |
| `POST /app/links/:id` (save) | 403 refusal page; nothing saved, no audit entry | 200/303 as before | 404 |
| `GET /app/links/:id/delete` | 403 refusal page | 200 as before | 404 |
| `POST /app/links/:id/delete` | 403 refusal page; nothing deleted, no audit entry | 303 as before | 404 |
| `POST /app/links/:id/enable` | as before | 403 refusal page; stays off | 404 |

The refusal page uses the dashboard layout, has a heading and one sentence, and a link back to the link page:

- Owner-only: "Only {owner} can change this link. You can switch it off or on."
- Held: "{admin} switched this link off on {time}. Ask an admin to switch it on." With no name if the admin was removed:
  "An admin switched this link off on {time}. …"

A refused `POST` from the list's htmx form gets the same 403 page with `HX-Redirect` to the link page, because htmx does not
show error responses. The link page then says who switched the link off. Without JavaScript, the refusal page itself is shown.

## Link page `GET /app/links/:id`

- **Admin, someone else's link**: no Edit and no Delete. The short address card says "Only {owner} can change this link."
  The Disable form gains an optional text field:
  - `reason`, label "Reason (optional)", `maxlength="200"`, hint "Shown to {owner}."
- **Admin, someone else's link that its owner switched off**: the same form, with the button "Keep off", which holds the link,
  and "Enable" beside it.
- **Held link, seen by anyone who may see it**: a notice "{admin} switched this link off on {time}." followed by the reason
  on its own line, if any. Times are in the instance time zone, as in 003.
- **Held link, owner who is not an admin**: no Enable button. Edit and Delete as before.

## `POST /app/links/:id/disable`

- New optional field `reason`, used only for an admin on someone else's link.
- A bad reason: the link page again with the problem under the field, 422; nothing changes.
- Otherwise 303 as before, with `done=disabled`.

## List `GET /app`

- A held link shows the badge "Off by admin" next to its status.
- Row actions: Edit only where the signed-in person owns the link; Enable not shown on a held link to an owner who is not an
  admin. Admins keep Disable and Enable on every row. On someone else's link that its owner switched off, admins also get
  "Keep off", which holds it without a reason.

## Unchanged

- Redirects: a held link is a disabled link: 410.
- `GET /app/links/:id/qr` and its downloads: open to admins for every link, as in 003.
- The "All links" switch and the owner filter.
