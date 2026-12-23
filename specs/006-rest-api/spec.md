# Feature Specification: REST API

**Feature Branch**: `feature/006-rest-api`

**Created**: 2026-12-23

**Status**: Draft

**Input**: User description: "006 REST API: PRD section G". Scope taken from `docs/prd.md`: milestone 6 (REST API),
section G, with the API key rules of sections A and "Roles".

This feature lets people's own programs do what they can do with their links in the dashboard. The terms **user**,
**admin**, **operator**, **owner** and **slug** mean the same as in [002](../002-links/spec.md), and **click**, **bot** and
**unique visitors** the same as in [005](../005-analytics/spec.md). In addition:

- An **API key** is a secret text that lets a program act for the person who created it.
- A **program** is anything that sends requests with an API key, such as a script, a website or an automation tool.
- An **active** key is neither revoked nor expired, and its owner is not deactivated.
- A **held** link is one that an admin switched off while someone else owned it, as in
  [004](../004-admin-oversight/spec.md).

[002](../002-links/spec.md) and [003](../003-qr-expiry-password/spec.md) call this feature 005. It became 006 when admin
oversight was added.

## Clarifications

### Session 2026-12-23

- Q: Should changes to links made with an API key be written to the audit log? → A: No. As in the dashboard, people's changes
  to their own links are not logged. The PRD no longer lists "api" as a source in the audit log.
- Q: What happens to a person's API keys when their password is changed or reset, or they log out everywhere? → A: They keep
  working. The settings page says so, and keys are revoked one by one.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Create short links from a program (Priority: P1)

A user wants their newsletter tool to shorten links by itself. In the settings they create an API key, copy it into the
tool, and from then on the tool creates links that appear in the user's dashboard like any other.

**Why this priority**: This is the smallest useful whole: a key and one thing to do with it. Every other story needs the
key.

**Independent Test**: Create a key in the settings, send one request with it that creates a link, open the short address,
and find the link in the dashboard.

**Acceptance Scenarios**:

1. **Given** a signed-in user, **When** they create a key with a name and the right to read and write, **Then** they see the
   whole key once with a copy button, and are told that it will not be shown again.
2. **Given** a new key, **When** the user leaves or reloads the page, **Then** only its name, last 4 characters, rights,
   expiry and last use are shown, and nobody can see the whole key again.
3. **Given** an active key with the right to write, **When** a program sends a destination, **Then** a link is created that
   belongs to the key's owner, and the answer holds its short address and its ID.
4. **Given** the same, **When** the program also sends a slug, title, tags, UTM fields, expiry, fallback address or
   password, **Then** they are saved as if they were typed into the form.
5. **Given** a slug that was ever used, **When** a program asks for it, **Then** nothing is created and the answer says
   that the slug is taken.
6. **Given** several fields that are wrong, **When** a program sends them, **Then** nothing is created and the answer names
   each of them with what is wrong.
7. **Given** no key, or one that is wrong, revoked or expired, **When** a program sends a request, **Then** it is refused,
   with the same answer in all four cases.

---

### User Story 2 - Keep keys under control (Priority: P1)

A person sees which keys exist, what each may do and when it was last used. They revoke one that leaked or is no longer
needed, and it stops at once. When a user is deactivated or removed, their keys stop too.

**Why this priority**: A key is as good as a password for the person's links. Handing them out without a way to stop them
would not be safe to release.

**Independent Test**: Create a read-only key, a key that expires and a third one. Use each, revoke one, deactivate the user,
reactivate them, and try all keys after each step.

**Acceptance Scenarios**:

1. **Given** several keys, **When** their owner opens the settings, **Then** they see each key's name, last 4 characters,
   rights, expiry and roughly when it was last used, or that it never was.
2. **Given** an active key, **When** its owner revokes it and confirms, **Then** the next request with it is refused.
3. **Given** a key that may only read, **When** a program tries to create, change or delete a link with it, **Then** this is
   refused, the answer says that the key may only read, and nothing changes.
4. **Given** a key with a last day, **When** that day is over in the instance time zone, **Then** the key is refused.
5. **Given** a user with active keys, **When** an admin deactivates the user, **Then** their keys stop at once. When the
   user is reactivated, the same keys work again.
