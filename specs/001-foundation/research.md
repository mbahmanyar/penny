# Research: Foundation

Versions were checked on 2026-12-21.

## Postgres version

- **Decision**: PostgreSQL 18, with the volume mounted at `/var/lib/postgresql`.
- **Rationale**: 19 is at its first release (19.0), while 18 has had seven fix releases. From 18 on, the official image
  keeps its data one directory higher than before.
- **Alternatives considered**: 19, which offers nothing Penny needs yet.

## Gin setup

- **Decision**: `gin.New()` in release mode, with our own logging and recovery. Turn off `RedirectTrailingSlash`,
  `RedirectFixedPath` and `ForwardedByClientIP`, and trust no proxies in Gin.
- **Rationale**: Gin's logger writes visitor addresses, its recovery can write request headers, and its redirects skip
  our middleware. Its proxy handling trusts everyone by default.
- **Alternatives considered**: `gin.Default()`, which breaks principle V.

## Password hashing

- **Decision**: argon2id with 19 MiB of memory, 2 passes, 1 thread, a 16-byte salt and a 32-byte key. Parameters are
  stored with the hash. At most 4 hashes run at once; others wait until the request is cancelled.
- **Rationale**: this is OWASP's recommended minimum and suits a small server. The cap stops a burst of sign-ins from
  using up its memory.
- **Alternatives considered**: bcrypt, which cuts passwords at 72 bytes and is not what the PRD asks for.

## Common passwords

- **Decision**: embed a public list of common passwords, reduced to those of 10 characters or more, and compare in
  lowercase. Record its source and licence beside the file.
- **Rationale**: works offline and adds no service. Shorter entries are already refused by length.
- **Alternatives considered**: an online breach check, which adds a third party to every password change.

## Tokens

- **Decision**: session, set-password and setup tokens are 32 random bytes, encoded for URLs. The database keeps the
  SHA-256 of the first two. The setup token is held only in memory and changes on every start.
- **Rationale**: tokens with 256 random bits need no slow hash.

## Sessions

- **Decision**: a cookie named `__Host-penny_session` on HTTPS and `penny_session` on plain HTTP. `HttpOnly`,
  `SameSite=Lax`, path `/`, 30 days. Expired rows are deleted at each sign-in.
- **Rationale**: the `__Host-` prefix stops other subdomains from planting a cookie. Cleaning up at sign-in avoids a
  background worker.
- **Race covered**: creating a session re-checks, in the same transaction, that the account is active and the password
  hash is still the one that was verified. A password reset during sign-in therefore cannot leave an old session behind.

## Forgery protection

- **Decision**: `http.CrossOriginProtection` from the standard library, with `BASE_URL` as a trusted origin. No GET
  request changes anything.
- **Rationale**: it checks `Sec-Fetch-Site`, then `Origin`, and needs no hidden form fields. `SameSite=Lax` is a second
  layer.
- **Alternatives considered**: form tokens, which add state and a field to every form.

## Never losing the last admin

- **Decision**: setup, demotion, deactivation and removal each take the same Postgres advisory lock for their
  transaction, then count active admins.
- **Rationale**: it handles two people acting at once, including at setup, where there is no row to lock yet.
- **Alternatives considered**: locking the admin rows, which does not cover setup; serializable transactions, which need
  retries.

## Sign-in limits

- **Decision**: failure times are kept in memory per email and address, and per address, over a sliding 15 minutes. An
  attempt is reserved before the password is checked and given back if it succeeds. Success also clears that email and
  address pair, but not the address count.
- **Rationale**: without the reservation, many parallel guesses would all pass the check first.
- **IPv6**: addresses are counted by their /64 block, because one connection usually controls a whole block.
- **Current password**: the check in settings uses the same limiter, so a stolen session cannot be used to guess the password.
- **Audit**: reaching a limit writes one entry per key per 15 minutes.
- **Same answer for everyone**: an unknown email, or an account without a password, is checked against a fixed dummy hash
  so it takes as long. A deactivated account is checked normally, then refused with the same message.

