# Contract: API

Base address: `BASE_URL` and `/api/v1`. The OpenAPI description at `/api/openapi.yaml` is written from this file.

## Every request

- `Authorization: Bearer <key>`. Only `/api/openapi.yaml` works without it.
- Bodies are JSON objects of at most 64 KB. Repeated names in an object and invalid UTF-8 make it unreadable. A body sent with `DELETE` is ignored.
  Unknown fields and unknown or repeated query parameters are refused by name.
- Answers are JSON in UTF-8, except QR codes and the description, and carry `Cache-Control: private, no-store`.
- Times are RFC 3339. Those of links are in UTC; those of figures have the offset of the instance time zone.

## Actions

| Method and path | Right | Success |
| --- | --- | --- |
| `POST /links` | read-write | 201 and the link |
| `GET /links` | read | 200 and a page of links |
| `GET /links/{id}` | read | 200 and the link |
| `PATCH /links/{id}` | read-write | 200 and the link as it is now |
| `DELETE /links/{id}` | read-write | 204 |
| `GET /links/{id}/stats` | read | 200 and figures |
| `GET /links/{id}/qr` | read | 200 and a picture |

## A link

```json
{
  "id": 42,
  "short_url": "https://links.example.com/summer",
  "slug": "summer",
  "destination": "https://www.example.com/sale",
  "title": "Summer sale",
  "tags": ["summer", "newsletter"],
  "utm": {"source": "newsletter", "medium": "email", "campaign": "", "term": "", "content": ""},
  "status": "active",
  "expires_at": "2027-08-31T21:59:00Z",
  "fallback_url": "",
  "has_password": false,
  "clicks": 128,
  "created_at": "2026-12-23T09:30:00Z",
  "disabled_by_admin": null
}
```

- `status` is `active`, `disabled` or `expired`. `expires_at` is `null` without an expiry.
- For a held link, `disabled_by_admin` is `{"at": "…", "reason": "…"}`. The reason may be empty.

## Creating and changing

| Field | Create | Change | Rules |
| --- | --- | --- | --- |
| `destination` | Required | Yes | As in 002; cannot be emptied |
| `slug` | Yes | No | As in 002; random if missing, `null` or `""` |
| `title` | Yes | Yes | Up to 200 characters |
| `tags` | Yes | Yes | A list of up to 10; replaces all. A comma within a tag is refused |
| `utm` | Yes | Yes | An object with any of the five fields. Those not sent stay as they are; `null` empties all five |
| `expires_at` | Yes | Yes | A time with an offset or `Z`, rounded down to the minute, in the future unless unchanged, and before the year 10000 in UTC |
| `fallback_url` | Yes | Yes | As in 003 |
| `password` | Yes | Yes | 4 to 128 characters. `null` removes it; `""` is refused |
| `status` | No | Yes | `active` or `disabled` |

- In a change, a field that is not sent stays as it is, and `{}` changes nothing. Only the fields that are sent are checked, so a stored
  value that a newer setting would refuse, such as a destination on the host that is now `BASE_URL`, does not stop other changes. `null` or `""` empties an optional field.
- `status: active` undoes disabling. An expired link still has the status `expired` afterwards.
- `status: active` on a held link is refused with `link_held`, unless the key's owner is an admin.

## Listing

| Parameter | Rules |
| --- | --- |
| `q` | Part of a slug, title or destination, in any letter case |
| `tag` | One tag |
| `status` | `active`, `disabled` or `expired` |
| `limit` | 1 to 100, default 25 |
| `cursor` | `next_cursor` from the page before, with the same filters |

```json
{"links": [], "next_cursor": null}
```

Newest first. `next_cursor` is `null` on the last page.
An empty `q`, `tag` or `status` means no filter, as in the dashboard. An empty `limit` or `cursor` is refused.

## Figures

`range` is `24h`, `7d`, `30d` (default), `90d` or `custom`. `custom` needs `from` and `to` as days (`2026-12-01`); other ranges refuse them.
An empty `range` is refused.

```json
{
  "range": "7d",
  "from": "2026-12-17T00:00:00+01:00",
  "to": "2026-12-23T14:05:00+01:00",
  "time_zone": "Europe/Berlin",
  "clicks": 40,
  "unique_visitors": 31,
  "bot_clicks_left_out": 3,
  "clicks_over_time": {"unit": "day", "values": [{"start": "2026-12-17T00:00:00+01:00", "clicks": 5}]},
  "countries": [{"name": "Germany", "clicks": 30, "share": 0.75}],
  "devices": [], "browsers": [], "operating_systems": [], "referrers": [],
  "qr_clicks": 12,
  "other_clicks": 28
}
```

- `to` is the first moment that is no longer covered. `unit` is `hour` for `24h`, otherwise `day`.
- Breakdowns have the names, order and "Other" entry of the link's page, and are empty lists where the page shows none.
- `unique_visitors` adds up the days, so a returning visitor counts again on another day.

## QR code

`format` is `svg` (default) or `png`. `size` is 256, 512 (default) or 1024, and only for `png`. The answer is `image/svg+xml` or `image/png`.
An empty `format` or `size` is refused. The code contains `BASE_URL`; the description warns not to print it while that is not the final HTTPS address.

## Errors

```json
{"error": {"code": "invalid_fields", "message": "Some fields are not valid.", "fields": {"title": "Use at most 200 characters."}}}
```

`fields` is there only with `invalid_fields`. It also names query parameters, and UTM fields as `utm.source`.

| Status | Code | When |
| --- | --- | --- |
| 400 | `invalid_request` | The body is not one JSON object, or the query cannot be read |
| 401 | `invalid_key` | No key, or one that is unknown, revoked, expired or of a deactivated user |
| 403 | `read_only_key` | The action needs a key with the right to write |
| 404 | `not_found` | No such link of this person, no such address or method, or another host |
| 409 | `slug_taken` | The slug is or was in use |
| 409 | `link_held` | An admin switched the link off |
| 413 | `too_large` | The body is larger than 64 KB |
| 422 | `invalid_fields` | Wrong, unknown or missing fields or parameters |
| 429 | `rate_limited` | Too many requests with this key; `Retry-After` has the seconds to wait |
| 500 | `internal` | Something went wrong inside Penny |
| 503 | `internal` | Only for statistics: too many are being read right now. Try again in a moment |

A request that is not valid HTTP, such as one for `/api/v1/%zz` (400) or with headers beyond the size limit (431), is answered in plain
text before Penny sees it, not with this error.

Checks run in this order: host, address and method, key, limit, right to write, then the request. If fields are wrong and the slug is taken, the fields come
first.