6. **Given** a user with active keys, **When** an admin opens the page to remove them, **Then** it says how many active keys
   will stop. After the removal the keys are gone, and the links work and belong to the admin.
7. **Given** an active key, **When** its owner changes their password or logs out everywhere, **Then** the key keeps
   working, and the settings had said so.
8. **Given** a key that was created or revoked, **When** the operator reads the audit log, **Then** it says who did it and
   names the key, without the key itself.

---

### User Story 3 - Find and change links from a program (Priority: P2)

A program lists the user's links, finds the ones with a certain tag, and changes a destination, switches a link off or
deletes it.

**Why this priority**: Creating links is useful alone. Keeping them up to date by program is the next most common need, and
the MCP server of 007 depends on it.

**Independent Test**: With 60 links, read all of them page by page with and without filters. Change single fields of one,
disable, enable and delete it, and compare with the dashboard after each step.

**Acceptance Scenarios**:

1. **Given** more links than fit in one answer, **When** a program follows from one page to the next, **Then** it gets every
   link exactly once, newest first, also when new links are created meanwhile.
2. **Given** a search text, a tag and a status, **When** a program lists links with them, **Then** it gets the same links as
   the dashboard with the same search and filters.
3. **Given** a link, **When** a program changes only its title, **Then** everything else about it stays as it was, including
   its password.
4. **Given** a link with an expiry, **When** a program empties the expiry, **Then** the link no longer expires.
5. **Given** a link, **When** a program sets its status to disabled, **Then** the next visitor finds it no longer available,
   and setting it to active undoes that.
6. **Given** a held link, **When** its owner's program tries to activate it, **Then** this is refused, the answer says that an
   admin switched it off, and nothing changes. Other changes, and deleting, work.
7. **Given** a link, **When** a program deletes it, **Then** it is gone for visitors, in the dashboard and in the API, and its
   slug stays taken.
8. **Given** a change that holds one correct and one wrong field, **When** it is sent, **Then** neither is saved.

---

### User Story 4 - Reach only one's own links (Priority: P2)

An admin uses a key for their own links. Whatever the program asks for, it cannot see or touch anyone else's, so a leaked key
never exposes everyone's links.

**Why this priority**: The PRD promises it, and a mistake would be hard to notice. It adds nothing to use, only a limit that
must hold everywhere.

**Independent Test**: With an admin, a user and links of both, call every address of the API with the admin's key and the ID
of the user's link, and compare the answers with those for an ID that does not exist.

**Acceptance Scenarios**:

1. **Given** an admin's key and another person's link, **When** a program reads, changes or deletes it, or asks for its
   figures or QR code, **Then** the answer is the same as for a link that does not exist, and nothing changes.
2. **Given** an admin's key, **When** a program lists links, **Then** it gets only the admin's own.
3. **Given** a removed user whose links moved to an admin, **When** the admin's program lists links, **Then** they are among
   them, because they are now the admin's own.
4. **Given** any key, **When** a program uses it to open the dashboard, manage users or manage keys, **Then** it is not
   accepted there.
5. **Given** a person signed in to the dashboard, **When** their browser calls the API without a key, **Then** it is refused.

---

### User Story 5 - Read figures and QR codes from a program (Priority: P3)

A user's report script reads how a link did last month, and their design tool fetches its QR code.

**Why this priority**: Both are already available in the dashboard, as pages and downloads.

**Independent Test**: For a link with known clicks, read the figures for every range and compare them with the link's page.
Fetch the code in each format and size and compare it with the dashboard's download.

**Acceptance Scenarios**:

1. **Given** a link with clicks, **When** a program asks for its figures for a range, **Then** it gets the same numbers as the
   link's page for that range: total clicks, unique visitors, clicks over time, every breakdown, clicks from the QR code and
   the number of clicks by bots left out.
2. **Given** no range, **When** a program asks for figures, **Then** they cover 30 days, and the answer says so.
3. **Given** a link, **When** a program asks for its QR code as PNG in 256, 512 or 1,024 pixels, or as SVG, **Then** it gets
   the same picture as the dashboard offers.
4. **Given** an unknown range, format or size, **When** it is asked for, **Then** the answer says which values are allowed.

---

