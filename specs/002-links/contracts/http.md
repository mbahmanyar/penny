# Contract: Redirects and pages

Extends the [001 contract](../../001-foundation/contracts/http.md), which still applies unless changed here.

## Public, on every host

`GET` and `HEAD` give the same status and headers.

| Path | Case | Result |
| --- | --- | --- |
| `/{slug}` | Active link | 302 to the destination with its UTM fields |
| | Unknown, deleted, or not in the form of a slug | 404 page |
| | Disabled | 410 page |
| | Database cannot be reached | 503 page |
| `/` | `ROOT_REDIRECT_URL` is set | 302 to it |
| | Not set | 302 to `/app` on the `BASE_URL` host |
| `/static/*` | | As in 001, now on every host |

- Letter case in the slug does not matter. Query parameters are ignored, even malformed ones.
- Anything after the slug, such as `/abc/`, is a 404.
- Other methods on these paths are a 404.
- Every answer from `/{slug}` and `/` sends `Cache-Control: private, no-store`, and none sets a cookie.
- 302 answers from `/{slug}`, and from `/` to `ROOT_REDIRECT_URL`, have no `Referrer-Policy` header.
- The 404, 410 and 503 pages name no destination, title or owner, and have no link to the dashboard.

## Signed in

| Method | Path | Result |
| --- | --- | --- |
| GET | `/app` | List of links; see below |
| GET | `/app/links/new` | Create form |
| POST | `/app/links` | Creates a link, 303 to its edit page, which shows the short address to copy |
| POST | `/app/links/preview` | Fragment with the final address for the form's current values, or a hint while the destination is not valid. Always 200; saves nothing |
| GET | `/app/links/{id}/edit` | Edit form, with the short address and the state |
| POST | `/app/links/{id}` | Saves all fields or nothing |
| POST | `/app/links/{id}/disable` | Optional `back` |
| POST | `/app/links/{id}/enable` | Optional `back` |
| GET | `/app/links/{id}/delete` | Confirmation page |
| POST | `/app/links/{id}/delete` | Deletes the link, 303 to `/app` |

**Form fields**: `destination`, `slug` (only when creating), `title`, `tags` (separated by commas), `utm_source`, `utm_medium`,
`utm_campaign`, `utm_term`, `utm_content`.

`back` is the list view to return to with 303. It is accepted under the same rule as `next` in 001.

**List parameters**

| Name | Values | Default |
| --- | --- | --- |
| `q` | Text in the slug, title or destination | Everything |
| `tag` | One tag | Any |
| `status` | `active`, `disabled` | Any |
| `sort` | `newest`, `oldest`, `title`, `title-desc` | `newest` |
| `page` | From 1; past the end shows the last page | 1 |
| `owner` | Admins only: `all` or a user ID. Ignored for everyone else | Own links |

Unknown values count as the default.

## Admin only

| Method | Path | Change |
| --- | --- | --- |
| GET | `/app/users/{id}/remove` | Also says how many links will move, not counting deleted ones |
| POST | `/app/users/{id}/remove` | Also moves all links to the admin who removes the user |

## Statuses

| Case | Status |
| --- | --- |
| Invalid input, including a slug that is taken or reserved | 422, with the form and its errors |
| Someone else's link, for a user; a deleted link; an unknown ID | 404, with the same page |
| Not signed in, on an htmx request | 200 with `HX-Redirect: /login` |
| Dashboard page on another host | 404 |

## Reserved slugs

- **Used by Penny now**: `app`, `healthz`, `login`, `logout`, `set-password`, `setup`, `static`
- **Planned or likely in the PRD's later features**: `api`, `auth`, `callback`, `mcp`, `oauth`, `qr`
- **Could pass for an official page**: `about`, `account`, `admin`, `assets`, `billing`, `blog`, `contact`, `dashboard`, `docs`, `help`,
  `home`, `legal`, `link`, `links`, `password`, `penny`, `privacy`, `public`, `register`, `security`, `settings`, `signin`, `signup`,
  `status`, `support`, `terms`, `user`, `users`, `www`

A word added after the first release does not affect a link that already uses it, unless Penny also serves a page there.
