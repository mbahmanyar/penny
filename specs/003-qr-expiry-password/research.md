# Research: QR codes, expiry and link passwords

Versions were checked on 2026-12-22. The QR and time zone findings below were tried in a scratch program before they were written
down.

## QR encoding

- **Decision**: `github.com/boombuler/barcode/qr` 1.2.0 encodes the text at level M in automatic mode and returns one square per
  module. Penny draws the images itself.
- **Rationale**: it tries all 8 masks and keeps the one with the lowest penalty, as the QR standard describes. It is MIT licensed,
  has no dependencies of its own and was released on 2026-12-16.
- **Checked**: codes for addresses of 32 to 138 characters, among them the longest slug on a 60-character host, were decoded
  correctly by gozxing at 256, 512 and 1,024 pixels. The largest needed 49 modules, which still gives 4 pixels per module at 256.
- **Alternatives considered**: `rsc.io/qr`, last released in 2018, which always uses mask 0 (its code says "TODO: Pick appropriate
  mask"); `skip2/go-qrcode`, unchanged since 2020; `yeqown/go-qrcode`, which brings image and font code that Penny does not need.

## Drawing the images

- **Content**: `BASE_URL`, `/`, the slug and `?src=qr`. Nothing else about the link is read, so edits never change the code.
- **PNG**: exactly 256, 512 or 1,024 pixels on each side. Each module gets the same whole number of pixels, at most what leaves a
  margin of 4 modules, and the code is centred. The image has a two-colour palette, written by `image/png`.
- **SVG**: a `viewBox` of the module count plus the margin, a white rectangle, and one black `path` made of horizontal runs, with
  `shape-rendering="crispEdges"`. It scales to any print size.
- **Colours**: black on white in every theme. The image carries its own white margin, so it also reads on a dark page.
- **Rationale**: a fixed size per format and whole pixels per module keep edges sharp, which readers depend on.

## The print warning

- **Decision**: the link page warns when `BASE_URL` is not HTTPS, or its host is `localhost` or ends in `.localhost`, has no dot,
  ends in `.local`, `.internal`, `.lan` or `.home.arpa`, or is an IP address that is loopback, private, link-local, unspecified or in
  `100.64.0.0/10`.
- **Rationale**: these are the addresses that a phone outside the network cannot reach. Downloading stays possible for testing.

## Reading codes back in tests

- **Decision**: `github.com/makiuchi-d/gozxing` 0.1.1, a port of ZXing, in tests only. A test encodes the shortest and longest slug in
  every format and size, decodes the PNGs, and compares the text exactly. SVGs are checked to contain the same module grid.
- **Second reader**: a phone, by hand, as in [quickstart.md](quickstart.md). Two automated readers would add a dependency for little
  extra assurance.

## Instance time zone

- **Decision**: `TIMEZONE` holds an IANA name such as `Europe/Berlin`, default `UTC`. It is loaded with `time.LoadLocation`, and
  `Local` is refused, because Go accepts it and it would depend on the container.
- **Zone data**: the image is Alpine without `tzdata`, so `cmd/penny` imports `time/tzdata`. That adds about 450 KB to the binary.
- **Times are stored in UTC** as `timestamptz`, to the minute. Changing the zone changes how they are shown, not when links expire.
- **Shown** as "3 Jan 2027, 18:00 (Europe/Berlin)". Creation dates in the list also use the zone from now on.

## Entering an expiry

- **Decision**: a `datetime-local` field with `step="60"`, labelled with the zone name. Its value has the form `2006-01-02T15:04`.
- **Skipped times**: if the parsed time, shown again, differs from what was typed, the time does not exist on that day, and it is
  refused with a message.
- **Repeated times**: Go may return either occurrence, so Penny checks whether the same text also fits one hour earlier (or by the
  size of the change) and takes the earlier one.
- **Checked**: for every 10 minutes of 2026 in `Europe/Berlin`, `America/New_York` and `Australia/Lord_Howe` (which changes by 30
  minutes), the rule agreed with a brute-force search for the earliest matching moment.
- **Unchanged expiry**: the edit form shows the stored time in the current zone. If the submitted text is the same, the stored
  moment is kept without checks. Only a new or changed time must lie in the future. This keeps expired links editable, also after a
  change of zone or across a clock change.

## Expired status

- **Decision**: not stored. A link is expired when `expires_at <= now` and it is not disabled. The list query takes `now` as a
  parameter, so tests can fix the time.
- **Fallback addresses** go through the same check as destinations, including the own-host rule, and through `destination.Final`
  without UTM fields, so they are encoded in the same way.

## Link passwords

- **Rules**: 4 to 128 characters, counted as characters; valid UTF-8 without control characters; stored exactly as typed. No list of
  common passwords, since these are meant to be passed on.
- **Hashing**: argon2id with the parameters of 001. The hasher moves to `internal/password`. Links get their own instance with 2 slots,
  sign-in keeps 4, so link guesses cannot hold up sign-in. Hashing a new password happens before the transaction that saves it.
- **Edit form**: a text field, so that the owner sees what they will pass on, with `autocomplete="off"`. It is empty when the form
  opens. A checkbox removes the current password; with both a new password and the checkbox, the form asks to choose one.

## Unlock proof

- **Decision**: a cookie per link that holds an expiry time and an HMAC-SHA256 over the slug and that time. The key is the link's
  stored password hash.
- **Rationale**: the stored hash contains a random salt that visitors never see, so they cannot make a proof for another time or
  link. A new password has a new salt, so every earlier proof stops working (FR-016). The server keeps nothing, and a restart
  changes nothing.
- **Cookie**: name `penny_unlock_<slug>`, with the `__Host-` prefix on HTTPS; path `/`; `HttpOnly`; `SameSite=Lax`, so that it is sent
  when someone follows the link from another site; `Secure` when `BASE_URL` is HTTPS; `Max-Age` 24 hours. Its value is never logged.
- **Checking** costs one HMAC, not a password hash, so visitors who unlocked a link are as fast as any other.
- **Alternatives considered**: a new secret setting for signing, which an operator could lose or leak and which would need rotating; a
  table of unlocks, which would store something for every visitor.

## Limit on wrong passwords

- **Decision**: the limiter moves to `internal/attempts` and takes a window and a list of keys with their limits. Sign-in keeps
  "5 per email and address, 20 per address in 15 minutes". Links use one key, link ID and address block, with 5 in 10 minutes.
- **As in 001**: a try is reserved before the password is checked, so guesses sent at once cannot pass together; an IPv6 /64 counts
  as one address; entries live in memory only. A right password does not clear the count, since someone who knows it is not limited
  by the count anyway.
- **Not counted**: an empty password, a try that ended before a password was checked, and a database error.

## Password page

- **Status**: 200 for the page, also for `HEAD`. 422 after a wrong or empty password, 429 with `Retry-After` at the limit, 303 to the
  destination after the right one.
- **Form**: `method="post"` without `action`, so it posts to the address the visitor opened, query included. 004 can then see
  `?src=qr` after the password.
- **Content policy**: Chrome applies `form-action` to every redirect that follows a form. This page alone sends
  `form-action 'self' http: https:`. It contains no text from the link, so the wider rule gives an attacker nothing to use.
- **Forgery**: 001's cross-origin check applies to `POST /{slug}` on every host, using `Sec-Fetch-Site` or `Origin`.
- **Referrer**: the page has Penny's usual `same-origin` policy, so the destination sees no referrer after a password. This is the
  assumption in the spec.

## Link page and landing

- **Decision**: `GET /app/links/{id}` shows the short address, status, expiry, fallback address, whether a password is set, the final
  address, tags, owner and the QR code, with Edit, Disable or Enable, and Delete. Creating and saving end there with a message.
- **QR on the page**: an `<img>` of the SVG at 256 CSS pixels, with alternative text naming the address it contains.
- **Downloads**: links to `/app/links/{id}/qr` with `format` and `size`, and `download=1` for a file name such as
  `summer-sale-qr-512.png`.

## Speed check

- **Decision**: as in 002, vegeta 12.13.0 at 100 redirects per second for 30 seconds. At the same time, a second vegeta sends 20 wrong
  passwords per second with a different `X-Forwarded-For` each, with Penny set to trust the Docker network, so that each one is hashed.
