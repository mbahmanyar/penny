# Feature Specification: Foundation

**Feature Branch**: `feature/001-foundation`

**Created**: 2026-12-21

**Status**: Draft

**Input**: User description: "001 Foundation (PRD milestone 1): project skeleton, config, migrations, Docker Compose, CI, CDN and proxy settings, base styles and components, first-run admin, users, sign-in (PRD section A). Source of scope: docs/prd.md"

This feature delivers a Penny that can be deployed, set up and signed in to. It has no links yet; those
arrive in 002. Three kinds of people appear below: the **operator**, who runs the server; the
**admin**, who manages users; and the **user**. On a small install they may be the same person.

## Clarifications

### Session 2026-12-21

- Q: Should an admin be able to correct a user's name and email after the account is created? → A: Yes. Admins can edit any user's name and email, and email changes go in the audit log.
- Q: Should people be signed out a fixed 30 days after signing in, or only after 30 days without using Penny? → A: Fixed. The session ends 30 days after sign-in, however active the person is.
- Q: Should Penny leave a record when someone hits the failed sign-in limit? → A: Yes. One audit entry each time a limit is reached, naming the account if the email matches one, and never the visitor address or the typed text.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Deploy and create the first admin (Priority: P1)

The operator clones the repository, fills in the settings file and starts Penny with one command.
They read the one-time setup token from the server log, open the site, and create the first admin
account.

**Why this priority**: Nothing else can be used until Penny runs and has an admin.

**Independent Test**: From a fresh clone on a clean machine, start Penny, complete setup with the
token from the log, and arrive signed in to the dashboard.

**Acceptance Scenarios**:

1. **Given** a fresh clone with the settings file filled in, **When** the operator runs
   `docker compose up`, **Then** the database is prepared automatically, the health check reports
   healthy, and the log shows a setup token.
2. **Given** no admin exists, **When** anyone opens a dashboard page, **Then** they are sent to
   the setup page.
3. **Given** no admin exists, **When** someone submits setup with a missing or wrong token,
   **Then** no account is created and the page says the token is not valid.
4. **Given** no admin exists, **When** the operator submits a valid name, email, password and the
   right token, **Then** the admin account is created and they are signed in.
5. **Given** an admin exists, **When** anyone opens or submits the setup page, **Then** they get
   "not found", even with the original token and after a restart.
6. **Given** a required setting is missing, **When** the operator starts Penny, **Then** it does
   not start, and the message names every setting that is missing or invalid.

---

### User Story 2 - Sign in and out safely (Priority: P1)

A person with an account signs in with email and password, stays signed in on that device, and can
sign out.

**Why this priority**: Every later feature depends on knowing who is signed in, and the sign-in page
is exposed to the internet.

**Independent Test**: With one existing account, sign in, close and reopen the browser, sign out,
then exceed the failed-attempt limit.

**Acceptance Scenarios**:

1. **Given** an active account, **When** the person enters the right email (in any letter case, with
   surrounding spaces) and password, **Then** they are signed in and reach the page they first asked
   for, or the dashboard.
2. **Given** a wrong password, an unknown email or a deactivated account, **When** someone tries to
   sign in, **Then** the response is the same in all three cases.
3. **Given** 5 failed attempts for one email from one address within 15 minutes, **When** another
   attempt comes from that address for that email, **Then** it is refused, even with the right
   password, and the page says to try again later.
4. **Given** the limit in scenario 3 was reached from one address, **When** the real owner signs in
   from a different address, **Then** they succeed.
5. **Given** 20 failed attempts from one address across any emails within 15 minutes, **When** another
   attempt comes from that address, **Then** it is refused.
6. **Given** a signed-in person, **When** they sign out, **Then** that session stops working at once,
   including for a copied cookie.
7. **Given** a signed-out person, **When** they open a dashboard page, **Then** they are sent to
   the sign-in page.
8. **Given** a person who signed in 30 days ago and has used Penny every day since, **When** they open a dashboard page,
   **Then** they are sent to the sign-in page.
9. **Given** a sign-in limit is reached, **When** more attempts are refused in the same 15 minutes, **Then** the audit log holds
   one entry for it, without the visitor address or the typed email.

---

