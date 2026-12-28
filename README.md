# Penny

![Penny: short links on your own domain. The Go gopher holds a large copper coin on a chain.](docs/images/banner.png)

A small link shortener that you host yourself. It is for one person or a small team that manages marketing links next to an
existing website: short links on your own domain, which you can tag, print as QR codes and measure. It is one Go program and
Postgres, run with Docker Compose.

With Penny you can:

- create short links with random or chosen addresses, tags and UTM fields;
- let a link expire, protect it with a password, or disable it;
- download a QR code for print;
- see clicks, visitors, devices, referring sites and, with a CDN that reports them, countries, and download the figures as CSV;
- give others in your team an account of their own, with admins who see everyone's links;
- create links from your own programs through an API, or from an AI assistant.

On purpose, Penny leaves out:

- public registration and guest links: an admin adds each person;
- sending email: you pass on a set-password link yourself;
- teams, and roles other than admin and user;
- running more than one instance of the app;
- other languages: the interface is in English only.

Where to find the rest:

- [docs/deployment.md](docs/deployment.md): put Penny on a public server, back it up, restore it and update it.
- [CHANGELOG.md](CHANGELOG.md): what each version contains, and its known limits.
- [SECURITY.md](SECURITY.md): how to report a weakness privately.

## First run

You need Docker with Compose, and a copy of this repository. Run the commands in its folder.

1. Create your settings file:

   ```sh
   cp .env.example .env
   chmod 600 .env
   ```

   The second line keeps other accounts on the computer from reading the file, which will hold the database password. On Windows
   it changes nothing: in PowerShell, leave it out.

2. In `.env`, set `POSTGRES_PASSWORD` to a long value of letters and digits. For a first try on your own computer, keep
   `BASE_URL` as it is.

3. Start Penny:

   ```sh
   docker compose up -d --wait
   ```

   The first start builds Penny, which takes some minutes. If the build stops because `go.mod` needs a newer Go, your computer has
   an older `golang` image: run `docker compose build --pull`, and then this command again.

4. Find the setup token in the log:

   ```sh
   docker compose logs app
   ```

5. Open the address you set as `BASE_URL`, enter the token and create your admin account.
6. Create your first link on the Links page, and open its short address.

The token changes each time Penny starts, and stops working once an admin exists.

To put Penny on a public server, follow [docs/deployment.md](docs/deployment.md). It covers the reverse proxy that provides
HTTPS, hosting panels, CDNs and visitors' countries.

If port 8080 is taken, use another one, such as 8081, and set both of these in `.env`:

```sh
PUBLISH_ADDR=127.0.0.1:8081
BASE_URL=http://localhost:8081
```

Keep `127.0.0.1:` in front of the port: a port alone opens Penny to every network.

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
  from one place, Penny stops checking for up to 10 minutes. The same happens after 20 from one IPv6 /48 block, which often belongs
  to one person. Short passwords can still be guessed, longer ones are safer.
- **Campaigns**: give links the same tag to find them together, and fill in the UTM fields so that your website's analytics can tell
  where visitors came from.
- **Everyone's links**: admins can choose "All links" or a person on the Links page. They can open any link and disable or enable
  it, but only its owner edits or deletes it, even when the owner is another admin.
- **When someone leaves**: deactivate or remove them on the Users page. Their links keep working, and move to you, with their clicks,
  if you remove them.
- **Add someone**: on the Users page, add the person and send them the link that Penny shows. They choose their own password with it.
- **Forgotten password**: an admin creates a new link on the person's page. An open link stops working when that person's password
  or email changes. When an admin is deactivated, removed or demoted, all open links stop working.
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
  column, import it and choose these. A cell that starts with `=`, `+`, `-` or `@` gets a `'` in front, so that it is not run, and
  so does one of these signs after a `;`, a tab or a line break, where some spreadsheets start a new cell. A very large file must
  finish within 30 seconds; if it does not, choose a shorter range or one tag.
- **Many at once**: when many figures are read at the same time, Penny can ask you to try again in a moment. Links keep working.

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

## AI assistants