### User Story 6 - Learn the API and run it safely (Priority: P3)

A developer reads the description of the API on the server itself, loads it into their tools, and makes the first call
without help. The operator is sure that one program running wild cannot take all the capacity.

**Why this priority**: The API works without it, but nobody can use it well.

**Independent Test**: Load the description into a common API tool, and make every call from there. Then send more requests in
a minute than allowed.

**Acceptance Scenarios**:

1. **Given** a running Penny, **When** anyone opens the address of the description, **Then** they get a description of every
   address, field, answer and error in a standard form that common tools can read, without a key.
2. **Given** the description and the API, **When** one is changed without the other, **Then** an automated check fails.
3. **Given** a key that has used up its requests for a minute, **When** another request arrives, **Then** it is refused, the
   answer says after how many seconds to try again, and other keys are not affected.
4. **Given** a limit set by the operator, **When** Penny starts, **Then** that limit applies instead of 120 per minute.

### Edge Cases

**Keys**

- **The person closes the page before copying the key**: it cannot be shown again. They revoke it and create another.
- **Two keys with the same name**: allowed. The last 4 characters tell them apart.
- **A key without a name, or one whose last day has passed already**: a message next to the field, and no key is created.
- **A key is revoked while one of its requests is being answered**: that request may finish. The next one is refused.
- **An admin becomes a user, or the other way round**: their keys work as before, since they reach only the person's own links
  either way.
- **A key is sent in the address instead of the header meant for it**: it is not accepted there, because addresses end up in
  logs and histories.
- **The operator changes the time zone**: a key's last day follows the new zone.

**Requests**

- **An unknown field, such as a misspelt one**: the request is refused and the field is named. It is never silently ignored.
- **A request that cannot be read, has the wrong form or is too large**: a clear error in the same shape as all others, never a
  page meant for people.
- **An address that does not exist under the API, or an action it does not know**: "not found" in the same shape, with or without a
  key, and not counted towards the limit.
- **Something goes wrong inside Penny**: an error in the same shape, without details of the inside. The log has them.
- **A change that contains the slug, owner, clicks or creation time**: refused, since these cannot be changed.
- **A change with nothing in it**: accepted, and nothing changes.
- **Two programs change different fields of a link at the same moment**: both changes are kept. For the same field, the later
  one wins.
- **The same creation is sent twice**, for example after a lost answer: without a slug, there are two links. With a slug, the
  second is told that it is taken.
- **A tag with a comma**: refused, because the dashboard separates tags by commas.
- **An expiry without a time zone**: refused, because the moment would be a guess. One with seconds is rounded down to the
  minute, and the answer shows what was saved.
- **An expired link is changed without touching its expiry**: allowed, as in the dashboard.
- **A damaged page marker**: refused with a clear message. An invented one that looks right only shows the person's own links from
  another place in the list, never anyone else's.
- **A link changes or is deleted while a program goes through the pages**: links not affected still come exactly once.

**Running**

- **Penny is restarted**: keys keep working. The count of requests in the current minute starts again.
- **A CDN in front of Penny**: it never keeps an answer of the API, and must not put a browser challenge in front of it.
- **The API is called on another host that reaches the server**: it does not answer there, like the dashboard.
- **No admin exists yet**: there are no keys, so every request is refused as without a key. It is not sent to the setup page.

## Requirements *(mandatory)*

### Functional Requirements

**Keys**

- **FR-001**: Everyone who can sign in MUST be able to create, see and revoke their own API keys in the settings. Nobody, admins
  included, can see or revoke another person's single keys.
- **FR-002**: A key MUST have a name of 1 to 100 characters, and either the right to read, or to read and write. It MAY have a
  last day, which counts in full in the instance time zone. None of these can be changed later.
- **FR-003**: A key MUST start with `penny_`, followed by 32 characters from a secure random source.
- **FR-004**: The whole key MUST be shown exactly once, right after it is created. Only a hash and the last 4 characters MUST be
  stored. The key MUST NOT appear in logs, the audit log or any address.
- **FR-005**: The settings MUST list a person's keys that are not revoked, with name, last 4 characters, rights, last day,
  whether it has expired, and when it was last used, accurate to 5 minutes.
