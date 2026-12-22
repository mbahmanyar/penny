# Penny

A small link shortener that you host yourself: one Go program and Postgres, run with Docker Compose.

Penny is being built step by step. So far it has accounts and short links: random or custom addresses, tags, UTM fields, an
overview for admins who can stop any link, QR codes for print, links that expire, and links with a password. Click statistics come next. See
[docs/prd.md](docs/prd.md) for what is planned.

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
already has one (such as Dokploy) and CDNs.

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
- **When someone leaves**: deactivate or remove them on the Users page. Their links keep working, and move to you if you remove them.
- **Add someone**: on the Users page, add the person and send them the link that Penny shows. They choose their own password with it.
- **Forgotten password**: an admin creates a new link on the person's page.
- **No admin can log in**: run this on the server, and open the link that it prints.

  ```sh
  docker compose exec app penny admin reset-password name@example.com
  ```

- **The bare domain**: `ROOT_REDIRECT_URL` in `.env` sends people who open it to your main website instead of the dashboard.
- **Your brand**: set a colour and a logo in `.env`. See `.env.example`.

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
