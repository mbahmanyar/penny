# Feature Specification: Links

**Feature Branch**: `feature/002-links`

**Created**: 2026-12-21

**Status**: Draft

**Input**: User description: "002 Link". Scope taken from `docs/prd.md`: milestone 2 (create, tags, UTM, redirects,
dashboard, admin view), sections B and C.

This feature makes Penny usable: people create short links, and anyone who opens one arrives at its destination.
Four kinds of people appear below: the **visitor**, who opens a short link and has no account; the **user**, who
manages their own links; the **admin**, who can also manage everyone's; and the **operator**, who runs the server.
A link's **owner** is the person it belongs to. Its **slug** is the last part of the short address, for example
`summer-sale` in `https://links.example.com/summer-sale`.

Expiry, link passwords and QR codes arrive in 003, and click counts in 004.

## Clarifications

### Session 2026-12-21

- Q: Should extra parameters added to a short address be passed on to the destination? → A: No. They are ignored, and visitors always reach exactly the previewed address.
- Q: Can a user enable their link again after an admin disabled it? → A: Yes. A link has one on/off state, which its owner or any admin can change.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Create a short link that works (Priority: P1)

A user pastes a long address and gets a short one to share. They let Penny pick the slug or choose their own.
A visitor who opens the short link arrives at the destination.

**Why this priority**: This is what Penny is for. With only this story, it is already a working link shortener.

**Independent Test**: Create one link with a random slug and one with a custom slug, then open both in a browser
that is not signed in.

**Acceptance Scenarios**:

1. **Given** a signed-in user, **When** they enter only a destination and save, **Then** the link gets a random
   7-character slug, and its full short address is shown with a copy button.
2. **Given** a free custom slug typed as `Summer-Sale`, **When** they save, **Then** the short address ends in
   `summer-sale`.
3. **Given** a link with slug `abc`, **When** a visitor opens `/abc` or `/AbC`, **Then** they arrive at the same
   destination.
4. **Given** a slug that is reserved, or belongs to any existing or deleted link, **When** a user chooses it in any
   letter case, **Then** it is refused with a message next to the field, and the rest of the form is kept.
5. **Given** a destination that is not `http` or `https`, is longer than 2,048 characters, or points to Penny's own
   host, **When** they save, **Then** it is refused with a message that says why.
6. **Given** a slug that was never used, or whose link was deleted, **When** a visitor opens it, **Then** they get a
   plain "not found" page that does not say which of the two it is.
7. **Given** any response to a short address, including an error page, **When** a CDN or browser receives it,
   **Then** it is marked as not to be stored.

---

### User Story 2 - Find and manage my links (Priority: P1)

A user opens the dashboard and sees their links. They find one, copy its address, correct its destination, switch it
off for a while, or delete it.

**Why this priority**: A shared link that cannot be corrected or stopped is a liability, and a list becomes hard to
use after a few dozen links.

**Independent Test**: With about 60 links of one user, search, filter, sort and page through them, then edit,
disable, enable and delete one, and open its short address after each change.

**Acceptance Scenarios**:

1. **Given** a user with 60 links, **When** they open the dashboard, **Then** they see the 25 newest, can reach the
   others by page, and can copy each short address with one action.
2. **Given** the list, **When** they search for part of a slug, title or destination in any letter case, **Then**
   only matching links remain.
3. **Given** a search, a tag filter, a status filter and a sort order, **When** they are used together, **Then** all
   of them apply, and they still apply on the next page and after a reload.
4. **Given** a link, **When** its owner changes the destination, **Then** the very next visitor goes to the new one.
5. **Given** a link, **When** its owner edits it, **Then** the slug is shown but cannot be changed.
6. **Given** an active link, **When** its owner disables it, **Then** visitors get a page saying the link is no longer
   available. **When** they enable it again, **Then** it works as before.
7. **Given** a link, **When** its owner chooses to delete it, **Then** a confirmation says that the short address will
   stop working for good and can never be used again. Nothing happens until they confirm.
8. **Given** a user with no links, **When** they open the dashboard, **Then** it says so and offers to create one.

---

### User Story 3 - Organise links and label campaigns (Priority: P2)

A marketer tags links by campaign and fills in UTM fields, so that the website's own analytics can tell where
visitors came from. They see the final address before saving.

**Why this priority**: It is the reason to use Penny for marketing, but plain links are already useful without it.

**Independent Test**: Create a link with tags and UTM fields to a destination that already has a query and a
fragment. Compare the preview with the address a visitor arrives at, then filter the list by tag.