- **FR-006**: Revoking MUST ask for confirmation, take effect with the next request and be final.
- **FR-007**: Deactivating a user MUST stop their keys with the next request, and reactivating MUST let those that are neither
  revoked nor expired work again.
- **FR-008**: Removing a user MUST delete their keys, in one step with the removal. The confirmation MUST say how many active
  keys will stop.
- **FR-009**: Changing or resetting a password and logging out everywhere MUST NOT affect keys. The settings MUST say so where
  these are offered, and an admin creating a new set-password link MUST be told so too.
- **FR-010**: Creating and revoking a key MUST be written to the audit log with the person, the key's name and its last 4
  characters. Use of a key, and changes to links made with one, are not written there.

**Access**

- **FR-011**: Every request to the API, except for its description, MUST carry an active key in the `Authorization` header as
  `Bearer <key>`. A dashboard session MUST NOT be accepted instead, and a key MUST NOT be accepted by the dashboard.
- **FR-012**: A missing, unknown, revoked or expired key, and one of a deactivated user, MUST all get the same answer.
- **FR-013**: A key that may only read MUST be refused for creating, changing and deleting, with an answer that says why.
- **FR-014**: A key MUST reach only links that its owner owns, even when the owner is an admin. Any other link MUST get exactly
  the same answer as one that does not exist.
- **FR-015**: Users and keys MUST NOT be manageable through the API.
- **FR-016**: The API MUST answer only on Penny's configured host, and every answer MUST tell browsers and CDNs not to store it.

**Links**

- **FR-017**: The API MUST offer the following, at the addresses in section G of the PRD: create a link, list links, get, change
  and delete one link, get its figures, and get its QR code.
- **FR-018**: Creating and changing MUST accept the destination, title, tags, UTM fields, expiry, fallback address and password,
  under the same rules as the dashboard. Creating MUST also accept a slug, and changing a status of active or disabled.
- **FR-019**: A change MUST affect only the fields that were sent; within the UTM fields, only those of them that were sent. Tags
  are replaced as a whole. Every optional field MUST be able to be emptied. Either all fields of a change are saved or none.
- **FR-020**: Unknown fields, and fields that cannot be set, MUST be refused by name.
- **FR-021**: A link in an answer MUST have its ID, full short address, slug, destination, title, tags, UTM fields, status, expiry,
  fallback address, whether it has a password, clicks since counting began, and creation time. For a held link, it MUST also say
  that an admin switched it off, when, and the reason if there is one. It MUST NOT contain the password or its hash.
- **FR-022**: Only an admin can activate a held link, as in 004. A held link that has become an admin's own can be activated with
  that admin's key; anyone else's attempt MUST be refused with an answer that says why.
- **FR-023**: The list MUST be newest first and offer the search, tag and status filters of the dashboard, together. A page MUST
  hold 25 links unless the program asks for another number, up to 100, and MUST say how to get the next page or that there is
  none. A link that exists the whole time and keeps matching MUST appear exactly once.
- **FR-024**: Deleting MUST have the same effect as in the dashboard. No confirmation is asked for.
- **FR-025**: Times in answers MUST name their time zone unambiguously. An expiry sent without one MUST be refused.

**Figures and QR codes**

- **FR-026**: Figures of a link MUST be those of its page in the dashboard for the same range, with the ranges, default and rules of
  005. The answer MUST name the range, its first and last moment and the time zone.
- **FR-027**: QR codes MUST be those of the dashboard, in the same formats and sizes, with the same defaults.

**Errors and limits**

- **FR-028**: Every error under the API's addresses MUST have the shape `{"error": {"code": "…", "message": "…"}}` with a fitting
  HTTP status. Codes MUST be listed in the description and stay stable; messages are for people. When fields are wrong, the error
  MUST also name each one with its own message.
- **FR-029**: Errors MUST NOT reveal anything about other people's links, or about the inside of Penny. A taken slug is the one
  exception, as in 002: the answer says that it is taken, never by whom.
- **FR-030**: Each key MUST be limited to 120 requests per minute. The operator MUST be able to set another whole number from 1 up;
  an invalid one MUST stop startup, as for other settings. Requests that fail for another reason count too.