## Visitor address

- **Decision**: a small function of our own. If the connection is not from `TRUSTED_PROXIES`, use the connection address.
  Otherwise read the configured header from right to left and take the first address that is not trusted. An invalid or
  missing value falls back to the connection address.
- **Rationale**: one rule covers single-value headers such as `CF-Connecting-IP` and lists such as `X-Forwarded-For`.
- **Wrong settings**: a forwarding header that goes unused causes one warning per start, because the limits would otherwise treat
  all visitors as one.

## Compose and existing proxies

- **Decision**: Caddy is a profile that is off by default, and only it publishes ports 80 and 443. The app is published on
  `127.0.0.1:8080`, which can be changed. Penny's network has a fixed range, also changeable, so Caddy can be trusted by range.
- **Existing proxies**: a proxy on the server uses the published port. A proxy in a container, such as a hosting panel's, joins the
  app through a shared Docker network. The compose file sets no container names, so the panel can manage it.
- **Database name**: the app reaches Postgres as `penny-postgres`, because another project on a shared network may also have a
  service called `postgres`.
- **Alternatives considered**: a second compose file for Caddy, which makes every command longer.

## Privacy in logs

- **Decision**: a request log line has the method, route pattern, status, duration, a request ID and the user ID. It never
  has the address, full path, query, headers or form values.
- **Set-password links** contain a token in the path, so only the pattern `/set-password/:token` is logged. All pages send
  `Referrer-Policy: same-origin`, so other sites never see a path. The stricter `no-referrer` would make browsers send
  `Origin: null` with forms, and the forgery check would then refuse them on plain HTTP.
- **Go's server log** can include connection addresses, so it is discarded. Panics are logged by our own recovery.
- **Caddy**: access logs stay off, and request error logs, which contain addresses, are excluded.

## Pages and assets

- **Decision**: `html/template` with one layout, parsed at start-up. Forms submit normally and return with errors beside the
  fields. The only script is the copy button; without it, the link is a selectable field.
- **Content policy**: `default-src 'self'` with `frame-ancestors 'none'`, `object-src 'none'`, `base-uri 'none'` and
  `form-action 'self'`.
- **Accent colour**: served as a small stylesheet that sets CSS variables, since inline styles are blocked. Text on it is
  black or white, whichever has the higher contrast. One of the two always reaches 4.5:1.
- **Logo**: used only through `<img>`. The SVG response has its own policy that blocks scripts if it is opened directly.
- **Fonts**: the device's own, so there is no font file to ship.
- **Static files**: linked with a content hash and cached for a year. Every other page sends `no-store`.
- **htmx**: added in 002 with search and filters.

## Migrations

- **Decision**: golang-migrate runs embedded, forward-only SQL files before the server listens. Penny waits up to
  30 seconds for the database.
- **Rationale**: its database lock prevents two starts from migrating together, and a failed migration blocks the next start
  until someone looks.

## Tests

- **Decision**: `compose.test.yaml` starts Postgres, and `TEST_DATABASE_URL` points to it. Each test package creates its own
  database. If the variable is missing, the tests fail instead of being skipped.
- **Rationale**: a skipped database test looks the same as a passing one.
- **Alternatives considered**: testcontainers, a large dependency for one container.

## Checks and image

- **Decision**: golangci-lint, `go test -race`, `sqlc diff`, gitleaks over the full history, and an image build for amd64 and
  arm64 are run by hand in containers, with the commands in `README.md`. The maintainer chose not to use a CI service. The image is Alpine with a non-root user.
- **Rationale**: Go cross-compiles, so arm64 needs no emulation. Alpine includes `wget` for the container health check, so
  Penny needs no extra command for it.
- **Alternatives considered**: a distroless image, which would need a health check command inside Penny.
