# Contract: Pages and forms

All pages are HTML. Forms use `application/x-www-form-urlencoded`. Only `/healthz` answers on hosts other than the one in
`BASE_URL`; the rest return 404 there.

## Public

| Method | Path | Result |
| --- | --- | --- |
| GET | `/healthz` | 200 `ok`, or 503 if the database cannot be reached |
| GET | `/static/*` | CSS, script, accent colour and logo |
| GET | `/` | 302 to `/app` |
| GET | `/setup` | Setup form; 404 once an admin exists |
| POST | `/setup` | `token`, `name`, `email`, `password`. Creates the admin, signs in, 303 to `/app` |
| GET | `/login` | Sign-in form; optional `next` |
| POST | `/login` | `email`, `password`, `next`. Signs in, 303 to `next` or `/app` |
| GET | `/set-password/{token}` | Password form. Opening it does not use up the link |
| POST | `/set-password/{token}` | `password`. Saves it, ends other sessions, signs in, 303 to `/app` |

`next` is accepted only if it is a path on this site that starts with `/app`.

## Signed in

| Method | Path | Result |
| --- | --- | --- |
| POST | `/logout` | Ends this session, 303 to `/login` |
| GET | `/app` | Start page |
| GET | `/app/settings` | Own account and password form |
| POST | `/app/settings/password` | `current_password`, `password`. Ends the other sessions |
| POST | `/app/settings/logout-everywhere` | Ends all sessions, 303 to `/login` |

## Admin only

| Method | Path | Result |
| --- | --- | --- |
| GET | `/app/users` | List of users |
| GET | `/app/users/new` | Add form |
| POST | `/app/users` | `name`, `email`, `role`. Shows the set-password link once |
| GET | `/app/users/{id}/edit` | Edit form |
| POST | `/app/users/{id}` | `name`, `email`, `role`. Saves all three or nothing |
| POST | `/app/users/{id}/password-link` | Shows a new set-password link once |
| POST | `/app/users/{id}/deactivate` | Withdraws access |
| POST | `/app/users/{id}/reactivate` | Restores access |
| GET | `/app/users/{id}/remove` | Confirmation page |
| POST | `/app/users/{id}/remove` | Removes the user |

The two forms that create a link show it directly in their response, because it is stored only as a hash.

## Statuses

| Case | Status |
| --- | --- |
| Success after a form | 303, except when a set-password link is shown (200) |
| Invalid input, wrong password or wrong setup token | 422, with the form and its errors |
| Sign-in limit reached, also for the current password in settings | 429 with `Retry-After` |
| Not signed in | 303 to `/login`, with `next` for GET requests |
| Signed in but not an admin, unknown user, unknown page | 404, with the same page |
| Set-password link used, replaced, expired or unknown | 404, with "ask your admin for a new link" |
| Last active admin, removing oneself, or a link for a deactivated account | 409, with the reason |
| Cross-origin change | 403 |
| No admin yet | 303 to `/setup` |

## Headers

| Header | Value | Where |
| --- | --- | --- |
| `Content-Security-Policy` | See research.md | Everywhere |
| `X-Content-Type-Options` | `nosniff` | Everywhere |
| `Referrer-Policy` | `same-origin` | Everywhere |
| `Strict-Transport-Security` | One year, this host only | When `BASE_URL` is HTTPS |
| `Cache-Control` | `private, no-store` | Everywhere except `/static` |