- **FR-031**: A request beyond the limit MUST be refused with status 429 and a `Retry-After` header with the seconds to wait. It
  MUST NOT change anything, and MUST NOT affect other keys, the dashboard or redirects.
- **FR-032**: Slugs, destinations, search texts and keys MUST NOT be written to the server log.

**Description and documentation**

- **FR-033**: An OpenAPI 3.1 description of the whole API MUST be part of the repository and be served at `/api/openapi.yaml`, without
  a key. It MUST name the server by a neutral example, never a real domain.
- **FR-034**: An automated check MUST fail when the description and the API differ in their addresses and actions.
- **FR-035**: The documentation MUST show how to create a key and a first link, explain the setting for the limit, recommend a user of
  its own for each connected app, and say which CDN settings the API needs.

**Quality**

- **FR-036**: Automated tests MUST cover, for every action of the API: a request without a valid key, with a key that may only read,
  and for someone else's link with a user's and an admin's key. They MUST also cover revoked, expired and deactivated keys, removal of
  a user, each partial change, pages while links are added and removed, the limit, and the shape of errors. Those that depend on the
  database MUST use a real one.
- **FR-037**: New and changed pages MUST follow the shared style, form error, keyboard, phone and security rules of 001.

### Key Entities

- **API key**: lets a program act for one person on that person's own links. Has a name, the right to read or to read and write, an
  optional last day, its last 4 characters, the time of its last use, and may be revoked. Belongs to one user and goes with them.
- **Link** (from 002, 003 and 004): unchanged. The API is a second way to reach it, under the same rules.
- **Audit entry** (from 001): now also covers the creation and revocation of keys.
- **User** (from 001): now has API keys.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: Someone who has never used the API goes from the settings page to a first link created by a program in under 5 minutes,
  with only Penny's own documentation.
- **SC-002**: No request with any key, an admin's included, returns, changes or confirms the existence of another person's link, in
  any test and at every address of the API.
- **SC-003**: After a key is revoked, or its owner is deactivated or removed, the very next request with it is refused in every test.
- **SC-004**: For the same input, the API and the dashboard accept and refuse the same values, and save the same link, in every test.
- **SC-005**: For the same link and range, every number from the API equals the one on the link's page.
- **SC-006**: A program that reads 1,000 links page by page, while others are being added, gets each of the 1,000 exactly once.
- **SC-007**: With 1,000 links, 95% of requests that create, read, list or change links are answered within half a second on a small
  server.
- **SC-008**: A program that sends ten times its limit has at most its limit answered in any minute, and visits to short links stay as
  fast as before.
- **SC-009**: After a full run through every story, a search of the database, logs and audit log finds no whole key and no link
  password.
- **SC-010**: The description loads without errors in at least one common API tool, and covers every address and action.
- **SC-011**: Every new or changed page passes an automated accessibility check with no serious problems, in light and dark, and has no
  sideways scrolling on a screen 360 pixels wide.

## Assumptions

**Left to later features, or not built**

- The MCP server arrives with 007 and uses this API. Nothing is built here for it alone.
- Not in the PRD and not built: figures across several links and the CSV file through the API, sorting the list, creating or changing
  several links in one request, notifying programs of events, and protection against sending the same creation twice.
- Calling the API from the scripts of another website is not supported. A key in a web page would be visible to every visitor.

**Choices where the PRD is silent**

- The number of keys per person is not limited.
- Revoked keys disappear from the settings. Expired ones stay, marked as expired, until they are revoked.
- Because a person's changes to their own links are not logged, the time of last use is the only trace a leaked key leaves in Penny.
- The limit per key is counted in memory, as the constitution allows, and applies to all requests of a key together. Requests without a
  valid key are not limited, since a key cannot be found by guessing.
- Pages show the short address on Penny's configured host, as the dashboard does.
- The QR code from the API comes without the dashboard's warning about addresses that should not be printed. The description mentions it.
- The version in the addresses, `v1`, changes only if a later change would break existing programs. New fields in answers do not count
  as such.

**Dependencies**

- Builds on 001 (accounts, settings page, audit log, user removal), 002 (links, list), 003 (expiry, time zone, password, QR
  codes), 004 (held links) and 005 (figures).
- The PRD was updated with this specification: the audit log no longer has the source "api", and password changes do not affect keys.
