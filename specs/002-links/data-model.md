# Data Model: Links

Follows the conventions of [001](../001-foundation/data-model.md). Expiry, fallback address and password are added in 003, and the
click count in 004.

## links

| Column | Type | Rules |
| --- | --- | --- |
| id | bigint | Primary key |
| user_id | bigint | The owner. References `users` without a cascade |
| slug | text | Unique, deleted links included. 3 to 50 characters from `a-z`, `0-9`, `-` and `_`, enforced by a check |
| destination | text | 1 to 2,048 characters, as typed after trimming |
| title | text | Up to 200 characters; empty when there is none |
| tags | text array | Up to 10; empty when there are none |
| utm | jsonb | An object with `source`, `medium`, `campaign`, `term`, `content`; empty fields are left out |
| disabled_at | timestamptz, nullable | Set while the link is disabled |
| created_at | timestamptz | Default now |
| deleted_at | timestamptz, nullable | Set once, never cleared |

**Indexes**: unique on `slug`, which serves every redirect; and `(user_id, created_at DESC, id DESC)` for links that are not deleted.

**Status**, worked out rather than stored:

| Status | Condition | Visitors get |
| --- | --- | --- |
| Deleted | `deleted_at` is set | 404 |
| Disabled | `disabled_at` is set | 410 |
| Active | Otherwise | 302 |

```text
            disable
  Active <-----------> Disabled
     |       enable        |
     +---------------------+--> Deleted (row and slug stay)
```

The owner or any admin can make each change, whoever made the last one.

## Input rules

| Field | Cleaned | Refused when |
| --- | --- | --- |
| Destination | Trimmed | Empty, too long, not `http` or `https`, no host, control characters, or Penny's own host |
| Slug | Trimmed, lowercased | Wrong length or characters, reserved, or ever used |
| Title | Trimmed | Over 200 characters, or control characters |
| Tags | Split at commas, trimmed, lowercased; empty ones and duplicates dropped | More than 10, one over 50 characters, or control characters |
| UTM fields | Trimmed; letter case kept | Over 200 characters, or control characters |

Lengths count characters, not bytes.

## audit_log

New events, written only when the person who acts is not the owner. `target` is the link's ID and slug, for example
`42 summer-sale`.

| Event | Written when an admin |
| --- | --- |
| `link_edited` | Saves another person's link |
| `link_disabled`, `link_enabled` | Changes its state; repeating the current state writes nothing |
| `link_deleted` | Deletes it |

`user_removed` already records a removal, which is also when the links move.

## Rules that need care

| Rule | How it is kept |
| --- | --- |
| A slug is never reused | Unique constraint over all rows, and rows are never deleted |
| A slug never changes | No query updates it |
| No link without an owner | Foreign key without a cascade; links move in the transaction that removes the user |
| Users see only their own links | The condition is part of every dashboard query |
| Change and audit entry belong together | Same transaction |