### User Story 3 - Add users and hand over access (Priority: P2)

The admin adds a colleague with a name, email and role. Penny shows a set-password link once, and the
admin passes it on. The colleague chooses a password and is signed in. The same mechanism handles
forgotten passwords.

**Why this priority**: It makes Penny usable by a team, but one admin can already use it alone.

**Independent Test**: As an admin, add a user, open the link in another browser, set a password, and
check that the link no longer works.

**Acceptance Scenarios**:

1. **Given** an admin, **When** they add a user with a new email and a role, **Then** the user appears
   in the list as not yet set up, and a set-password link is shown once with a copy button.
2. **Given** an email that already exists in any letter case, **When** the admin adds it, **Then** it is
   refused with a clear message.
3. **Given** a valid set-password link, **When** the person sets an acceptable password, **Then** they
   are signed in and the link stops working.
4. **Given** a set-password link that is used, replaced or older than 72 hours, **When** it is opened,
   **Then** the page says it is no longer valid and to ask the admin for a new one.
5. **Given** a chat app that opens links to build a preview, **When** it fetches a set-password link,
   **Then** the link still works for the person.
6. **Given** a user who forgot their password, **When** they look at the sign-in page, **Then** it tells
   them to ask the admin, who can generate a new link from the user list.
7. **Given** a signed-in user who is not an admin, **When** they open or submit any user management
   page, **Then** they get "not found" and nothing changes.
8. **Given** a user whose email was mistyped, **When** an admin corrects it, **Then** the person signs in with the new email and
   their existing password, and the old email no longer works.

---

### User Story 4 - Change roles, deactivate and remove users (Priority: P2)

The admin changes someone's role, suspends their access and restores it later, or removes them for
good.

**Why this priority**: Withdrawing access is a security need as soon as a second person has an account.

**Independent Test**: With two admins and one user, change a role, deactivate and reactivate the user,
remove them, then try to remove the last admin.

**Acceptance Scenarios**:

1. **Given** a signed-in user, **When** an admin deactivates them, **Then** their next request is treated
   as signed out, they cannot sign in, and unused set-password links stop working.
2. **Given** a deactivated user, **When** an admin reactivates them, **Then** they can sign in with their
   existing password.
3. **Given** any other user, **When** an admin removes them and confirms, **Then** the account and its
   sessions are gone, and the email can be added again as a new account.
4. **Given** only one active admin, **When** anyone tries to remove, deactivate or demote them, **Then** it
   is refused with a message that says why.
5. **Given** two active admins, **When** both are demoted at the same moment, **Then** at least one
   remains an active admin.
6. **Given** a signed-in person whose role was changed, **When** they make their next request, **Then** the
   new role applies without signing in again.

---

### User Story 5 - Manage my own password and sessions (Priority: P3)

A signed-in person changes their own password, and can end all their sessions if a device is lost.

**Why this priority**: Important for security, but an admin can issue a new link in the meantime.

**Independent Test**: Sign in on two browsers, change the password in one, and check that the other is
signed out.

**Acceptance Scenarios**:

1. **Given** a person signed in on two devices, **When** they change their password on one after entering
   the current one, **Then** that device stays signed in and the other is signed out.
2. **Given** a wrong current password, **When** they submit the change, **Then** nothing changes.
3. **Given** a person signed in on several devices, **When** they choose "Log out everywhere", **Then** all
   their sessions end, including the current one.

---

### User Story 6 - Recover a locked-out admin (Priority: P3)

An admin has lost their password and no other admin can help. The operator runs one command on the
server and gets a new set-password link.

**Why this priority**: Rare, but without it a lost password means losing the installation.

**Independent Test**: Run the command for an existing admin, open the printed link and set a new password.

**Acceptance Scenarios**:

1. **Given** an existing account, **When** the operator runs `penny admin reset-password <email>`, **Then** a
   set-password link is printed that follows the same rules as one made in the dashboard.
2. **Given** an unknown email or a deactivated account, **When** the command runs, **Then** it reports the
   problem, exits with an error and creates nothing.

---

### User Story 7 - Run safely behind a CDN or proxy (Priority: P3)

The operator puts Penny behind a CDN, a local reverse proxy, or both. Penny still sees each visitor's real
address, and strangers cannot fake one.

