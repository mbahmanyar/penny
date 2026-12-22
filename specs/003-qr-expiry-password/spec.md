# Feature Specification: QR codes, expiry and link passwords

**Feature Branch**: `feature/003-qr-expiry-password`

**Created**: 2026-12-22

**Status**: Draft

**Input**: User description: "003". Scope taken from `docs/prd.md`: milestone 3 (QR, expiry and password), sections D
and E, with the redirect checks 3 and 4 of section C and the "expired" status of section B.

This feature lets people print a link as a QR code, end it at a set time, and protect it with a password. The terms
**visitor**, **user**, **admin**, **operator**, **owner** and **slug** mean the same as in [002](../002-links/spec.md).
In addition, a link's **fallback address** is where visitors go once it has expired, and a visitor has **unlocked** a
link when they have entered its password.

Click counts, including how many visits came from a QR code, arrive in 004.

## Clarifications

### Session 2026-12-22

- Q: Where should a person land after creating or saving a link? → A: On the link's page, which has the short address, QR code, status, Disable and Delete. The edit form holds only the fields.
- Q: Can a fallback address be saved on a link without an expiry? → A: Yes. It is kept, and Penny says that it has no effect until an expiry is set.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Put a link on paper (Priority: P1)

A marketer opens a link's page, sees its QR code, and downloads it in the format the printer needs. Whoever scans it
arrives at the destination, even after the destination has been changed.

**Why this priority**: Print is where a short link is worth most and a mistake costs most. It needs nothing else from
this feature.

**Independent Test**: Download one link's code in every format and size, and read each with a phone and with a second
QR reader. Then change the destination and scan the first download again.

**Acceptance Scenarios**:

1. **Given** the link `summer-sale` on `https://links.example.com`, **When** its owner opens the link's page, **Then**
   they see a QR code that reads as exactly `https://links.example.com/summer-sale?src=qr`.
2. **Given** the link's page, **When** the owner downloads the code, **Then** they can choose PNG at 256, 512 or 1,024
   pixels, or SVG, and the file name contains the slug.
3. **Given** a downloaded code, **When** the owner changes the link's destination, title, tags, expiry or password,
   **Then** the code offered on the page is still the same, and the downloaded one leads to the new destination.
4. **Given** Penny's configured address is not HTTPS or is a local one, **When** anyone opens a link's page, **Then** it
   warns not to print the code and says why. The code can still be downloaded for testing.
5. **Given** a link owned by someone else, **When** a user asks for its page or its code, **Then** the answer is the
   same as for a link that does not exist. An admin gets both.
6. **Given** the create or edit form, **When** the user saves it successfully, **Then** they land on the link's page, with
   the short address ready to copy and the QR code in view. They can edit, disable, enable or delete the link from there.

---

### User Story 2 - End a link on time (Priority: P2)

A user sets the date and time at which an offer ends. From then on, visitors go to a fallback address, such as the
page with current offers, or see that the link is no longer available.

**Why this priority**: It keeps old campaigns from leading to dead offers. Without it, a user can still disable the
link by hand.

**Independent Test**: Create one link with a fallback address and one without, both expiring soon. Open them before
and after that moment, then move the expiry later and open them again.

**Acceptance Scenarios**:

1. **Given** a link that expires at 18:00, **When** a visitor opens it before 18:00, **Then** they arrive at the
   destination. **When** they open it at 18:00 or later, **Then** they do not.
2. **Given** an expired link with a fallback address, **When** a visitor opens it, **Then** they arrive at exactly that
   address, without the link's UTM fields.
3. **Given** an expired link without a fallback address, **When** a visitor opens it, **Then** they get a page saying the
   link is no longer available.
4. **Given** an expired link, **When** its owner moves the expiry to a later time or removes it, **Then** the very next
   visitor arrives at the destination.
5. **Given** the configured time zone is `Europe/Berlin`, **When** a user enters or views an expiry, **Then** the time
   is in that zone, and the zone is named next to it.
6. **Given** a fallback address that would be refused as a destination, **When** the user saves, **Then** it is refused
   with the same message, next to its own field.
7. **Given** an expiry in the past, **When** the user sets it, **Then** it is refused with a clear message. **When** they
   change only the title of a link that has already expired, **Then** it is saved.