An AI assistant on your computer, such as Claude Desktop or Claude Code, can create links with UTM fields for you and tell you how
your links do. It starts Penny's connector, `penny mcp`, which talks to the API of your Penny. The connector is the same program as
the server, built as one file for your computer. It needs no Docker or database to run.

### Build the connector

You need Docker and a copy of this repository. Run the command for your system in the folder of the repository. It takes a few
minutes and puts one file into `bin`. If it stops because `go.mod` needs a newer Go, run `docker pull golang:1.27` and try again.

Windows, in PowerShell:

```powershell
docker run --rm -v "${PWD}:/src" -w /src -e CGO_ENABLED=0 -e GOOS=windows -e GOARCH=amd64 golang:1.27 go build -buildvcs=false -trimpath -o bin/penny.exe ./cmd/penny
```

macOS:

```sh
docker run --rm -v "$PWD:/src" -w /src -e CGO_ENABLED=0 -e GOOS=darwin -e GOARCH=arm64 golang:1.27 go build -buildvcs=false -trimpath -o bin/penny ./cmd/penny
```

Linux:

```sh
docker run --rm -v "$PWD:/src" -w /src -e CGO_ENABLED=0 -e GOOS=linux -e GOARCH=amd64 golang:1.27 go build -buildvcs=false -trimpath -o bin/penny ./cmd/penny
```

- **Another processor**: use `GOARCH=arm64` for Windows or Linux on ARM, and `GOARCH=amd64` for a Mac with an Intel processor.
- **For someone else**: the file holds no key and no address, so you can give it to others. macOS and Windows may warn about a file
  that someone else sent, because it is not signed. Open one only if you trust the sender.

### Connect an assistant

1. In Penny, open "Settings" and choose "Create API key". Choose "Read and write" if the assistant should create links. For figures
   and lists, "Read" is enough. Copy the key.
2. Tell the assistant how to start the connector. `PENNY_URL` is the address of your Penny, and `PENNY_API_KEY` is the key.

   **Claude Desktop and many others** read a file like this. Give the full path to the file that you built. On Windows, write `\\`
   for each `\` in it, as in `C:\\Tools\\penny.exe`.

   ```json
   {
     "mcpServers": {
       "penny": {
         "command": "/full/path/to/penny",
         "args": ["mcp"],
         "env": {
           "PENNY_URL": "https://links.example.com",
           "PENNY_API_KEY": "your key"
         }
       }
     }
   }
   ```

   If the file already has `mcpServers`, add only the part `penny` to it. Claude Desktop keeps the file here, and "Edit Config" in
   its developer settings opens it:

   | System | File |
   | --- | --- |
   | Windows | `%APPDATA%\Claude\claude_desktop_config.json` |
   | macOS | `~/Library/Application Support/Claude/claude_desktop_config.json` |
   | Linux | `~/.config/Claude/claude_desktop_config.json` |

   Then quit Claude Desktop completely and start it again.

   **Claude Code** has a command for it. A key that you type into a command ends up in your shell's history, so read it into a
   variable first. Run this line, paste the key and press Enter:

   ```sh
   read -r KEY
   ```

   In PowerShell, the line is `$KEY = Read-Host`. Then, in the same window:

   ```sh
   claude mcp add penny -e PENNY_URL=https://links.example.com -e "PENNY_API_KEY=$KEY" -s user -- /full/path/to/penny mcp
   ```

3. Ask for a first link.

### What you can ask

- "Make a link to https://www.example.com/sale for our summer sale. It goes into an Instagram story."
- "Make the same link for the newsletter and for a poster, and let them end on 31 August at 6 in the evening."
- "Which links with the tag newsletter are still active?"
- "How did the newsletter links do in November, and which was the best?"
- "Which countries and devices do the clicks on the poster link come from?"

The assistant works out the UTM fields from what you say, and shows you which ones it used. You can also name them yourself. If it
is not clear what a link is for, it should ask. It sees the same figures as the dashboard, for one link or for all your own links
together.

Everything else is done in the dashboard: changing, disabling and deleting links, link passwords, fallback addresses and QR codes.
That is also where you correct a wrong UTM field.

### Keep control

- **The key is in plain text** in the settings file of the assistant. Claude Code keeps it in `.claude.json` in your home folder.
  Do not share this file or put it into a repository.
- **A key for each assistant**: then you can revoke one without stopping the others. Choose "Read" where that is enough.
- **Let the assistant ask** before it creates a link. Most assistants can always allow single tools: do that only for those that
  read. Nothing can change or delete a link through the connector, but a short address that was used once is never free again.
- **What the assistant sees**: links, with titles and destinations, and their figures go to the assistant and to the company that
  provides it. The connector reaches only the links of the person who created the key, even if that person is an admin.

### If it does not work

If the connector does not start, it says why. Claude Desktop writes this to `mcp-server-penny.log` in its folder for logs.

`penny mcp` is not for typing into. If you start it yourself in a terminal, it complains about the two missing settings, which
shows that the file runs. With both set, it says nothing and only waits for an assistant, until you stop it with Ctrl+C.

- **The assistant cannot find or start the file**: check that the path is complete, and that the file was built for your system and
  processor.
- **`PENNY_URL is required`** or **`PENNY_API_KEY is required`**: the setting is missing under `env`, or its name is misspelled.
- **`PENNY_URL must be the https address of your Penny without a path`**: enter only `https://` and the domain, without `/app` or
  anything else after it.
