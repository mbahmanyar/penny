# Contract: the overview in the API

## `GET /api/v1/stats`

For keys that may read. Everything in [006](../../006-rest-api/contracts/api.md) about keys, the limit, errors and queries applies.

| Parameter | Meaning |
| --- | --- |
| `tag` | Only links with this tag. Empty means all. A tag that no link has gives zeros |
| `range`, `from`, `to` | As for the figures of one link, with the same messages |

There is no parameter for an owner. It is refused as unknown, also with an admin's key.

Answer 200: all fields of a link's figures, for all links of the key's owner together, and:

| Field | Meaning |
| --- | --- |
| `top_links` | The 10 links with the most clicks in the range, the most first. Empty without clicks |
| `top_links[].id`, `short_url`, `slug`, `title` | As in a link. The title may be empty |
| `top_links[].clicks`, `share` | Clicks in the range, and their part of all clicks from 0 to 1 |

Errors: 400 `invalid_request`, 401 `invalid_key`, 422 `invalid_fields`, 429 `rate_limited`, 500 `internal`, 503 `internal` when too many statistics are being read; 404 `not_found` only on a wrong host.

The numbers equal those of the page "Analytics" for "My links" with the same tag and range.
