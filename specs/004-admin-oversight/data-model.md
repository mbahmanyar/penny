# Data model: Admin oversight of links

## Migration `0004_link_holds`

```sql
ALTER TABLE links
    ADD COLUMN held_at     timestamptz,
    ADD COLUMN held_by     bigint REFERENCES users (id) ON DELETE SET NULL,
    ADD COLUMN held_reason text NOT NULL DEFAULT '' CHECK (char_length(held_reason) <= 200),
    ADD CONSTRAINT links_held_only_when_off CHECK (held_at IS NULL OR disabled_at IS NOT NULL),
    ADD CONSTRAINT links_hold_details_only_when_held CHECK (held_at IS NOT NULL OR (held_by IS NULL AND held_reason = ''));
```

Existing links get no hold. Redirects read none of these columns.

## Link

New fields, as `internal/links` shows them:

| Field | Meaning |
| --- | --- |
| `HeldAt *time.Time` | When an admin switched off this link while someone else owned it. Set means held |
| `HeldBy string` | That admin's name; empty if the admin was removed |
| `HeldReason string` | The reason as typed, or empty |

Methods:

- `MayChange(actor) bool`: the actor owns the link. Decides edit, password changes and delete.
- `MayEnable(actor) bool`: the link is not held, or the actor is an admin.

## States

```text
active ──disable by owner──▶ off (owner)
active ──disable by admin, not owner──▶ held
off (owner) ──disable by admin, not owner──▶ held        (disabled_at kept)
off (owner) ──enable by owner or admin──▶ active
held ──enable by any admin──▶ active                      (held_at, held_by, held_reason cleared)
held ──enable by owner, not admin──▶ refused (ErrHeld)
held ──disable by any admin──▶ held, unchanged
held ──owner deletes──▶ deleted
```

Expiry is independent, as in 003: a held link that has also expired still counts as disabled.

## Input rules

| Field | Rule | Problem |
| --- | --- | --- |
| `reason` | Optional. Trimmed. At most 200 characters. No control characters, as for titles. Used only when an admin holds someone else's link; ignored otherwise | "Use at most 200 characters." or the title rule's message |

## Audit log

Unchanged events. After this feature an admin's entries for someone else's link are only `link_disabled` and `link_enabled`.
The target stays the link ID and slug; the reason is never written.

## Queries

- `GetLink`: adds `held_at`, `held_reason` and the holding admin's name through a left join on `held_by`.
- `ListLinks`: adds `held_at`, for the badge and the actions.
- `HoldLink`: sets `held_at`, `held_by`, `held_reason`, and `disabled_at` if it is null.
- `SetLinkDisabled`: when switching on, also clears the three hold columns.
- `LockLink`, the visibility rule and `MoveLinks` are unchanged.
