# Quickstart: checking QR codes, expiry and link passwords

How to prove the finished feature works. Details are in [contracts/](contracts/) and [data-model.md](data-model.md).

## Run it

Start Penny as in the [002 quickstart](../002-links/quickstart.md), with `TIMEZONE=Europe/Berlin` in `.env`. An existing 002
installation must also start, with its links unchanged and working. Then add a user, called A here.

## Run the tests

```sh
docker compose -f compose.test.yaml up -d --wait
export TEST_DATABASE_URL=...   # value given in README.md
go test ./...
```

## Check by hand

Use a private window as the visitor, and a phone for scanning.

| # | Do | Expect | Story |
| --- | --- | --- | --- |
| 1 | As A, create a link | You land on its page, with the short address, the QR code, and Edit, Disable and Delete | 1 |
| 2 | Scan the code on screen with the phone's camera | It opens `/<slug>?src=qr` and reaches the destination | 1 |
| 3 | Download PNG at 256, 512 and 1,024, and SVG; print the 256 one at 2 cm | Sizes as chosen, the slug in each file name; all scan | 1 |
| 4 | Change the destination, then scan the first download again | It reaches the new destination | 1 |
| 5 | Open the link page with `BASE_URL=http://localhost:8080` | A warning not to print, and downloads still work | 1 |
| 6 | Set an expiry two minutes ahead with a fallback address; open the link before and after | Destination, then the fallback address without UTM fields | 2 |
| 7 | Do the same without a fallback address | 410 page after the expiry | 2 |
| 8 | Move the expiry of an expired link later, then change only its title | Works again; the title change is saved | 2 |
| 9 | Enter 2027-03-28 02:30 | Refused: this time does not exist in Berlin that day | 2 |
| 10 | Filter the list by "Expired" | Only expired links, each marked so | 2 |
| 11 | Save a fallback address without an expiry | Saved, with a note that it has no effect yet | 2 |
| 12 | Give a link the password `open sesame`; open it as the visitor | Password page without the title or destination | 3 |
| 13 | Enter a wrong password, then the right one, then open the link again | A message; the destination; no question the second time | 3 |
| 14 | Open `/<SLUG>` in capitals in the same window | Not asked | 3 |
| 15 | As A, change the password; open the link as the visitor | Asked again | 3 |
| 16 | From a new private window, enter 5 wrong passwords, then the right one | The 6th is refused with the time to wait | 3 |
| 17 | `curl -I` the protected link; then `curl` a `POST` to it with an `Origin` of another site | 200 with `private, no-store` and no cookie; 403 | 3 |
| 18 | Make a link disabled and expired with a fallback address, and one expired with a password | 410; fallback address without a question | 4 |
| 19 | Remove A as the admin | Expiry, fallback address and password moved, and the same password still works | 4 |
| 20 | As the admin, change A's link password | `audit_log` has `link_edited` with the slug only | 4 |
| 21 | Turn JavaScript off and repeat 1, 6 and 12 | Everything works | 1–3 |

## Check the speed

With 1,000 links, one of them protected, and `CLIENT_IP_HEADER=X-Forwarded-For` with `TRUSTED_PROXIES` set to Penny's Docker
network, run two attacks at the same time for 30 seconds:

1. 100 redirects per second to a link without a password, with vegeta as in 002.
2. 20 wrong passwords per second to the protected link, each with another `X-Forwarded-For` address, so that every one is checked.

Expected: every redirect is a 302, and the 95th percentile stays under 20 ms.

## Check in the browser

The link page, the changed form and the password page, in light and dark: 360 pixels wide without sideways scrolling, every action
by keyboard with visible focus, no serious problems in an automated accessibility check, and no console errors. After the right
password, the browser arrives at the destination without a content policy error.

## Check for leaks

Search the logs and the database for the link passwords, destinations and client addresses used above. Expected: only password
hashes in `links.password_hash`.

## Finished when

- Everything above passes from a fresh clone, and on a copy of a 002 database.
- The checks under "Before merging" in the README pass.
