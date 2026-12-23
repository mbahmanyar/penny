# Penny

A small link shortener that you host yourself: one Go program and Postgres, run with Docker Compose.

Penny is being built step by step. So far it has accounts and short links: random or custom addresses, tags, UTM fields, an
overview for admins who can stop any link, QR codes for print, links that expire, links with a password, click statistics, and an
API for your own programs. See [docs/prd.md](docs/prd.md) for what is planned.

## First run

You need Docker with Compose.

1. Create your settings file:

   ```sh
   cp .env.example .env
   ```

2. In `.env`, set `POSTGRES_PASSWORD` to a long value of letters and digits. For a first try on your own computer, keep
   `BASE_URL` as it is.

3. Start Penny:

   ```sh
   docker compose up -d --wait
   ```

4. Find the setup token in the log:

   ```sh
   docker compose logs app
   ```

5. Open the address you set as `BASE_URL`, enter the token and create your admin account.

The token changes each time Penny starts, and stops working once an admin exists.

To put Penny on a public server, follow [docs/deployment.md](docs/deployment.md). It covers the supplied HTTPS proxy, a server that
already has one (such as Dokploy), CDNs and visitors' countries.

If port 8080 is taken, set both `PUBLISH_ADDR` and `BASE_URL` to another port.

## Everyday use

- **Create a link**: enter where it should lead, and optionally choose the short address. It cannot be changed later, but the
  destination can.
- **Stop a link**: disabling can be undone. Deleting cannot, and nobody can ever use that short address again, so that an old printed
  link never leads to someone else's page. When an admin disables someone else's link, only an admin can enable it again. The
  owner sees who disabled it and when, and the reason if the admin typed one, and can still edit or delete it.
- **Print a link**: open the link and download its QR code: SVG for print shops, or PNG in three sizes. Settle your domain before
  you print. A printed code leads to that domain for good, and Penny warns you while `BASE_URL` is not a public HTTPS address.
- **End a link on time**: set "Expires at", and optionally a fallback address, such as a page with current offers. From then on,
  visitors go to the fallback address, or learn that the link is no longer available. Times are in the time zone that `TIMEZONE`
  in `.env` names (UTC if you set none), and the form shows which one.
- **Share a link with a password**: visitors must enter it once a day in each browser. Letter case and spaces count. The password
  is never shown again: to change it, enter a new one, and everyone has to enter the new one. After 5 wrong tries in 10 minutes
  from one place, Penny stops checking for up to 10 minutes.
- **Campaigns**: give links the same tag to find them together, and fill in the UTM fields so that your website's analytics can tell
  where visitors came from.
- **Everyone's links**: admins can choose "All links" or a person on the Links page. They can open any link and disable or enable
  it, but only its owner edits or deletes it, even when the owner is another admin.
- **When someone leaves**: deactivate or remove them on the Users page. Their links keep working, and move to you, with their clicks,
  if you remove them.
- **Add someone**: on the Users page, add the person and send them the link that Penny shows. They choose their own password with it.
- **Forgotten password**: an admin creates a new link on the person's page.
- **No admin can log in**: run this on the server, and open the link that it prints.

  ```sh
  docker compose exec app penny admin reset-password name@example.com
  ```

- **The bare domain**: `ROOT_REDIRECT_URL` in `.env` sends people who open it to your main website instead of the dashboard.
- **Your brand**: set a colour and a logo in `.env`. See `.env.example`.

## Click figures

- **Where**: a link's page shows its clicks. "Analytics" shows all your links together, or those with one tag, and the 10 with the
  most clicks. Admins can also choose all links or one person's. The list of links shows each link's clicks since counting began,
  and can be sorted by them.
- **What you see**: for the last 24 hours, 7, 30 or 90 days, or days that you choose: total clicks, unique visitors, clicks over
  time, countries, devices, browsers, operating systems, referring sites, and how many came from the QR code. A click appears
  within a minute.
- **What counts**: each visit that Penny sends on to the destination, also after a password. Password pages, fallback addresses,
  links that are no longer available and `HEAD` requests do not.
- **Unique visitors** are an estimate. A visitor, meaning one address with one browser, counts once a day, and again on another
  day. People who share an address and a browser count as one, and after a restart of Penny someone can count twice that day.
- **Bots**, such as crawlers, link previews and `curl`, are left out, and the page says how many clicks that were. A bot that
  pretends to be a browser counts as a person.
