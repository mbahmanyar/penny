# Feature Specification: Admin oversight of links

**Feature Branch**: `feature/004-admin-oversight`

**Created**: 2026-12-22

**Status**: Draft

**Input**: User description: "Admin must see all user links, active and deactivate them, cannot modify them."

Until now an admin could do everything with every link that its owner could. From now on an admin **oversees** other
people's links: they can see each one and switch it off or on again, but only the owner changes or deletes it. The
terms **visitor**, **user**, **admin**, **owner** and **slug** mean the same as in [002](../002-links/spec.md). A link
is **someone else's** for an admin when another person owns it, another admin included.

This narrows rules of [002](../002-links/spec.md) and [003](../003-qr-expiry-password/spec.md) that let admins edit
and delete every link. `docs/prd.md` was changed first to match.

## Clarifications

### Session 2026-12-22

- Q: May an admin delete a link that someone else owns? → A: No. Only the owner deletes a link; admins can disable it.
- Q: When an admin switches off someone else's link, may its owner switch it back on? → A: No. It stays off until an admin switches it on; the owner can still edit it.
- Q: When an admin switches off someone else's link, what should its owner see about why? → A: Which admin did it and when, plus an optional short reason the admin may type.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Stop a problem link (Priority: P1)

An admin hears that a short link leads somewhere it should not. They find it among everyone's links, open it to see
where it leads and who owns it, and switch it off. The owner cannot simply switch it back on: they can fix the link,
and an admin switches it on again.

**Why this priority**: Oversight is the reason an admin sees other people's links at all. Switching a link off stops
any harm at once and can be undone, so it is the one action an admin needs on someone else's link.

**Independent Test**: As an admin, find another user's link through "All links", open its page, disable it, check that
visitors get the "no longer available" answer, then enable it and check that it redirects again.

**Acceptance Scenarios**:

1. **Given** links owned by several people, **When** the admin chooses "All links" or a person in the owner filter,
   **Then** they see those links with their status, as before.
2. **Given** another user's link, **When** the admin opens its page, **Then** they see its short address, where it
   leads, its tags, expiry, fallback address, whether a password is set, its status, its owner and its QR code, and can
   download the code.
3. **Given** another user's active link, **When** the admin disables it from the list or from its page, **Then**
   visitors get "no longer available", and the audit log records who did it. On the link's page the admin may type a
   short reason first; from the list there is none.
4. **Given** someone else's link that an admin disabled, **When** any admin enables it, **Then** it redirects again.
5. **Given** someone else's link that an admin disabled, **When** its owner opens it or finds it in the list, **Then**
   they see which admin switched it off and when, and the reason if one was given. They are not offered to switch it
   on, and can still edit or delete it.
6. **Given** someone else's link that an admin disabled, **When** its owner tries to enable it another way, **Then** it
   is refused with a page saying that an admin switched it off, and it stays off.
7. **Given** a link its owner switched off, **When** the owner switches it on, **Then** it redirects again, as before.

---

### User Story 2 - Owners keep control of their links (Priority: P1)

A user's links say what the user decided. An admin cannot change where a link leads, its title, tags, UTM fields,
expiry, fallback address or password, and cannot delete it. The pages do not offer these actions on someone else's
link, and trying them another way changes nothing.

**Why this priority**: This is the change that was asked for. Without it, an admin can still quietly redirect someone
else's link, which defeats the point of owning it.

**Independent Test**: As an admin, open another user's link and confirm that there is no Edit or Delete; then open its
edit address and send its edit and delete forms directly, and confirm that each is refused and the link is unchanged.

**Acceptance Scenarios**:

1. **Given** another user's link, **When** the admin opens its page or finds it in the list, **Then** no action to edit
   or delete it is offered, and the page says that only its owner can change it.
2. **Given** another user's link, **When** the admin opens its edit form or delete confirmation by its address, or
   sends a change or a deletion directly, **Then** it is refused with a page saying that only the owner can change the
   link, and the link is exactly as before.
3. **Given** a link owned by another admin, **When** an admin who is not its owner tries to edit or delete it, **Then**
   it is refused in the same way.
4. **Given** a refused attempt, **When** the audit log is read, **Then** it holds no edit or deletion for it.
5. **Given** their own link, **When** an admin or a user edits or deletes it, **Then** everything works as before.

---

### User Story 3 - Links that become the admin's own (Priority: P2)

When an admin removes a user, that user's links move to the admin, as before. They are then the admin's own links,
which the admin can edit and delete like any other link of theirs.

**Why this priority**: Without it, links of people who have left could never be changed again. It follows from the
existing removal rule and needs no new action.

**Independent Test**: Remove a user who owns a link, then edit and delete that link as the admin who removed them.

**Acceptance Scenarios**:

1. **Given** a user with links, **When** an admin removes the user, **Then** the links belong to that admin, who can
   edit and delete them.
2. **Given** a deactivated user's link, **When** an admin opens it, **Then** they can disable or enable it but not edit
   or delete it, as for any other user's link.

---

### Edge Cases

- **Another admin's link**: only its owner changes or deletes it. Admins oversee each other's links like anyone else's.
- **A link whose owner is deactivated**: nobody can change it until the owner is reactivated. An admin who needs to
  change it removes the owner, and the link becomes the admin's own.
- **A link with a password**: the admin sees that a password is set, never the password, and cannot set, replace or
  remove it. They can still disable the link.
- **An expired link**: the admin cannot move its expiry. They can disable it, and the owner can change it.
- **A link the owner already switched off**: an admin can still switch it off. From then on it counts as switched off
  by an admin, and only an admin can switch it on.
- **An owner who is an admin**: if another admin switches off their link, they can switch it on again themselves,
  because they are an admin too.