**Acceptance Scenarios**:

1. **Given** the destination `https://shop.example.com/p?id=7&utm_source=old#reviews` and the UTM source `newsletter`,
   **When** a visitor opens the link, **Then** they arrive at an address that has `id=7`, has `utm_source=newsletter`
   only once, and ends in `#reviews`.
2. **Given** a destination with its own `utm_medium` and an empty UTM medium field, **When** a visitor opens the link,
   **Then** the destination's own `utm_medium` is kept.
3. **Given** the link form, **When** the user changes the destination or a UTM field, **Then** the preview shows
   exactly the address that visitors will be sent to.
4. **Given** the tags `Spring`, ` spring ` and `Email`, **When** the user saves, **Then** the link has the two tags
   `spring` and `email`.
5. **Given** tags already used on their links, **When** a user starts typing a tag, **Then** matching ones are
   suggested, and none that only other users have used.
6. **Given** a link with 10 tags, **When** the user adds another, **Then** it is refused with a clear message.

---

### User Story 4 - Keep users apart and let admins oversee (Priority: P2)

Each user sees only their own links. An admin can switch to everyone's links, filter them by owner, and correct or
stop any of them.

**Why this priority**: It matters as soon as a second person has an account.

**Independent Test**: With an admin and two users who have links, try to open and change one user's link as the
other, then as the admin, and check the audit log.

**Acceptance Scenarios**:

1. **Given** a link owned by someone else, **When** a user opens or submits any page for it, **Then** the answer is
   the same as for a link that does not exist, and nothing changes.
2. **Given** an admin, **When** they open the dashboard, **Then** they see their own links, and can switch to all
   links, which also shows each link's owner.
3. **Given** the admin's view of all links, **When** they filter by an owner, **Then** only that person's links
   remain, together with any other search or filter.
4. **Given** another user's link, **When** an admin edits, disables, enables or deletes it, **Then** it works, the
   owner stays the same, and the audit log holds an entry with who did what to which link.
5. **Given** a user who is not an admin, **When** they ask for all links or for another owner's by changing the page
   address, **Then** they still see only their own.
6. **Given** a user's link that an admin disabled, **When** its owner enables it, **Then** it works again.

---

### User Story 5 - Keep links alive when people leave (Priority: P2)

An admin deactivates or removes a colleague. Their short links, which may be printed or posted anywhere, keep
working.

**Why this priority**: Removing users already exists since 001. Without this story, it would break links or be
impossible.

**Independent Test**: Give a user several links, some disabled or deleted, then deactivate and later remove them.
Open the links after each step.

**Acceptance Scenarios**:

1. **Given** a user with links, **When** an admin deactivates them, **Then** the links keep working and admins can
   still manage them.
2. **Given** a user with 12 links, **When** an admin opens the removal page, **Then** it says that 12 links will move
   to that admin.
3. **Given** the admin confirms, **When** the user is removed, **Then** all their links belong to that admin and work
   as before, with slug, title, tags, UTM fields and status unchanged.
4. **Given** the removed user had deleted a link, **When** anyone tries to use its slug, **Then** it is still refused.

---

### User Story 6 - Choose what the bare domain does (Priority: P3)

The operator sends people who open the short domain without a slug to the main website.

**Why this priority**: A small courtesy to curious visitors. The default already leads somewhere useful.

**Independent Test**: Open the bare domain with and without the setting.

**Acceptance Scenarios**:

1. **Given** a root address is configured, **When** anyone opens `/`, **Then** they are sent there.
2. **Given** none is configured, **When** anyone opens `/`, **Then** they are sent to the dashboard.
3. **Given** the configured value is not a valid `http` or `https` address, or points to Penny's own host, **When**
   Penny starts, **Then** it refuses and names the setting.

### Edge Cases

- **Two people save the same custom slug at once**: exactly one succeeds, and the other sees that it is taken.
- **A random slug is already in use or reserved**: Penny picks another without the user noticing.
- **A link is created while its owner is being removed**: it either moves with the others or is not created. It is
  never lost or left without an owner.
- **The form is submitted for a link that was just deleted**: the person sees "not found", and nothing changes.
- **The destination contains non-Latin letters, spaces or encoded characters**: the visitor arrives at the same page
  as when opening the destination directly.
- **The destination repeats a parameter, or has one without a value**: these are kept in the same order unless a UTM
  field replaces them.
- **The visitor's address has extra parameters**, such as ones added by a social network: the link works, and they
  are not passed on.