**Why this priority**: Sign-in limits depend on it in production, but a direct install works without it.

**Independent Test**: Send requests carrying a visitor-address header from a trusted and an untrusted
address, and check which address the sign-in limit counts.

**Acceptance Scenarios**:

1. **Given** a configured CDN and trusted ranges, **When** a request arrives from a trusted range, **Then** the
   visitor address comes from the CDN's header.
2. **Given** the same setup, **When** a request with a forged header arrives from any other address, **Then** the
   header is ignored and the connection address is used.
3. **Given** a CDN whose header name differs from the preset, **When** the operator sets the header name,
   **Then** it works without a code change.
4. **Given** a CDN or header is configured without any trusted ranges, **When** Penny starts, **Then** it refuses
   and explains why.
5. **Given** a server that already has a reverse proxy, such as the one a hosting panel runs, **When** the operator starts Penny
   without the supplied HTTPS proxy, **Then** Penny works behind the existing one and does not use ports 80 or 443.
6. **Given** a proxy sits in front but the proxy settings are missing or do not match it, **When** requests arrive, **Then** the
   log warns once that visitors may be counted as one address, and names the settings to check.

---

### User Story 8 - Fit the brand and any device (Priority: P3)

The operator optionally sets an accent colour and a logo. Everyone gets pages that are readable in light and
dark, on a phone and with only a keyboard.

**Why this priority**: The shared look is reused by every later feature, but the defaults already work.

**Independent Test**: Start with and without brand settings, then complete setup, sign-in and user
management on a phone-sized screen and with only a keyboard.

**Acceptance Scenarios**:

1. **Given** no brand settings, **When** a page opens, **Then** it uses Penny's own neutral style.
2. **Given** a very light or very dark accent colour, **When** a button uses it, **Then** its text remains
   readable.
3. **Given** an accent colour that is not a valid hex colour, **When** Penny starts, **Then** it refuses and names
   the setting.
4. **Given** a device set to dark mode, **When** a page opens, **Then** it appears in dark colours.

### Edge Cases

- **Two people submit setup at once** with the right token: exactly one admin is created.
- **Restart before setup is done**: a new token is printed and the old one stops working.
- **Database unavailable at startup**: Penny waits briefly, then exits with a clear message. If it goes away
  later, the health check reports unhealthy and pages show a plain error without internal details.
- **Database update fails**: Penny does not start serving on a half-updated database.
- **Admin invited but never set up**: they do not count as an active admin, so the only working admin cannot be
  demoted by accident.
- **Admin acts on a user who was just removed**: they see "not found", not an error page.
- **Form left open until the session ends**: submitting it leads to sign-in and changes nothing.
- **Sign-in return address points to another site**: it is ignored and the dashboard opens.
- **Request on a host other than the configured one**: dashboard pages answer "not found". The health check still
  works.
- **Logo file missing or unreadable**: Penny starts, logs a warning and shows its own name.

## Requirements *(mandatory)*

### Functional Requirements

**Running and configuration**

- **FR-001**: Penny MUST run from a fresh clone with a filled-in settings file and `docker compose up`, with the
  database as the only required service.
- **FR-002**: All settings MUST come from environment variables, each described in an example file that contains
  only placeholder values.
- **FR-003**: Penny MUST refuse to start when a required setting is missing or any setting is invalid. It MUST
  list all such settings in one message without printing secret values.
- **FR-004**: Database changes MUST be applied automatically at startup, before any request is served.
- **FR-005**: Penny MUST offer a health check that needs no sign-in and reports whether the database is reachable.
- **FR-006**: The database MUST NOT be reachable from outside the server in the supplied setup.
- **FR-007**: The supplied setup MUST include an optional HTTPS proxy that is off by default. Without it, Penny MUST work
  behind a reverse proxy that already exists on the server and MUST NOT use ports 80 or 443.
- **FR-008**: On shutdown, Penny MUST finish requests in progress, within a time limit, before it stops.

**First run**

- **FR-009**: While no admin exists, every dashboard page MUST lead to setup.
- **FR-010**: Setup MUST require a one-time token that is printed to the server log at startup only while no
  admin exists.