- **A user removed while an admin holds their link off**: the link moves to the removing admin, still switched off,
  and that admin can switch it on.
- **The reason after switching on**: it is cleared when the link is switched on, and a later stop starts without one.
- **The admin who switched it off is removed later**: the owner sees that an admin switched it off, and when, without a
  name.
- **The owner deletes a link that an admin switched off**: allowed. The link is gone for good, as for any deletion.
- **Owner and admin at the same time**: the owner saves a change while the admin disables the link. Both take effect:
  the link is disabled and carries the owner's change.
- **An admin's attempt and a user's attempt look different**: a user who tries someone else's link gets "not found",
  because they may not know it exists. An admin can see the link, so they are told that only the owner can change it.
- **A form opened before this change**: an admin who opened another user's edit form before the change and submits it
  afterwards is refused, and nothing is saved.
- **Earlier audit entries**: edits and deletions that admins made before this change stay in the audit log as they are.

## Requirements *(mandatory)*

### Functional Requirements

**Seeing**

- **FR-001**: An admin MUST be able to see every link that is not deleted, through the "All links" choice and the owner
  filter of the list, as before.
- **FR-002**: An admin MUST be able to open the page of any link that is not deleted, with its short address, settings,
  status, owner and QR code, and download the code. A link password is shown only as "set", as before.

**Switching off and on**

- **FR-003**: An admin MUST be able to disable and enable any link that is not deleted, from the list and from the
  link's page, also one that is already switched off by its owner. Doing so on someone else's link MUST be written to
  the audit log, as before.
- **FR-013**: A link that an admin switched off while someone else owned it MUST stay off until an admin switches it
  on. Its owner MUST NOT be able to switch it on, through the pages or directly; an attempt MUST be refused with a page
  saying that an admin switched it off, and MUST change nothing.
- **FR-014**: On such a link, the owner's list MUST say that an admin switched it off, and its page MUST say which admin
  and when, with the reason if one was given. Neither MUST offer the owner to switch it on. The owner MUST still be able
  to edit and delete it.
- **FR-016**: When switching off someone else's link from its page, an admin MAY type a reason of up to 200 characters,
  under the text rules of a link title. It is shown to the owner and to admins as typed, as plain text, while the link
  stays off, and is cleared when it is switched on. It MUST NOT be written to the audit log.
- **FR-015**: A link that its owner switched off MUST stay switchable on by its owner and by admins, as before.

**No changes to someone else's link**

- **FR-004**: An admin MUST NOT be able to change any setting of someone else's link: destination, title, tags, UTM
  fields, expiry, fallback address, or password (setting, replacing or removing it).
- **FR-005**: An admin MUST NOT be able to delete someone else's link.
- **FR-006**: On someone else's link, the dashboard MUST NOT offer edit or delete, and MUST say that only its owner,
  named, can change it.
- **FR-007**: Every way of editing or deleting MUST enforce FR-004 and FR-005, not only the pages that offer the
  actions. An admin who opens the edit form or the delete confirmation of someone else's link by its address, or sends
  a change or deletion directly, MUST get a page saying that only the owner can change the link, MUST NOT see the form,
  and the link and the audit log MUST stay unchanged.
- **FR-008**: For a user who is not an admin, someone else's link MUST stay indistinguishable from one that does not
  exist, as before.

**Owners**

- **FR-009**: The owner of a link, admin or not, MUST keep every right over it that they had before: edit, disable,
  enable and delete. The one exception is FR-013: an owner who is not an admin cannot switch on a link that an admin
  switched off.
- **FR-010**: Links that move to an admin when a user is removed MUST become that admin's own links.

**Quality**

- **FR-011**: Automated tests MUST cover, for an admin and someone else's link, each refused change of FR-004, the
  refused deletion, the refused edit form and delete confirmation, and that disabling and enabling still work; for the
  owner of a link an admin switched off, the refused enabling and that editing and deleting still work; and, for the
  admin's own links and links moved to them, that editing and deleting still work.
- **FR-012**: Changed pages MUST follow the shared style, keyboard, phone and security rules of 001.

### Key Entities

- **Link**: its owner is the only person who can change or delete it. Any admin can disable or enable it. A switched-off
  link now also records whether an admin switched it off while someone else owned it, which admin, when, and an
  optional reason. This decides who may switch it on again, and tells the owner whom to ask.
- **Audit log entry**: unchanged. After this feature, an admin's entries for someone else's link are only "disabled"
  and "enabled".

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: Every attempt by an admin to change or delete someone else's link, through the pages or sent directly, is
  refused, and leaves the link and the audit log unchanged.
- **SC-002**: Starting from the list, an admin can find any link among 1,000 by its slug or title and disable it in
  under 30 seconds.
- **SC-003**: For their own links, users and admins notice no difference, except on a link an admin switched off:
  every other action that worked before still works, with the same pages.
- **SC-004**: After this feature is deployed, the audit log holds no edit or deletion by an admin of someone else's link.
- **SC-005**: Every attempt by an owner who is not an admin to switch on a link that an admin switched off is refused,
  and the link stays off.

## Assumptions

- "Active and deactivate them" means enabling and disabling links, which already exist as actions. It does not mean
  users, whose deactivation is unchanged.
- Admins of other people's links include other admins: the rule depends on who owns a link, not on roles.
- An admin who must change a link of someone who has left removes that person, after which the link is theirs. There
  is no way to move a single link between people ("Moving a link between users" is under "Later" in the PRD).
- API keys and MCP already reach only their owner's own links, so nothing about them changes here.
- Nothing about redirects, QR codes, expiry or passwords changes for visitors.
- This feature builds on 003, which is merged into `dev`.
