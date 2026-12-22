# Research: Click analytics

Versions were checked on 2026-12-22. Findings marked **Checked** were tried in scratch programs or a throwaway Postgres container.

## Handing over a click

- **Decision**: the handler puts the click in a channel of 1,000 without waiting. One goroutine takes them out, works out the stored
  fields, and keeps at most 10,000 for writing.
- **Rationale**: a redirect costs a few microseconds more and cannot block. One goroutine needs no locks, and the slow parts (bot
  check, database) happen away from redirects. Addresses are gone as soon as the worker takes a click, even while Postgres is down.
- **Size**: 10,000 clicks are about 100 seconds at 100 visits per second, enough for a restart of Postgres.
- **Alternatives considered**: writing within the request, which slows redirects and ties them to the write; a queue on disk, one
  more thing to run and a place where addresses could stay.

## Writing without counting twice

- **Decision**: each click gets a random 16-byte ID when it is taken in. A batch is one transaction that locks the links in the order of
  their IDs, inserts with `ON CONFLICT (id) DO NOTHING`, and raises `links.click_count` by the inserted clicks that are not bots.
- **Rationale**: if the connection breaks during the commit, Penny cannot know whether it succeeded. Trying again is then harmless.
- **Errors**: if Postgres refuses the data (SQLSTATE class 22 or 23), the batch is dropped and counted as lost. Every other error is
  tried again, deadlocks and a stopping Postgres included. A batch has at most 500 clicks, so one refused click costs at most 499
  others. The log gets the error code only, because the text of an error can quote data.
- **Pace**: after a success, the next batch follows at once if 500 or more wait. After any other error, the worker waits for the next
  interval, however many wait. During a stop, it writes batch after batch and tries again after one second, until the deadline.
- **Alternatives considered**: a numbered ID from Postgres, which cannot recognise a repeated click.

## Unique visitors

- **Decision**: the mark is HMAC-SHA256 over the visitor's address and browser name, cut to 16 bytes. The key is 32 random bytes in
  memory, replaced at the first click of a new day in the instance time zone.
- **Counting**: marks of different days never match, so the number of different marks in a range is the sum of the daily unique
  visitors that the PRD asks for. The same holds across several links.
- **Restart**: a new key, so visitors from before may count again that day, as decided in the clarification session.
- **Around midnight**: clicks are taken in order, give or take milliseconds. One that arrives just after the change gets the new key.
- **Alternatives considered**: one mark per link, which would count a visitor of two links twice in the overview.

## Browser, system, device

- **Decision**: `mileusna/useragent` 1.3.5, with the browser name cut to 512 bytes first. Only names on Penny's own list of common
  browsers and systems are stored; everything else is "Unknown".
- **Rationale**: for unknown programs the parser returns text from the browser name itself. The list keeps visitors' own text out
  of the database and the breakdowns short.
- **Checked** with 10 current browsers on Windows, macOS, Linux, iOS and Android, Instagram's among them: 9 correct. An Android tablet
  came out as a phone, so Android without "Mobile" counts as a tablet.
- **Alternatives considered**: `medama-io/go-useragent` 1.2.5, more active and faster, but it made the same mistake with tablets, did not
  recognise Instagram, and missed GPTBot, ClaudeBot and Applebot. `ua-parser/uap-go`, which needs a large rule file.

## Bots

- **Decision**: a click is a bot when `x-way/crawlerdetect` 0.2.33 says so or the parser marks it as one.
- **Checked** with 18 bots and link previews, among them Google, Bing, Facebook, WhatsApp, Telegram, Slack, Discord, LinkedIn, Skype,
  Apple's previews, GPTBot, ClaudeBot, curl and Go: all caught, and none of the 10 browsers. The parser alone missed 6.
- **Cost**: about 0.23 ms per click on a fast laptop, so about 2% of one core at 100 visits per second, in the worker.
- **No browser name** counts as a person with an unknown browser, as the spec says.

## Referring site

- **Decision**: the host of the `Referer` header in lowercase, without port. It must be `http` or `https`, at most 253 characters, and
  consist of letters, digits, dots and hyphens. Otherwise, or if it is Penny's own host or the host of the request, it is empty.
- **After a password page**, the browser reports Penny itself, so the site is empty. This was accepted in the spec.

## QR mark

