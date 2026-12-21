# Contract: Link page, QR codes and password page

Extends the [002 contract](../../002-links/contracts/http.md), which still applies unless changed here.

## Public, on every host

`GET` and `HEAD` give the same status and headers.

| Method | Path | Case | Result |
| --- | --- | --- | --- |
| GET | `/{slug}` | Unknown or deleted | 404 page |
| | | Disabled | 410 page |
| | | Expired, with a fallback address | 302 to the fallback address, without UTM fields |
| | | Expired, without one | 410 page |
| | | Password set, no valid unlock cookie | 200, password page |
| | | Otherwise | 302 to the destination with its UTM fields |
| POST | `/{slug}` | Unknown, deleted, disabled or expired | As for `GET`; no password is checked |
| | | Empty password | 422, password page with a message |
| | | Limit reached | 429 with `Retry-After`, password page with the time to wait |
| | | Wrong password | 422, password page with a message |
| | | Right password, or no password set | 303 to the destination with its UTM fields, setting the unlock cookie if there is a password |
| | | Database cannot be reached | 503 page |
| | | From another site | 403, as in 001 |

- **Form field**: `password`. The form posts to the address that was opened, query included.
- **Changed from 002**: `POST` is now accepted on `/{slug}`. Answers from `/{slug}` set no cookie, except the unlock cookie after a right
  password. All other rules of 002 stay, including `private, no-store` on every answer.
- The password page names no destination, title or owner, and has no link to the dashboard. It sends
  `form-action 'self' http: https:` in its content policy; every other page keeps `form-action 'self'`.
- The 303 after a right password, like every 302 to a destination or fallback address, has no `Referrer-Policy` header.

**Unlock cookie**: see [data-model.md](../data-model.md#unlock-proof). `Path=/`, `HttpOnly`, `SameSite=Lax`, `Max-Age=86400`, and
`Secure` when `BASE_URL` is HTTPS.

## Signed in

| Method | Path | Result |
| --- | --- | --- |
| GET | `/app/links/{id}` | New: the link page, with the QR code, and the print warning when it applies |
| GET | `/app/links/{id}/qr` | New: the QR code; see below |
| POST | `/app/links` | Changed: 303 to `/app/links/{id}?done=created` |
| POST | `/app/links/{id}` | Changed: 303 to `/app/links/{id}?done=saved` |
| GET | `/app/links/{id}/edit` | Changed: the form only; the short address and the buttons to stop the link move to the link page |
| GET | `/app/links/{id}/delete` | Changed: "Cancel" returns to the link page |

`back` for disable and enable may now also be the link page, `/app/links/{id}`.

**New form fields**, when creating and editing:

| Field | Value |
| --- | --- |
| `expires_at` | Empty, or `YYYY-MM-DDTHH:MM` in the instance time zone |
| `fallback_url` | Empty, or a complete `http` or `https` address |
| `password` | Empty keeps the current password; when creating, empty means none |
| `remove_password` | `1` to remove the current password; only when editing |

On a 422, the form keeps every field except `password`, and asks to enter it again if one was typed.

**QR code parameters**

| Name | Values | Default |
| --- | --- | --- |
| `format` | `svg`, `png` | `svg` |
| `size` | `256`, `512`, `1024`; only for PNG | `512` |
| `download` | `1` adds `Content-Disposition: attachment` with a file name such as `summer-sale-qr-512.png` or `summer-sale-qr.svg` | Shown in the page |

Other values give a 404. Answers are `image/png` or `image/svg+xml`, with `private, no-store` like every page.

**List parameters**: `status` also accepts `expired`. A link that is disabled and expired counts as `disabled`.

## Statuses

| Case | Status |
| --- | --- |
| Someone else's link page or QR code, for a user; a deleted link; an unknown ID | 404, the same page as in 002 |
| Expiry in the past, skipped by a clock change, or not a valid time | 422, with the message beside the field |
| A new password and "remove password" together | 422 |