8. **Given** active, disabled and expired links, **When** the user filters the list by "expired", **Then** only expired
   ones remain, and their status says so.
9. **Given** a link with a fallback address and no expiry, **When** the user saves it, **Then** both the form and the link's
   page say that the fallback address has no effect until an expiry is set, and visitors arrive at the destination.

---

### User Story 3 - Share a link with a password (Priority: P2)

A user protects a link with a password and tells it to the people it is meant for. A visitor enters it once and is not
asked again that day.

**Why this priority**: It suits previews, price lists and partner material, but most marketing links are public.

**Independent Test**: Protect a link, open it in a browser that is not signed in, enter a wrong and then the right
password, and open it again. Then change the password and open it once more.

**Acceptance Scenarios**:

1. **Given** a link with a password, **When** a visitor opens it, **Then** they get a page that asks for the password
   and reveals neither the destination, the title nor the owner.
2. **Given** that page, **When** they enter the right password, **Then** they arrive at the destination with its UTM
   fields. **When** they open the link again in the same browser within 24 hours, **Then** they are not asked.
3. **Given** that page, **When** they enter a wrong password, **Then** they are told so and can try again.
4. **Given** 5 wrong tries for one link from one address within 10 minutes, **When** another try comes from there,
   **Then** it is refused, even with the right password, and the page says when to try again. Visitors from other
   addresses, and other links, are not affected.
5. **Given** a visitor who unlocked a link, **When** its owner changes the password, **Then** the visitor's next visit
   asks for the new one.
6. **Given** a visitor who unlocked one link, **When** they open another protected link, **Then** they are asked for its
   password, even if the two passwords are the same.
7. **Given** a link with a password, **When** its owner or an admin opens the edit form, **Then** it says that a password
   is set, but never shows it. They can replace it, remove it, or save other changes without touching it.
8. **Given** a link with a password, **When** its owner removes the password, **Then** the very next visitor arrives at
   the destination without being asked.

---

### User Story 4 - Combine them without surprises (Priority: P3)

Links can be disabled, expired and protected in any combination, and belong to people who leave. Visitors and owners
always get the same predictable result.

**Why this priority**: The combinations are rarer than each part, but a wrong order could reveal or break a link.

**Independent Test**: Go through every combination of disabled, expired, fallback address and password, and compare
the result with FR-019. Then remove a user who owns such links and repeat.

**Acceptance Scenarios**:

1. **Given** a link that is both disabled and expired and has a fallback address, **When** a visitor opens it, **Then**
   it is no longer available, and the list shows it as disabled.
2. **Given** an expired link with a password and a fallback address, **When** a visitor opens it, **Then** they go to the
   fallback address without being asked for the password.
3. **Given** a visitor has the password page open, **When** the link is disabled, deleted or expires before they submit
   the right password, **Then** they get the answer for its new state, not the destination.
4. **Given** a user with protected and expiring links, **When** an admin removes the user, **Then** the links move with
   their expiry, fallback address and password unchanged, and the same password still works.
5. **Given** another user's link, **When** an admin changes its expiry, fallback address or password, **Then** the audit
   log holds an entry as for any other edit, without the password or any address.

### Edge Cases

- **The longest allowed slug at the smallest PNG size**: the code still reads reliably.
- **A code is scanned after the domain has changed**: it works for as long as the old domain reaches the server.
  Codes made after the change use the new one.
- **The link is opened in another letter case**, such as `/AbC` after unlocking `/abc`: it counts as unlocked.
- **The visitor's browser refuses cookies**: the right password still leads to the destination, but they are asked
  every time.
- **Someone copies or alters the browser's proof of having unlocked a link**: an altered one, or one from another link,
  is worthless.
- **A visitor sends many guesses at once**: no more than 5 are checked.
- **Many people behind one shared address**: they share the limit for that link. This is accepted.
- **Many visitors enter passwords at the same time**: other links keep redirecting as fast as before.
- **Penny restarts**: visitors who unlocked a link are not asked again. Counts of wrong tries start over.
- **The clocks change**: a time that is skipped is refused with a message. A time that occurs twice means the first.
- **The operator changes the time zone**: links still expire at the same moment, which is now shown in the new zone.
- **The expiry passes while the list is open**: the status is right after the next load.
- **A form with a password has an error in another field**: everything is kept except the typed password, and the form
  says to enter it again.
