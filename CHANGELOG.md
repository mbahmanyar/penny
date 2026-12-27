# Changelog

What changed in each version of Penny, the newest first. The [README](README.md#versions) says what a version number promises.

## 1.0.0 (not released yet)

The first version.

### Before you update

This is for a Penny that you run already. Make these changes while your older version is still running. The steps are in
[Updating](docs/deployment.md#before-updating-to-100).

- **The supplied HTTPS proxy (Caddy) is removed**, and with it `COMPOSE_PROFILES=caddy`. Have a reverse proxy of your own ready,
  or nothing provides HTTPS after the update.
- **`PROXY_PROVIDER` allows only `none` and `cloudflare`.** With another value, Penny refuses to start. Another CDN works by naming
  its header in `CLIENT_IP_HEADER`.
- **A database password with a `@` or a `/` in it is refused** at the start, with a message that does not show it. Under Docker
  Compose, Penny could not reach its database with such a password before either, so a running Penny needs no change. If you give
  Penny a `DATABASE_URL` of your own, it must now name a user and a host.
- **Run `chmod 600 .env`**, so that other accounts on the server cannot read the database password.
- **Write `PUBLISH_ADDR` with `127.0.0.1:` in front of the port.** A port alone, such as `8081`, opens Penny to every network.
- **Build with `docker compose build --pull`.** Penny needs a newer Go than an older `golang` image on your server may have, and
  the build then stops.

### What is in it

- **Accounts**: the first admin is set up with a token from the log. Admins add users and pass on set-password links. People log in
  with email and password, and wrong passwords are limited.
- **Short links**: random or chosen addresses, tags and UTM fields, expiry with a fallback address, link passwords, disabling and
  deleting. A short address that was used once is never used again. Admins see every link and can disable it.
- **QR codes** as PNG or SVG.
- **Click figures** for each link and for all links together, with CSV download. No visitor address is stored.
- **An API** under `/api/v1`, described at `/api/openapi.yaml`.
- **A connector for AI assistants**, `penny mcp`, which creates links and reads figures.
- **Backups**: a script that saves the database, checks the file and copies it to another machine, with steps to restore it.
- **Running it**: Docker Compose with Postgres, behind your own reverse proxy or CDN.

### What the security review changed

The whole of Penny was reviewed before this version. Compared with earlier states of it, this now holds:

- An open set-password link stops working when the person's password or email changes, or when the person is deactivated or
  removed. When an admin is deactivated, removed or demoted, every open set-password link stops working, because Penny does not
  record who made one. Create new ones where they are needed.
- Wrong passwords are also counted for a whole IPv6 /48 block: at most 60 failed logins in 15 minutes, and 20 wrong passwords for
  one protected link in 10 minutes. The limits for IPv4 are as before.
- In CSV files, a text that a spreadsheet could run as a formula gets a `'` in front. Programs that read these files see it too.
- Texts of links, addresses and names with invisible characters that change the direction of text are refused.
- After a login, Penny leads only to pages of its dashboard. A login or password change that takes longer than 10 seconds ends with
  an error.
- The API checks a key once the whole request has arrived, so a request that is still being sent when its key is revoked changes
  nothing.
- Figures use at most half of the database connections, so that they do not hold up redirects. When many are read at once, a page,
  CSV download or API request for figures can ask you to try again in a moment (status 503). A large CSV file needs little memory.
- Docker keeps at most three log files of 10 MB for each container, and Postgres does not log the values of rows.

### Known limits

- The release is the source code. There are no ready-made downloads and no published server image: you build them yourself.
- No Google sign-in.
- One app instance, and the interface is in English only.
- On one processor core, 95% of redirects take a little longer than 20 ms while very large CSV files are made, or while many
  statistics pages are opened and left at once, and some of those pages then ask to try again. A download that takes longer than 30
  seconds is cut off.
- The security review accepted three points of low rating: Penny's database user has all rights in its own database server, an
  admin who loses that role at the very same moment can still finish switching one link on or off, and the names of websites that
  visitors came from can reach an AI assistant. The reasons are in the
  [report](specs/009-release/results/security-review.md#accepted).
- The images of Alpine and Postgres have published weaknesses for which no renewed image existed at the time of writing. None can
  be reached in Penny's setup. [.grype.yaml](.grype.yaml) names each with its reason.