- **FR-011**: Once an admin has been created, setup MUST answer "not found" permanently.

**Users**

- **FR-012**: Admins MUST be able to list users with name, email, role, status (not yet set up, active,
  deactivated) and creation date.
- **FR-013**: Admins MUST be able to add a user with name, email and role (admin or user), and to edit any user's
  name and email later. Editing MUST NOT affect the user's password or sessions.
- **FR-014**: Emails MUST be trimmed, lowercased and unique.
- **FR-015**: Penny MUST show a set-password link once, when it is created. The link MUST work once, expire after
  72 hours, and be used up only when a password is saved, not when the page is opened.
- **FR-016**: Creating a new set-password link MUST cancel that user's earlier unused links. An existing password
  keeps working until a new one is saved.
- **FR-017**: Admins MUST be able to change roles and to deactivate, reactivate and remove users. Removal MUST ask
  for confirmation.
- **FR-018**: Deactivating or removing a user MUST end their sessions and cancel their set-password links
  immediately.
- **FR-019**: The last active admin MUST NOT be removed, deactivated or demoted, even by simultaneous requests.
- **FR-020**: Only admins may manage users. For anyone else, these pages MUST look as if they do not exist.
- **FR-021**: A server command MUST create a set-password link for any existing account that is not deactivated.

**Sign-in and sessions**

- **FR-022**: Passwords MUST have 10 to 128 characters and MUST NOT be on a list of common passwords. The rules
  MUST be the same wherever a password is set.
- **FR-023**: Sign-in failures MUST NOT reveal whether an account exists, by wording or by a noticeable
  difference in response time.
- **FR-024**: Failed sign-ins MUST be limited to 5 per email and address pair, and 20 per address, within
  15 minutes. For IPv6, a /64 block counts as one address.
- **FR-025**: A session MUST end 30 days after sign-in regardless of activity, at sign-out, or when FR-018 or
  FR-026 applies.
- **FR-026**: Changing or resetting a password MUST end all the person's other sessions. "Log out everywhere" MUST
  end every one.
- **FR-027**: Changing one's own password MUST require the current password. Wrong attempts MUST count towards the limits in
  FR-024.
- **FR-028**: Session cookies MUST be unreadable by scripts, not be sent with form submissions from other sites,
  and be sent only over HTTPS when the configured address is HTTPS.
- **FR-029**: Every browser request that changes something MUST be protected against forgery from other sites.

**Security and privacy**

- **FR-030**: Passwords, session tokens, set-password tokens and the setup token MUST be stored only in hashed
  form, if stored at all, and MUST NOT appear in logs. The setup token at first run is the only exception.
- **FR-031**: Visitor addresses MUST NOT be written to the database or the logs. They may be held in memory for the
  sign-in limits.
- **FR-032**: Penny MUST record an audit entry for completed setup, each successful sign-in, password change or reset, user added,
  email change, role change, deactivation, reactivation, removal, and set-password link created in the dashboard or by the
  recovery command. Each entry states who acted, on whom, how (web or command line) and when. Entries MUST remain after the user is removed.
- **FR-049**: Penny MUST record one audit entry each time a sign-in limit is reached. It MUST name the account when the
  email matches one, and MUST NOT contain the visitor address or the text that was typed.
- **FR-033**: Every page MUST send protective headers that block framing by other sites and content from third
  parties, and MUST enforce HTTPS when the configured address is HTTPS.
- **FR-034**: Dashboard pages MUST answer only on the configured host.

**CDN and proxies**

- **FR-035**: The operator MUST be able to choose no proxy, Cloudflare or another CDN, and to override the name of the
  visitor-address header.
- **FR-036**: A visitor-address header MUST be trusted only when the connection comes from a configured trusted
  range. Otherwise the connection address MUST be used.
- **FR-037**: When the header lists several addresses, Penny MUST use the last one that is not itself a trusted
  proxy. When the value is not a valid address, it MUST use the connection address.
- **FR-038**: Penny MUST refuse to start when a CDN or header is configured without trusted ranges, or when
  a CDN without a preset is chosen without a header name, because its header is not yet confirmed. It MUST also refuse
  trusted ranges without a CDN or header, since they would have no effect.
