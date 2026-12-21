# Research: Links

Versions were checked on 2026-12-21.

## Building the final address

- **Decision**: one function, `destination.Final`, edits the text of the destination. It splits off the `#fragment`, then the query,
  and goes through the parameters in order. The first one with the name of a filled-in UTM field gets the new value; further ones
  are dropped; missing ones are added at the end. Everything else stays byte for byte.
- **Rationale**: Go's `url.Values` sorts parameters and rewrites their encoding, which can break signed or unusual addresses.
- **Encoding**: spaces, non-Latin letters and `"`, `<`, `>` are percent-encoded, as browsers do. Existing `%` codes are left alone. The
  destination is stored as typed, so the edit form shows what the person entered.
- **Names** are compared after decoding and in exact letter case, as analytics tools do.
- **Alternatives considered**: building the address when the link is saved. It would save almost nothing and store the same data twice.

## UTM preview

- **Decision**: htmx posts the form 300 ms after the last change, and Penny answers with the result of `destination.Final`.
- **Rationale**: the preview and the redirect cannot differ (FR-015). It is a POST so that destinations do not end up in a proxy's log.
- **Alternatives considered**: JavaScript in the browser, as the PRD first said. It needs a second copy of the merging rules. The PRD
  was changed.

## Checking destinations

- **Decision**: trim, refuse control characters and more than 2,048 characters, parse with `net/url`, and require `http` or `https`
  and a host.
- **Own host**: the host name is compared with the one in `BASE_URL`, ignoring port, letter case and a final dot.
- **Non-Latin domains**: converted with `idna.Lookup`, only when the name has non-ASCII characters. That profile refuses `_`, which some
  real host names contain, so plain names skip it. Browsers do the same conversion, so an unconverted full-width spelling of
  Penny's own host would pass the check and still lead back to Penny.
- **Not covered**: a `%` in the path that is not part of a code is refused, because Go cannot parse it. The message says the address
  is not valid.

## Slugs

- **Decision**: 7 characters from an alphabet of 31, drawn from `crypto/rand`. Bytes of 248 and above are thrown away, since keeping
  them would make some characters more likely.
- **Collisions**: insert with `ON CONFLICT DO NOTHING`. No row back means "taken" for a custom slug, and another try for a random one,
  up to 10 times. The database decides, so two people saving at once cannot both succeed.
- **Reserved words**: a fixed list in [contracts/http.md](contracts/http.md). A test walks through Gin's registered routes.
- **Routing**: Gin allows `/:slug` beside `/app`, `/login` and `/static/*file`, and prefers the fixed ones.

## Permissions

- **Decision**: each dashboard query contains "not deleted, and owned by this person unless they are an admin". No row means
  `users.ErrNotFound`.
- **Rationale**: there is no separate check to forget, and no difference to observe between a hidden link and a missing one.

## Moving links on removal

- **Decision**: `RemoveUser` moves the links just before it deletes the user, in its existing transaction. The foreign key has no
  cascade, so Postgres refuses the removal if a link is left.
- **Race covered**: removal already locks the user's row. Creating a link needs a share of that lock through the foreign key. So the
  link either exists before the move and moves too, or waits and then fails because its owner is gone.
- **Deleted links move as well**, because their rows keep the slugs taken.

## Finding links

- **Decision**: one query with optional conditions for owner, text, tag and status, and a second one for the count. Text is matched with
  `strpos` on lowercase values, so `%` and `_` have no special meaning. A page number past the end shows the last page.
- **Rationale**: at a few thousand links a scan takes milliseconds.
- **Alternatives considered**: trigram and tag indexes, which can be added if the list ever becomes slow; cursor pages, which the PRD
  asks for only in the API.

## htmx

- **Decision**: version 2.0.11, embedded and loaded only on signed-in pages. The server always sends the full page, and `hx-select`
  picks the list from it. Without JavaScript, the same forms load the page normally.
- **Version**: 4.0.2 exists but is still published as `next`; 2.0.11 is `latest`.
- **Origin**: `dist/htmx.min.js` from the npm package, SHA-256
  `d6fdc75f204e6bdefa99b69bf1e6d4ac69b8a364f77929f45c13476b4000f717`. Its licence (0BSD) is noted beside the file.
- **Settings**, in a `<meta>` tag:

  | Setting | Value | Why |
  | --- | --- | --- |
  | `includeIndicatorStyles` | `false` | The content policy blocks inline styles |
  | `allowEval` | `false` | The content policy blocks it, and nothing needs it |
  | `historyCacheSize` | `0` | Otherwise htmx keeps copies of the list in the tab's storage, also after logging out. It still keeps the current address there |
  | `refreshOnHistoryMiss` | `true` | The back button then loads the page normally |

- **Expired session**: an htmx request would follow the redirect to the login page and show nothing. For these requests, Penny sends
  `HX-Redirect: /login` instead, which makes the browser go there.
- **Form errors** keep working as in 001: the page returns with messages beside the fields.

## Tags

- **Decision**: one text field with commas between tags, so a tag cannot contain a comma. Suggestions use the browser's `datalist`; a
  short script keeps the tags already typed in front of each suggestion.
- **Rationale**: the field works without the script, and the browser provides keyboard and screen reader support.
- **Alternatives considered**: a custom tag picker, which needs far more script and accessibility work.

## Copy buttons

- **Decision**: one click listener on the document, with the text to copy in the button itself.
- **Rationale**: buttons in rows that htmx has just replaced work without being set up again.

## Referrer on redirects

- **Decision**: 001 sends `Referrer-Policy: same-origin` everywhere. Redirects to a destination, and from `/` to `ROOT_REDIRECT_URL`,
  leave it out.
- **Rationale**: browsers apply a policy found on a redirect to the next request. The destination would then never learn which site
  the visitor came from, and its analytics would count them as direct visits (FR-031).

## Speed check

- **Decision**: a manual run of vegeta 12.13.0 for 30 seconds at 100 requests per second. It is started with `go run` and is not added to
  `go.mod`. The formal load test is in 008.