- **A link preview or `HEAD` request reaches a protected link**: it gets the password page's answer and learns nothing
  about the destination.
- **The database is unavailable when a password is submitted**: the visitor sees a temporary error, and the try does not
  count.

## Requirements *(mandatory)*

### Functional Requirements

**QR codes**

- **FR-001**: Each link that is not deleted MUST have a page in the dashboard, reachable from its row in the list, that
  shows its short address with a copy button, its settings, its status and its QR code. It MUST also offer to edit, disable,
  enable and delete the link; the edit form holds only the fields. Disabling from the list stays possible, as in 002.
- **FR-028**: After creating or saving a link, the person MUST land on that link's page. This replaces the return to the
  edit form in 002.
- **FR-002**: The QR code MUST contain exactly the configured address of Penny, the slug in lowercase and `?src=qr`.
  Nothing else about the link may influence it.
- **FR-003**: The code MUST be available as PNG with 256, 512 or 1,024 pixels on each side, and as SVG. It MUST be black
  on white in light and dark mode, with error correction level M and the empty margin that readers need.
- **FR-004**: The link's page MUST warn not to print the code when Penny's configured address is not HTTPS, or is
  `localhost` or an address that only works inside a private network. Downloading MUST remain possible.
- **FR-005**: The permissions of 002 MUST apply to the link's page and its code: owners and admins only, and for anyone
  else the same answer as for a link that does not exist.

**Expiry**

- **FR-006**: A link MAY have an expiry with date and time, to the minute. From that moment on, it is expired.
- **FR-007**: Expiry times MUST be entered and shown in the instance time zone, with its name next to them.
- **FR-008**: The operator MUST be able to set the instance time zone. The default is UTC, and an unknown zone MUST
  stop startup as for other settings. Changing it MUST NOT change the moment at which any link expires.
- **FR-009**: Setting an expiry that is not in the future MUST be refused. An expiry that has already passed MUST NOT stop
  other changes to the link.
- **FR-010**: A link MAY have a fallback address, under the same rules as a destination. It MUST be used exactly as
  entered, without UTM fields. It MAY be saved without an expiry; the form and the link's page MUST then say that it has
  no effect until one is set.
- **FR-011**: The list MUST show when a link expires, and "expired" as a third status that can also be filtered by. A link
  that is both disabled and expired counts as disabled only.

**Link passwords**

- **FR-012**: A link MAY have a password of 4 to 128 characters. Any characters are allowed, and letter case and spaces
  count.
- **FR-013**: A link password MUST be stored only in hashed form. It MUST NOT be shown to anyone after it is saved, and
  MUST NOT appear in logs or the audit log.
- **FR-014**: The owner and admins MUST be able to set, replace and remove a link's password. The edit form and the list
  MUST show whether one is set. Leaving the password field empty MUST keep the current one.
- **FR-015**: The right password MUST lead straight to the destination and unlock that link, and only that link, in that
  browser for 24 hours from then. The proof kept in the browser MUST NOT contain the password, MUST NOT be forgeable or
  readable by scripts, and MUST be sent only over HTTPS when the configured address is HTTPS.
- **FR-016**: Setting a new password MUST end every earlier unlock of that link.
- **FR-017**: Wrong passwords MUST be limited to 5 per link and visitor address in 10 minutes. For IPv6, a /64 block counts
  as one address. While the limit is reached, no password is checked. Visitor addresses MUST be kept in memory only.
- **FR-018**: The password page MUST NOT reveal the link's destination, title or owner, and MUST NOT point to the
  dashboard. It MUST work on every host that reaches the server, and its form MUST be protected against forgery from
  other sites.

**Redirects**

- **FR-019**: Opening a short address MUST now check in this order:
  1. No such link, or deleted: "not found" (404).
  2. Disabled: "no longer available" (410).
  3. Expired: a temporary redirect to the fallback address, or "no longer available" (410) if there is none.
  4. Password set and not unlocked: the password page.
  5. Otherwise: a temporary redirect to the destination with its UTM fields.
- **FR-020**: Submitting a password MUST go through the same checks in the same order, so that a right password never
  opens a link that is deleted, disabled or expired.