- **A search contains characters such as `%` or `_`**: they are matched as typed.
- **The last link on the last page is deleted**: the list shows the last page that still has links.
- **The short link is opened on an old domain that still reaches the server**: it works, and so do its error pages.
  The dashboard still answers only on the configured host.
- **The database is unavailable**: the visitor sees a temporary error, never "not found", and it is not stored.
- **A link leads to another shortener that leads back to Penny**: Penny does not detect this; the browser stops it.

## Requirements *(mandatory)*

### Functional Requirements

**Creating and editing links**

- **FR-001**: Signed-in people MUST be able to create a link with a destination and, optionally, a custom slug, a
  title, tags and UTM fields. They become its owner.
- **FR-002**: Destinations MUST be complete `http` or `https` addresses of at most 2,048 characters. They MUST NOT
  point to Penny's configured host, in any letter case and on any port.
- **FR-003**: Without a custom slug, Penny MUST choose a random one of 7 characters from `a-z` and `2-9` without `i`,
  `l` and `o`. It MUST NOT be predictable from earlier ones.
- **FR-004**: Custom slugs MUST have 3 to 50 characters, each a Latin letter, a digit, `-` or `_`.
- **FR-005**: Slugs MUST be treated the same in any letter case and always shown in lowercase.
- **FR-006**: Penny MUST refuse reserved slugs: every first part of an address that Penny itself uses, those planned
  in the PRD, and a fixed list of words that could pass for an official page, such as `admin`, which the plan settles. An
  automated check MUST fail when Penny uses an address that is not reserved.
- **FR-007**: A slug MUST NOT change after creation, and MUST NOT be used again by anyone, even after its link is
  deleted or its owner removed.
- **FR-008**: After creating a link, the person MUST see its full short address with a copy button.
- **FR-009**: Everything except the slug and the owner MUST be editable. A change MUST apply to the next visitor.
- **FR-010**: Links MUST be able to be disabled and enabled again, and deleted after a confirmation. Deleting MUST
  take effect at once and cannot be undone in the dashboard.
- **FR-038**: Disabled MUST be a single state that the link's owner or any admin can set and clear, whoever set it.

**Tags and UTM fields**

- **FR-011**: A link MAY have up to 10 tags of up to 50 characters each. Tags MUST be trimmed and lowercased, and
  duplicates and empty ones dropped.
- **FR-012**: While tags are typed, Penny MUST suggest those already used on the link owner's links.
- **FR-013**: A link MAY have the UTM fields source, medium, campaign, term and content, of up to 200 characters each.
  They MUST be kept separately from the destination.
- **FR-014**: At redirect time, each filled-in UTM field MUST replace every occurrence of the same parameter in the
  destination, or be added if there is none. All other parameters, their order and the `#fragment` MUST be kept.
- **FR-037**: Parameters added to a short address MUST be ignored: they MUST NOT stop the link from working, and MUST NOT
  be passed on to the destination.
- **FR-015**: The form MUST preview the final address while it is filled in, and the preview MUST match the address
  visitors are sent to.

**Finding links**

- **FR-016**: The dashboard MUST open with the list of links, 25 per page, newest first.
- **FR-017**: Each row MUST show the short address with a copy button, title, destination, tags, status and creation
  date.
- **FR-018**: The list MUST be sortable by creation date and title, in both directions.
- **FR-019**: The list MUST be searchable by part of a slug, title or destination, in any letter case, and filterable
  by one tag and by status (active or disabled). Search, filters, sorting and pages MUST work together.
- **FR-020**: The page address MUST carry the search, filters, sorting and page, so that a reload, the back button or
  a bookmark shows the same view.
- **FR-021**: Deleted links MUST NOT appear in the dashboard for anyone.

**Permissions**

- **FR-022**: Users MUST be able to see and change only their own links. For someone else's, Penny MUST answer exactly
  as for a link that does not exist.
- **FR-023**: Admins MUST be able to see and change all links. Their list MUST start with their own links, and offer a
  switch to all links and a filter by owner.
- **FR-024**: Penny MUST record an audit entry when an admin edits, disables, enables or deletes another person's
  link. It MUST name the link by its slug, and MUST NOT contain the destination.
- **FR-025**: Deactivating a user MUST NOT affect their links.
- **FR-026**: Removing a user MUST move all their links to the admin who removes them, in one step with the removal:
  either both happen or neither. The confirmation MUST say how many links will move.

**Redirects**

