# Quickstart: checking Links

How to prove the finished feature works. Details are in [contracts/](contracts/) and [data-model.md](data-model.md).

## Run it

Start Penny and create an admin as in the [001 quickstart](../001-foundation/quickstart.md). An existing 001 installation must also
start, with its accounts unchanged. Then add two users, called A and B here.

## Run the tests

```sh
docker compose -f compose.test.yaml up -d --wait
export TEST_DATABASE_URL=...   # value given in README.md
go test ./...
```

## Check by hand

Use a private window as the visitor.

| # | Do | Expect | Story |
| --- | --- | --- | --- |
| 1 | As A, create a link with only a destination | A random 7-character slug, and a copy button that works | 1 |
| 2 | Create one with the slug `Summer-Sale`; open `/summer-sale` and `/SUMMER-SALE` | Both reach the destination | 1 |
| 3 | Try the slugs `app`, `summer-sale` and `a b`, and a destination on Penny's own host | Each refused beside the field; the rest is kept | 1 |
| 4 | Open `/summer-sale?x=%zz` | Reaches the destination, without `x` | 1 |
| 5 | `curl -I` an active, a disabled and an unknown slug | 302, 410 and 404, each with `private, no-store` | 1 |
| 6 | Search, filter and sort together, then reload and go back | The view stays the same | 2 |
| 7 | Change a destination, disable, enable, then delete; visit after each | Each visit follows the change | 2 |
| 8 | Create a link with the deleted slug | Refused as already taken | 2 |
| 9 | Fill in UTM fields for `https://example.com/p?id=7&utm_source=old#reviews` | The preview matches the address reached; `id` and `#reviews` stay | 3 |
| 10 | Type tags, choosing one from the suggestions | Saved in lowercase; the filter finds the link | 3 |
| 11 | As B, open the edit page of A's link | 404, the same page as for an unknown ID | 4 |
| 12 | As the admin, show all links, filter by A, and disable one | It works, and `audit_log` has a `link_disabled` entry | 4 |
| 13 | As A, enable it again | It works | 4 |
| 14 | Deactivate A, then remove A | The page names the number of links; they keep working and belong to the admin | 5 |
| 15 | Open `/` without and with `ROOT_REDIRECT_URL`, then with an invalid value | Dashboard; that address; Penny refuses to start | 6 |
| 16 | Turn JavaScript off and repeat 1, 6 and 7 | Everything works except copy buttons, suggestions and the preview | 2 |
| 17 | `curl -I -H "Host: old.example.com"` for a slug and for `/app` | 302 and 404 | 1 |
| 18 | Stop Postgres and open a short link | 503 page within a few seconds | 1 |

## Check the speed

With 1,000 links in the database, pick one slug:

```sh
echo "GET http://localhost:8080/summer-sale" |
  go run github.com/tsenart/vegeta/v12@v12.13.0 attack -rate=100 -duration=30s -redirects=-1 |
  go run github.com/tsenart/vegeta/v12@v12.13.0 report
```

Expected: every answer is a 302, and the 95th percentile is under 20 ms. Searching the list feels immediate.

## Check in the browser

Every new page, in light and dark: 360 pixels wide without sideways scrolling, all actions by keyboard with visible focus, no serious
problems in an automated accessibility check, and no console errors, including content policy messages from htmx.

## Check for leaks

Search the logs for the slugs, destinations and client address used above. Expected: nothing.

## Finished when

- Everything above passes from a fresh clone, and on a copy of a 001 database.
- The checks under "Before merging" in the README pass.