- **FR-050**: Penny MUST log a warning, once per start and without any address, when a request carries a forwarding header
  that is not used because no header is configured or the sender is not in a trusted range.
- **FR-039**: The documentation MUST cover a CDN alone, a local proxy alone, both together, and a server that already
  has a reverse proxy such as a hosting panel's. It MUST list the CDN settings to check.

**Look and accessibility**

- **FR-040**: The shared style MUST define colours, type, spacing, buttons, forms, tables, badges and notices for
  later features to reuse.
- **FR-041**: Pages MUST follow the device's light or dark setting.
- **FR-042**: The operator MUST be able to set an accent colour and a PNG or SVG logo. Text on the accent colour MUST
  stay readable, and an invalid colour MUST stop startup.
- **FR-043**: Every page MUST be usable with only a keyboard and on a phone, with labelled fields, visible focus and
  sufficient contrast.
- **FR-044**: Scripts, styles, fonts and images MUST all be served by Penny itself.
- **FR-045**: Form errors MUST appear next to the field concerned, keep what was typed except passwords, and say how to
  fix it.

**Quality and publishing**

- **FR-046**: The README MUST give the commands for lint, tests, a secret scan and an image build for both common server
  processor types (amd64 and arm64). All of them MUST pass before a merge.
- **FR-047**: The repository MUST contain an MIT licence and short instructions for a first run, and MUST NOT contain
  real domains, server addresses, credentials or personal data.
- **FR-048**: Automated tests MUST cover setup, sign-in, sign-in limits, sessions, permissions, the last-admin rule and
  visitor-address trust. Those that depend on the database MUST use a real one.

### Key Entities

- **User**: a person with an account. Has a name, unique email, role, optional password, and a deactivation time if
  suspended.
- **Session**: one signed-in browser belonging to a user, with an end date.
- **Set-password link**: a single-use, time-limited way for one user to choose a password.
- **Audit entry**: a permanent record of a security-relevant action. It outlives the user it mentions.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: An operator new to Penny goes from a fresh clone to a signed-in admin in under 10 minutes, using only the
  repository's instructions.
- **SC-002**: An admin adds a user and has the link ready to send in under 1 minute.
- **SC-003**: Without the setup token, no attempt creates an account.
- **SC-004**: After an admin deactivates or removes someone, that person's very next request is refused.
- **SC-005**: A stranger who keeps failing to sign in to the admin's account never stops the admin from signing in from
  another address.
- **SC-006**: No sequence of actions in the dashboard leaves the installation without an active admin.
- **SC-007**: Forged visitor addresses from untrusted sources have no effect on sign-in limits in any test.
- **SC-008**: After a full run through every story, a search of the database and logs finds no visitor address,
  password or token, apart from the setup token.
- **SC-009**: Every page passes an automated accessibility check with no serious problems, in light and dark, and has no
  sideways scrolling on a screen 360 pixels wide.
- **SC-010**: All automated checks pass on the finished feature.

## Assumptions

**Left to later features**

- There are no links or API keys yet. Moving links on removal, and showing link and key counts in the confirmation,
  arrive with 002 and 005.
- The dashboard is a simple start page in 001, and `/` leads to it. The setting that sends `/` elsewhere arrives
  with 002.
- Settings are added with the feature that uses them. The country header, GeoLite2 and time zone settings therefore
  arrive with 003 and 004.
- The full README, load test, and backup and restore test belong to 008. Google sign-in is 007.

**Choices where the PRD is silent**

- An "active admin" is one who is not deactivated and has set a password.
- Admins cannot remove their own account, because their links would have nobody to move to. They may demote or
  deactivate themselves while another active admin exists.
- Setup and set-password sign the person in directly.
- Users cannot edit their own name or email; they ask an admin.
- The audit log has no page in the dashboard; the operator reads it from the database.
- Single failed sign-ins are not written to the audit log; only a reached limit is (FR-049).
- Sign-in limits are kept in memory, so a restart clears them.
- The recovery command works for any account that is not deactivated, not only admins.

**Dependencies**

- The operator has a server with Docker, and a domain if the site is public.
- The header names of CDNs without a preset remain an open question in the PRD. This does not block 001 because of FR-038.