- **Decision**: a scan has exactly one `src` parameter, with the value `qr`. The password form already posts to the address that was
  opened, query included, so the mark survives without extra work.

## Country

- **Decision**: the header first, then the database, then empty. `CF-IPCountry` is the preset for Cloudflare. A value must be two letters
  from A to Z. `XX` and `ZZ` (unknown) and `T1` (Tor) mean unknown and do not fall back to the database; anything malformed counts as no
  header. If the header is repeated, the last value counts, as for the visitor's address.
- **Trust**: read only when the connection comes from `TRUSTED_PROXIES`, by the same check as the visitor address.
- **Turning it on**: Cloudflare sends the header when "IP Geolocation" in its Network settings, or the managed transform "Add visitor
  location headers", is on. Its documentation does not say clearly whether that is the default, so the guide says to check.
- **Names**: stored as the two-letter code and shown in English with `golang.org/x/text`, which knows user-assigned codes such as `XK`.
- **ArvanCloud**: not confirmed, so no preset. The operator names the header or uses the database.

## Country database

- **Decision**: `oschwald/maxminddb-golang/v2` 2.10.0 opens the file at start-up and reads only `country.iso_code`. A missing or broken
  file gives one warning that names `GEOIP_DB_PATH`. City files work too, because they have the same field.
- **In memory**: the file is read into memory rather than mapped, because copying a new version over a mapped file could crash Penny.
- **Updating** needs a restart. Watching the file would add code for something that happens once a month.
- **Terms**: MaxMind asks to delete old versions within 30 days of a new one, and to credit GeoLite2 where it is described. The guide
  covers both and shows the official `geoipupdate` image. The operator should read the current terms, which we could not quote in full.
- **Tests** use a stand-in for the lookup and a broken file. A real file is checked by hand, so none has to be in the repository.

## Ranges, days and hours

- **Decision**: Go works out every edge from the instance time zone and passes the list to Postgres, which sorts clicks into it with
  `width_bucket`.
- **Rationale**: Postgres then needs no time zone names of its own, and days of 23 or 25 hours come out right.
- **24 hours** means the current hour and the 23 before it. **7, 30 and 90 days** include today. Everything ends now.
- **First day**: a custom range cannot start before 2026, when there was no Penny. This also keeps the number of days on the page small.

## Reading the figures

- **Decision**: per page, one read-only transaction at `REPEATABLE READ` with four queries: totals with bots, different marks, clicks per
  day or hour, and one grouped query for all breakdowns and the top links. The top 10 and "Other" are made in Go.
- **Checked** with 1 million clicks over 90 days on 2,000 links, Postgres 18 with 2 CPUs and 1 GB, everything in memory:

| Query | Time |
| --- | --- |
| Totals with bots | 0.06 s |
| Different marks | 0.34 s |
| Clicks per day | 0.18 s |
| All breakdowns and top links | 0.32 s |
| CSV, 167,000 rows, without sending (early trial; the finished query is under "CSV") | 0.22 s |

- **Size**: about 200 MB per million clicks, indexes included.
- **Alternatives considered**: a table of daily sums, which the PRD puts under "Later".

## Charts

- **Decision**: uPlot 1.6.32 for clicks over time, started by a small `chart.js` that reads the numbers from a table on the page. The
  table stays available under "Show as a table", and is simply visible without JavaScript.
- **Page policy**: uPlot changes styles only through the browser's style objects, which `default-src 'self'` allows, and does not use
  `eval`. **Checked** in its source; the browser check confirms it.
- **Breakdowns**: rows of text with a bar drawn as an SVG rectangle, whose width is an attribute. Inline styles stay forbidden.
- **Loading**: only on pages with a chart.

## CSV

- **Decision**: `encoding/csv` with a UTF-8 mark at the start, so that Excel reads non-Latin letters. The whole file is made in
  memory and the database connection given back before the first byte is sent.
- **Rationale**: a slow download would otherwise hold a connection that redirects need, and an error partway would leave a file that
  looks complete. The finished query, which also counts visitors and sorts, took about 0.8 s for 171,000 rows. That file has 20 MB and
  needs about 100 MB of memory while it is made.
- **Alternatives considered**: sending rows as they are read, for the two reasons above.
- **Safe cells**: `'` is put before a cell that starts with `=`, `+`, `-` or `@`.
- **Days** are written as `2026-12-22`, and tags are joined with a comma and a space in one cell.