- **FR-021**: The rules of 002 for short addresses MUST also hold for password pages, submitted passwords and fallback
  redirects: never stored by browsers or CDNs, the same answer to `HEAD`, and no slug or address in the server log.
- **FR-022**: Opening a short address MUST NOT set a cookie, except when the right password is entered.

**Links in general**

- **FR-023**: Expiry, fallback address and password MUST be available when creating and when editing a link, and a change
  MUST apply to the next visitor. Existing links MUST keep working unchanged, with none of the three set.
- **FR-024**: When a user is removed, expiry, fallback address and password MUST move with the link unchanged.
- **FR-025**: An admin's change to any of the three on another person's link MUST be recorded as an edit, as in 002. The
  entry MUST NOT contain the fallback address.

**Quality**

- **FR-026**: Automated tests MUST cover the full redirect order, expiry at the exact moment, time zone conversion, link
  passwords and their limit, the end of an unlock, permissions for QR codes, and the content of the codes as read back
  from the image. Those that depend on the database MUST use a real one.
- **FR-027**: New pages, the password page included, MUST follow the shared style, form error, keyboard, phone and
  security rules of 001.

### Key Entities

- **Link** (from 002): now also has an optional expiry, an optional fallback address and an optional password. "Expired"
  follows from the expiry and the current time; it is not set by anyone.
- **Unlock**: one browser's proof that it gave the right password for one link. Lasts 24 hours, or until the password
  changes. It lives only in the visitor's browser.
- **QR code**: a picture of a link's short address, made when asked for and not kept.
- **Instance time zone**: one setting for the whole installation, used to enter and show times.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: A user goes from the list of links to a downloaded QR code in under 15 seconds.
- **SC-002**: Every format and size, with the shortest and the longest allowed slug, is read correctly by at least two
  independent QR readers.
- **SC-003**: A code downloaded before any series of edits to its link leads to the current destination afterwards, in
  every test.
- **SC-004**: No visit at or after the expiry reaches the destination, and no visit before it is turned away for having
  expired.
- **SC-005**: All combinations of deleted, disabled, expired, fallback address and password give the result in FR-019.
- **SC-006**: Without the right password, no request reveals a protected link's destination, title or owner.
- **SC-007**: From one address, at most 5 wrong passwords per link are checked in any 10 minutes, even when sent at once.
- **SC-008**: After a full run through every story, a search of the database and logs finds no link password and no
  visitor address.
- **SC-009**: Redirects of links without a password stay as fast as in 002 (95% within 20 milliseconds at 100 visits per
  second), also while others are entering passwords.
- **SC-010**: Every new page passes an automated accessibility check with no serious problems, in light and dark, and has
  no sideways scrolling on a screen 360 pixels wide.

## Assumptions

**Left to later features**

- Clicks, and telling QR visits from others, arrive with 004. Codes already contain `?src=qr`, so those printed now can
  be counted then. 004 also decides how that mark survives the password page.
- The link's page shows no statistics until 004.
- Expiry through the API and MCP server, and QR codes through the API, arrive with 005 and 006.
- Expiry after a number of clicks, and colours or logos in QR codes, are under "Later" in the PRD and are not built.

**Choices where the PRD is silent**

- The fallback address of a protected link is public once the link has expired, because the PRD checks expiry first.
- The 24 hours count from entering the password and are not extended by later visits.
- Setting the same password again counts as a new one and ends earlier unlocks.
- Link passwords are not checked against the list of common passwords, since they are meant to be told to others.
- A reached limit on a link password is not written to the audit log; the PRD asks for that only for sign-in.
- Owners and admins are asked for the password like anyone else when they open the short address.
- After the password page, the destination no longer sees which site the visitor originally came from. FR-031 of 002
  still holds for every other redirect.
- QR codes are also offered for disabled and expired links, since these can work again.

**Dependencies**

- Builds on 002 (links, redirects, list, edit form) and on 001 (visitor addresses behind a proxy, password hashing,
  settings, shared style).
- The final domain is still an open question in the PRD. It does not block 003, but must be settled before any code is
  printed.
- The PRD wants the time zone decided before the first analytics use. It is now needed earlier, for the first expiry. The
  default of UTC works until then.
