# Research: Admin oversight of links

There were no open questions after clarify. These are the design choices, each with what was rejected.

## R1. How a hold is stored

- **Decision**: three nullable columns on `links`: `held_at` (when an admin held it; set means held), `held_by` (the admin,
  set to null if that admin is removed) and `held_reason` (empty unless given).
- **Rationale**: "held" must survive the removal of the admin who held it (spec edge case), so it cannot be read from
  `held_by`. A time answers both "is it held" and "when" (FR-014). `disabled_at` keeps meaning "off since", which may be
  earlier when the owner had already switched the link off.
- **Alternatives**: a `holds` table, which adds a join and a lifecycle for one value per link; a boolean plus reusing
  `disabled_at`, which shows the wrong time when an admin holds a link the owner had already switched off.

## R2. What an admin gets for an owner-only action

- **Decision**: a new `links.ErrOwnerOnly`, shown as a 403 page that names the owner: "Only Ali can change this link."
- **Rationale**: the admin can see the link anyway, so a 404 would be false and confusing (spec edge case). A user who may
  not see the link still gets 404, because the lookup already hides it from them before ownership is checked.
- **Alternatives**: 404 for everyone, which hides nothing from an admin and misleads them; a redirect back to the link page
  with a notice, which hides that the request was refused.

## R3. Order of checks in Edit

- **Decision**: Edit loads the link with the existing visibility rule, refuses with `ErrOwnerOnly` if the person is not the
  owner, and only then reads the form. The change itself checks ownership again under the row lock.
- **Rationale**: an admin must not get field errors for a link they cannot change, and must not be able to probe what the
  form would accept. The second check covers a change of owner between the two steps (user removal).
- **Alternatives**: validating first, as today, which shows field errors on a refused change.

## R4. Holding a link that is already off

- **Decision**: an admin's disable of someone else's link sets the hold if there is none, whether or not the link is
  already off; it keeps `disabled_at` if already set. A link that is already held is left as it is.
- **Rationale**: FR-003 lets an admin hold a link the owner switched off, otherwise the owner could get around a hold by
  switching off first. Leaving an existing hold alone keeps the first admin's name and reason, and makes a double click
  harmless.
- **Alternatives**: replacing the hold on every disable, which loses the first reason; refusing to disable a disabled
  link, which leaves the owner in control.

## R5. The reason

- **Decision**: optional, up to 200 characters, under the text rules of a title (no control characters, trimmed). Typed only
  on the link page's Disable form; the list's one-click Disable sends none. Shown as plain text to the owner and to admins
  while the link is held; cleared on enable. Not written to the audit log.
- **Rationale**: it tells the owner what to fix without making every stop slower (clarify answer 3). Reusing the title rules
  keeps one set of text rules. Templates escape it like any other text.
- **Alternatives**: a required reason, which slows down an urgent stop; storing the reason in the audit log, which would put
  free text in a table meant for events.

## R6. What the owner and others see

- **Decision**: `Link` gains `HeldAt`, `HeldBy` (the admin's name, empty if removed) and `HeldReason`, and a method
  `Link.MayChange(actor)` and `Link.MayEnable(actor)`. Pages use these to decide what to offer; the service uses the same
  rules when the change is made.
- **Rationale**: one definition of "may" for the pages and the service avoids a page offering what the service refuses.
- **Alternatives**: checks written in the templates, which would be a second copy of the rules.

## R7. Removal of users and admins

- **Decision**: no new code. Removing a user moves their links, with any hold, to the removing admin, who as an admin may
  enable them. Removing an admin who held links sets `held_by` to null through the foreign key; the hold stays.
- **Rationale**: the rules follow from ownership and roles, so removal needs no special case.
- **Alternatives**: clearing holds on removal, which would switch links back on that an admin stopped.

## R8. Building on 003

- **Decision**: 004 starts after 003 is merged into `dev`, on `feature/004-admin-oversight` from `dev`.
- **Rationale**: 004 changes the link page, the password fields and the permission tests that 003 adds. Starting from the
  unmerged 003 branch would tie the two merges together.
- **Alternatives**: branching from `feature/003-qr-expiry-password`, which works but makes 004 wait for 003 anyway.
