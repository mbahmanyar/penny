# Quickstart: checking click analytics

How to prove the finished feature works. Details are in [contracts/](contracts/) and [data-model.md](data-model.md).

## Run it

Start Penny as in the [003 quickstart](../003-qr-expiry-password/quickstart.md), with `TIMEZONE=Europe/Berlin` in `.env`. An existing 004
installation must also start, with its links working and showing 0 clicks. Use an admin and two users, called A and B here.

## Run the tests

```sh
docker compose -f compose.test.yaml up -d --wait
export TEST_DATABASE_URL=...   # value given in README.md
go test ./...
```

## Check by hand

Use a private window as the visitor. Wait up to 60 seconds before looking at figures.

| # | Do | Expect | Story |
| --- | --- | --- | --- |
| 1 | As A, create a link; open it 3 times, and once with `?src=qr` | 4 clicks, 1 unique visitor, 1 from the QR code | 1 |
| 2 | `curl -I` the link; open it disabled, and expired with a fallback address | Still 4 clicks | 1 |
| 3 | `curl` it with the user agent `WhatsApp/2.23.20.0` | Still 4 clicks, and "1 click by bots is not included" | 1 |
| 4 | Give it a password; open it with `?src=qr`, enter a wrong and then the right password | One more click, from the QR code | 1 |
| 5 | Open it from a page on another site, and from a phone | The site's domain, and "Mobile" | 1 |
| 6 | Switch between all ranges, then a custom one of one day | Hours for 24 hours, days otherwise, zeros included | 1 |
| 7 | Choose a last day before the first | A message at the field, no figures | 1 |
| 8 | Tag two links `summer`; open both from one window; filter the overview | Only these two; 1 unique visitor | 2 |
| 9 | Select a top link | Its page, with the same range | 2 |
| 10 | Sort the list by clicks, with a search | Right order in both directions | 2 |
| 11 | Title a link `=1+1` and another `کمپین, "بهار"`; download the CSV and open it in LibreOffice and Excel | Text as entered, right columns, clicks equal to the page | 3 |
| 12 | As B, open the page and the CSV of A's link, and `/app/analytics?owner=all` | 404, 404, and B's own figures | 4 |
| 13 | As the admin, choose "All links", then A | Everyone's figures, then A's | 4 |
| 14 | As A, open the delete page of a clicked link, then delete it | The warning; its clicks are gone from the overview | 4 |
| 15 | Remove A as the admin | A's figures are now the admin's | 4 |
| 16 | Send `CF-IPCountry: DE` with a browser's name (see below) and `PROXY_PROVIDER=cloudflare`, from a trusted and an untrusted address | Germany, then Unknown | 5 |
| 17 | Set `GEOIP_DB_PATH` to a real file, then to a missing one, and visit with a browser's name (see below) | A country for a public address; then a warning, and Penny works | 5 |
| 18 | Turn JavaScript off and repeat 6 | The table shows the numbers | 1 |
| 19 | With a timer, starting from the list: how many people used one link in the last 7 days, and from which country most? | Answered in under 15 seconds (SC-004) | 1 |

For 16 and 17, `curl` needs a normal browser name, such as
`-A 'Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:140.0) Gecko/20100101 Firefox/140.0'`, because its own counts as a bot.

## Check that clicks are not lost

1. Send visits, run `docker compose restart app` within a second, and compare. Expected: every answered visit is counted.
2. Run `docker compose pause postgres` for 20 seconds after some visits, then `unpause`. Expected: the clicks appear, each once, and
   `click_count` equals the clicks that are not bots.
3. Block only the writing of clicks for a minute, and visit links meanwhile:

   ```sh
   docker compose exec postgres psql -U penny -d penny -c "BEGIN; LOCK TABLE clicks IN EXCLUSIVE MODE; SELECT pg_sleep(60); COMMIT;"
   ```

   This mode still lets the figures be read, and a redirect does not use `clicks`. Expected: redirects are answered as fast as
   before; within 10 seconds of the end, every click is there once, and `click_count` equals the clicks that are not bots.

## Check the speed

1. 100 redirects per second for 30 seconds with vegeta, as in 002. Expected: every answer is a 302, the 95th percentile stays under
   20 ms, and 3,000 clicks are stored.
2. Fill a test database with 1 million clicks over 90 days. Expected: overview and link page within 3 seconds for 90 days.

## Check in the browser

Overview, link page and list, in light and dark: 360 pixels wide without sideways scrolling, every action by keyboard with visible
focus, no serious problems in an automated accessibility check, no console errors, and no request to another site.

## Check for leaks

Search the logs and the database for the visitor addresses, full browser names and full referring addresses used above. Expected:
nothing found.

## Finished when

- Everything above passes from a fresh clone, and on a copy of a 004 database.
- The checks under "Before merging" in the README pass.