- **`PENNY_URL must start with https://`**: `http://` works only for a Penny on the same computer, such as `http://localhost:8080`.
  In a home or office network, Penny needs HTTPS too.
- **`PENNY_API_KEY is not a complete Penny key`**: copy the whole key, with `penny_` at the start. If you no longer have it, create
  a new one.

If the assistant starts but a request fails, it tells you the reason:

- **Penny did not accept the key**: look under "Settings" in Penny whether the key is still there and not expired. If in doubt,
  create a new one.
- **The key may only read**: create one with "Read and write".
- **Penny could not be reached**: open the address in your browser. An error such as 502 there means that Penny is stopped behind its
  HTTPS proxy or CDN. If the page works, a firewall may be stopping the connector. The connector always connects directly and
  ignores `HTTPS_PROXY`, so you cannot use it on a network that requires a proxy.
- **The certificate is not valid**: your browser usually warns about it too. Correct it on the server. The connector accepts no
  invalid one.
- **Something other than Penny answered**: check the address for a redirect, such as one from `www`. A CDN may also be asking
  programs to prove that they are a browser. See [docs/deployment.md](docs/deployment.md#cdn-settings-to-check).
- **It is not known whether the link was created**: look in the dashboard before you try again. If this happens every time, Penny may
  be stopped behind its HTTPS proxy or CDN. Open the address in your browser to see.
- **Too many requests**: wait as long as it says. The limit is that of the [API](#api), and counts for each key.

## Versions

A version number such as `1.2.3` follows semantic versioning. It is a promise about your short links, your settings, the API under
`/api/v1` and the tools of the connector:

- **A new second or third number**, such as 1.3.0 or 1.2.4, is a safe update: what works keeps working, and you have nothing to
  change by hand.
- **A new first number**, such as 2.0.0, means that the update needs manual work, or that something no longer works the same.

[CHANGELOG.md](CHANGELOG.md) says what each version changes. [Updating](docs/deployment.md#updating) shows how to move to a newer
version, with a backup first, and how to go back.

## Development

You need Go 1.27.5 or newer, and Docker. An older `golang` image on your computer refuses to build Penny, so fetch the current ones
first:

```sh
docker pull golang:1.27
docker pull golang:1.27-alpine
```

```sh
docker compose -f compose.test.yaml up -d --wait
export TEST_DATABASE_URL='postgres://postgres:postgres@127.0.0.1:55432/postgres?sslmode=disable'
go test ./...
```

After changing a file in `internal/db/queries` or `internal/db/migrations`, generate the database code again:

```sh
docker run --rm -v "$PWD:/src" -w /src sqlc/sqlc:1.31.1@sha256:70f53171d27b2424e9358869975455a6e955a5aa8e58a998a270a6e34e525537 generate
```

### Load test

This command shows whether redirects are fast enough and whether clicks get lost:

```sh
sh loadtest/run.sh
```

It starts a Penny of its own with the size of a small server, one processor core and 1 GB of memory, and fills it with 10,000 links
and 1 million clicks. Then it sends 100 visitors per second for 10 minutes, and stops and starts Penny under the same load. While
Penny is away, visitors may get no answer, but never a wrong one, and at the end every link must work again. The test reports the
times, the failures and the clicks, ends with `result PASSED` or `result FAILED`, and exits with an error if it missed a target.

- **You need** Docker, a POSIX shell (Git Bash on Windows) and at least 2 processor cores. It takes about 12 minutes. Run nothing
  else meanwhile, because other work makes the times worse.
- **It keeps to itself**: its project is `penny-load`, with its own network, volumes and settings (`loadtest/test.env` in place
  of `.env`), and no published port. When it ends, also by Ctrl+C or a failure, it removes its containers and volumes.
- **A quick look**: `LOAD_SECONDS=60 sh loadtest/run.sh` measures for 60 seconds. Less than 600 does not count for a release.
- **On another server**, run the same command there, in a copy of this repository. Never do that on a server in use: the test takes
  a whole processor core.

### Before merging

With the test database from above running, all of these checks must pass. CI repeats them on every push and pull request, and
once a week the checks for known weaknesses. Its commands are in [.github/workflows/checks.yml](.github/workflows/checks.yml):
change them there and here together.

```sh
# Lint
docker run --rm -v "$PWD:/src" -w /src golangci/golangci-lint:v2.16.0@sha256:8e228091f8898f4c47250baee41ec2a45efe3a4e8d34872a3d041b05ce86ff93 golangci-lint run

# Tests, with the race detector
docker run --rm --network penny-test_default -v "$PWD:/src" -w /src \
  -e TEST_DATABASE_URL='postgres://postgres:postgres@postgres:5432/postgres?sslmode=disable' golang:1.27 go test -race ./...

# The generated database code is up to date
docker run --rm -v "$PWD:/src" -w /src sqlc/sqlc:1.31.1@sha256:70f53171d27b2424e9358869975455a6e955a5aa8e58a998a270a6e34e525537 diff

# The backup script
docker run --rm -v "$PWD:/src" -w /src alpine:3.25 sh scripts/backup_test.sh

# No secrets in the files or the history
docker run --rm -v "$PWD:/repo" ghcr.io/gitleaks/gitleaks:v8.30.1@sha256:c00b6bd0aeb3071cbcb79009cb16a60dd9e0a7c60e2be9ab65d25e6bc8abbb7f git /repo --redact

# No known weakness in the code's libraries
docker run --rm -v "$PWD:/src" -w /src golang:1.27 go run golang.org/x/vuln/cmd/govulncheck@v1.11.0 ./...

# No known weakness in the images, as far as a correction exists. Accepted findings are in .grype.yaml.
# The first run downloads Grype's database, which takes some minutes; the volume penny-grype keeps it.
docker build --pull -t penny:check .
docker pull postgres:18-alpine
mkdir -p dist
docker save -o dist/penny.tar penny:check
docker save -o dist/postgres.tar postgres:18-alpine
docker run --rm -v "$PWD:/src" -w /src -v penny-grype:/db -e GRYPE_DB_CACHE_DIR=/db anchore/grype:v0.124.0@sha256:4a04a5aa499cf7b31034a7a64adc098d642ab35b76535db878503dfacf8e9a77 \
  docker-archive:dist/penny.tar --only-fixed --fail-on negligible -c .grype.yaml
docker run --rm -v "$PWD:/src" -w /src -v penny-grype:/db -e GRYPE_DB_CACHE_DIR=/db anchore/grype:v0.124.0@sha256:4a04a5aa499cf7b31034a7a64adc098d642ab35b76535db878503dfacf8e9a77 \
  docker-archive:dist/postgres.tar --only-fixed --fail-on negligible -c .grype.yaml

# The image builds for both processor types
docker build --platform linux/amd64 .
docker build --platform linux/arm64 .
```

## Licence

[MIT](LICENSE)

## Credits

The Go gopher in the banner was designed by [Renee French](https://reneefrench.blogspot.com/) and is licensed under
[CC BY 4.0](https://creativecommons.org/licenses/by/4.0/). The banner shows a changed version of it, made with an AI image generator.