- **Privacy**: Penny stores no visitor address or full browser name, sets no cookie to count, and keeps only the domain of a
  referring site.
- **Countries** need a CDN that reports them; see [docs/deployment.md](docs/deployment.md#visitors-countries). Without any, the page
  leaves them out.
- **Deleted links** and their clicks disappear from all figures, also for past days. Disable a link to keep them.
- **CSV**: "Download as CSV" gives one line for each link and day with clicks, for the range and filters on the page: day, short
  address, title, tags, owner, clicks and unique visitors. It is UTF-8 text, separated by commas; if your spreadsheet shows one
  column, import it and choose these. A cell that starts with `=`, `+`, `-` or `@` gets a `'` in front, so that it is not run. A
  very large file must finish within 30 seconds; if it does not, choose a shorter range or one tag.

## API

Your own programs can create, find, change and delete links, and read their figures and QR codes.

1. Open "Settings", choose "Create API key", enter a name, choose "Read and write", and create the key.
2. Copy the key. Penny shows it only once. Treat it like a password.
3. Put in the address of your Penny:

   ```sh
   PENNY=http://localhost:8080
   read -r KEY
   ```

   Then paste the key and press Enter, so that it does not end up in your shell's history.

4. Create a first link:

   ```sh
   curl "$PENNY/api/v1/links" -H "Authorization: Bearer $KEY" -d '{"destination": "https://www.example.com/"}'
   ```

   The answer is the new link. Its `short_url` is the short address, and its `id` is what the other requests need.

5. List your links, the newest first:

   ```sh
   curl "$PENNY/api/v1/links" -H "Authorization: Bearer $KEY"
   ```

- **Figures of all your links together**, with the 10 most clicked ones: `/api/v1/stats`. Add `?tag=newsletter` for the links with
  one tag, or `?range=7d` for another time than the last 30 days.
- **Everything else** is in the OpenAPI description at `/api/openapi.yaml`, which opens without a key. Many API tools can load it.
  It names the server `https://links.example.com`: replace that with the address of your Penny.
- **What a key reaches**: only the links of the person who created it, even if that person is an admin. A key can be limited to
  reading and can have a last day.
- **A user for each app**: add a user of its own for each app that you connect, and create the key as that user. Then each app
  reaches only its own links, and you can stop it without affecting anyone else.
- **Passwords and keys**: keys keep working after a password change and after "Log out everywhere". To stop a key, revoke it in the
  settings. Deactivating or removing a user stops their keys too.
- **Limit**: each key may make 120 requests in a minute. Beyond that, Penny answers with status 429, and the `Retry-After` header
  says how many seconds to wait. To choose another number, set `API_RATE_LIMIT` in `.env` and run
  `docker compose up -d` again. `docker compose restart` would keep the old number.
- **Behind a CDN**: see [docs/deployment.md](docs/deployment.md#cdn-settings-to-check) for the settings that the API needs.

## Development

You need Go 1.27 and Docker.

```sh
docker compose -f compose.test.yaml up -d --wait
export TEST_DATABASE_URL='postgres://postgres:postgres@127.0.0.1:55432/postgres?sslmode=disable'
go test ./...
```

After changing a file in `internal/db/queries` or `internal/db/migrations`, generate the database code again:

```sh
docker run --rm -v "$PWD:/src" -w /src sqlc/sqlc:1.31.1 generate
```

### Before merging

Nothing runs these checks for you. With the test database from above running, all of them must pass:

```sh
# Lint
docker run --rm -v "$PWD:/src" -w /src golangci/golangci-lint:v2.16.0 golangci-lint run

# Tests, with the race detector
docker run --rm --network penny-test_default -v "$PWD:/src" -w /src \
  -e TEST_DATABASE_URL='postgres://postgres:postgres@postgres:5432/postgres?sslmode=disable' golang:1.27 go test -race ./...

# The generated database code is up to date
docker run --rm -v "$PWD:/src" -w /src sqlc/sqlc:1.31.1 diff

# No secrets in the files or the history
docker run --rm -v "$PWD:/repo" ghcr.io/gitleaks/gitleaks:v8.30.1 git /repo --redact

# The image builds for both processor types
docker build --platform linux/amd64 .
docker build --platform linux/arm64 .
```

## Licence

[MIT](LICENSE)
