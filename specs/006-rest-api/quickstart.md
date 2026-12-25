# Quickstart: checking the REST API

How to prove the finished feature works. Details are in [contracts/](contracts/) and [data-model.md](data-model.md).

## Run it

Start Penny as in the [005 quickstart](../005-analytics/quickstart.md). An existing 005 installation must also start, with its links, clicks
and sessions unchanged. Use an admin and two users, called A and B here, each with a link.

## Run the tests

```sh
docker compose -f compose.test.yaml up -d --wait
export TEST_DATABASE_URL=...   # value given in README.md
go test ./...
```

## Check by hand

```sh
export PENNY=http://localhost:8080
export KEY=...   # copied from the settings page
curl -i "$PENNY/api/v1/links" -H "Authorization: Bearer $KEY" -d '{"destination": "https://www.example.com/"}'
```

| # | Do | Expect | Story |
| --- | --- | --- | --- |
| 1 | As A, create a key that may read and write; run the command above | 201; the short address works and the link is in the dashboard | 1 |
| 2 | Open the settings again | Name, last 4 characters and last use, not the key | 1, 2 |
| 3 | Send every field of the contract; then a taken slug; then three wrong fields | Saved as sent; `slug_taken`; all three named | 1 |
| 4 | Leave the key out, change one character, put it in the address instead | The same 401 each time | 1 |
| 5 | Create a key that may only read; list, then delete | Works; `read_only_key` | 2 |
| 6 | Deactivate A, call; reactivate A, call | 401; works | 2 |
| 7 | Change A's password and log out everywhere; call | Works, and the settings said so | 2 |
| 8 | Revoke the key; call; read the audit log | 401; both events, without the key | 2 |
| 9 | With 60 links, go through all pages with `limit=25`, adding a link between two pages | 60 links, each once | 3 |
| 10 | Change only the title of a link with password, tags and expiry | Only the title differs | 3 |
| 11 | Send `null` for expiry and password; disable; activate; delete | Each visible at the next visit | 3 |
| 12 | As the admin, switch off A's link with a reason; as A's program, activate it | `link_held`; the link shows the reason | 3 |
| 13 | With the admin's key, use A's link ID with every action | The same 404 as for ID 999999, and nothing changes | 4 |
| 14 | Open `/app` with only a key; call the API with only a session cookie | Login page; 401 | 4 |
| 15 | Get figures for every range, and compare with the link's page | Equal numbers | 5 |
| 16 | Get the QR code as SVG and in three PNG sizes | The same files as in the dashboard | 5 |
| 17 | Set `API_RATE_LIMIT=5`, run `docker compose up -d` again, and send 6 requests | The sixth: 429 with `Retry-After`; another key still works | 6 |
| 18 | Set `API_RATE_LIMIT=0` | Penny does not start, and says why | 6 |
| 19 | Load `/api/openapi.yaml` into a common API tool and create a link from there | Works; no errors in the tool | 6 |
| 20 | Compare the fields in the description with real answers of every action | The same | 6 |
| 21 | Remove a user who has two active keys and a link | The page said 2 keys; both get 401; the link works and is the admin's | 2, 4 |
| 22 | With a timer and only the README, go from the settings to a first link | Under 5 minutes (SC-001) | 1 |

## Check the speed

With 1,000 links, send creates, reads, lists and changes with vegeta and a high `API_RATE_LIMIT`. Expected: 95% answered within half a
second. Then send ten times the normal limit with one key, and 100 redirects per second beside it. Expected: at most 120 answered in any
minute, and redirects under 20 ms at the 95th percentile.

## Check in the browser

Settings, new key, created key, revoke key, remove user and set-password link, in light and dark: 360 pixels wide without sideways
scrolling, every action by keyboard with visible focus, no serious problems in an automated accessibility check, and no console errors.

## Check for leaks

Search the logs, a database dump and the audit log for the keys and link passwords used above, and the logs also for slugs, destinations
and search texts. Expected: nothing found, except slugs and destinations in the `links` table.

## Finished when

- Everything above passes from a fresh clone, and on a copy of a 005 database.
- The checks under "Before merging" in the README pass.