- **FR-027**: Opening a short address MUST check in this order: no such link or deleted, "not found"; disabled, "no
  longer available"; otherwise, a temporary redirect to the destination with its UTM fields. "Not found" and "no
  longer available" MUST be distinct to machines as well as people (404 and 410).
- **FR-028**: Every response to a short address, and to `/`, MUST tell browsers and CDNs not to store it. This
  includes errors.
- **FR-029**: A request for only the headers of a short address (`HEAD`) MUST get the same answer as a normal one.
- **FR-030**: Short addresses MUST work on every host that reaches the server, without sign-in and without setting a
  cookie.
- **FR-031**: A redirect MUST NOT hide from the destination which site the visitor came from, so that the website's
  own analytics stay correct.
- **FR-032**: The error pages for visitors MUST NOT reveal the link's destination, title or owner, and MUST NOT point
  to the dashboard.
- **FR-033**: `/` MUST lead to an address the operator can configure, otherwise to the dashboard. An invalid value
  MUST stop startup, as for other settings.
- **FR-034**: Slugs and destinations MUST NOT be written to the server log.

**Quality**

- **FR-035**: Automated tests MUST cover the redirect order, slug rules, UTM merging, permissions, the move on removal
  and the not-stored rule. Those that depend on the database MUST use a real one.
- **FR-036**: New pages MUST follow the shared style, form error, keyboard, phone and security rules of 001.

### Key Entities

- **Link**: a short address that leads to a destination. Has an owner, a permanent unique slug, a destination, an
  optional title, tags and UTM fields, a creation date, and is active, disabled or deleted. A deleted link is kept so
  that its slug stays taken.
- **Tag**: a lowercase word or phrase on a link. It exists only as long as a link uses it. A campaign is simply a tag.
- **UTM fields**: up to five labels that analytics tools read from the destination's address.
- **User** (from 001): now owns links. Removing one hands the links over.
- **Audit entry** (from 001): now also covers admin changes to other people's links.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: A signed-in user turns a long address into a copied short one in under 30 seconds.
- **SC-002**: A user finds and opens a known link among 1,000 in under 15 seconds, and each search or filter shows its
  result within 1 second.
- **SC-003**: At 100 visits per second on a small server, 95% of redirects are answered by Penny in under 20
  milliseconds. (Measured formally in 008; a quick local check is enough here.)
- **SC-004**: After a link is edited, disabled or deleted, the very next visit follows the change in every test.
- **SC-005**: No test, including simultaneous ones, produces two links with the same slug, or a deleted link's slug on
  a new link.
- **SC-006**: In a set of at least 20 destinations with varied queries, fragments and non-Latin letters, the preview
  and the address visitors reach are the same every time.
- **SC-007**: No request by a user reveals or changes another user's link, or confirms that it exists in the
  dashboard.
- **SC-008**: After any user is deactivated or removed, all of their links that worked before still work.
- **SC-009**: Every new page passes an automated accessibility check with no serious problems, in light and dark, and
  has no sideways scrolling on a screen 360 pixels wide.

## Assumptions

**Left to later features**

- Expiry, fallback address, link password, the "expired" status and QR codes arrive with 003, as in the PRD's
  milestones. The redirect checks for them are added in their place in the order then.
- Click counts, and sorting by clicks, arrive with 004, because clicks are not recorded before it. Visits made before
  004 are never counted.
- The link details page (statistics and QR code) arrives with those features. Until then, a link has only its row in
  the list and its edit page.
- The number of active API keys in the removal confirmation arrives with 005.

**Choices where the PRD is silent**

- Deletion is final for people using Penny. The record stays in the database only to keep the slug taken.
- A slug that is taken, whether by an active, disabled, deleted or someone else's link, always gives the same "already
  taken" message.
- "Penny's own host" is the currently configured one. Penny does not know about old domains.
- A destination without `http://` or `https://` is refused with a hint, not completed automatically. Penny does not
  check that a destination exists.
- Two links may have the same destination.
- Titles have up to 200 characters. Links without a title come last when sorting by title.
- The number of links on the removal page leaves out deleted ones, although they move too.
- If two people edit a link at the same time, the last save wins.
- A short address with anything after the slug, even a slash, is "not found".
- People's changes to their own links are not in the audit log; the PRD asks only for admin changes to others' links.

**Dependencies**

- Builds on 001: accounts, roles, sign-in, user removal, audit log, settings and shared style.
- The final domain remains an open question in the PRD. It does not block 002.
