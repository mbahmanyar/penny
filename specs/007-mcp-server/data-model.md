# Data Model: MCP Server

There are no new tables, columns or migrations. The overview in the API reads what the dashboard reads. The connector stores nothing; this
describes what it holds while it runs.

## Settings

Read once at startup from the environment.

| Name | Rules |
| --- | --- |
| `PENNY_URL` | Required. `https://` with a host, optionally a port and a slash at the end. `http://` only for `localhost`, `127.0.0.0/8` and `::1`. No user name, path, query or fragment |
| `PENNY_API_KEY` | Required. `penny_` and 32 characters from `A-Z2-7`. Never part of a message |

Spaces around both are ignored. All problems are reported together.

## Tool

| Part | Meaning |
| --- | --- |
| Name, description | As in [contracts/tools.md](contracts/tools.md) |
| Inputs | A fixed list. Anything else is refused before a request is sent |
| Marks | Read-only, or only adds |
| Request | Method and path of the API, and how inputs map to its fields or parameters |

## Failure

| Kind | From |
| --- | --- |
| Input refused here | Unknown input, a missing or malformed `link_id`, a missing or empty required UTM field, or a value of the wrong kind for a tool that reads |
| Key not accepted | `invalid_key` |
| Key may only read | `read_only_key` |
| Link not found | `not_found` for a tool with a link ID |
| Slug taken | `slug_taken` |
| Inputs wrong | `invalid_fields` |
| Request not readable | `invalid_request`, `too_large`; also status 414 or 431 in any form, which a very long search text or tag causes |
| Limit reached | `rate_limited`, with the seconds from `Retry-After` |
| Not reachable | No connection, or no answer in time to a call that only reads; for such a call also a status from 500 on that is not in the API's form, which a proxy or CDN sends when Penny is stopped |
| Not Penny | A redirect, or an answer that is not in the API's form; also `not_found` for a tool without a link ID, which means a wrong host |
| Error inside Penny | `internal` |
| Result unknown | A create that got no complete answer after connecting; also one answered with 201 but not with a link, or with a status from 500 on that is not `internal` in the API's form |

`link_held` cannot happen, because no tool switches a link on. An unknown code, from a newer Penny for example, is treated as an error inside Penny.
