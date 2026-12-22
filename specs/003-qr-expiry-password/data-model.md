# Data Model: QR codes, expiry and link passwords

Extends the [002 data model](../002-links/data-model.md). Nothing new is stored for QR codes or unlocks.

## links: new columns

| Column | Type | Rules |
| --- | --- | --- |
| expires_at | timestamptz, nullable | Whole minutes. From this moment on, the link is expired |
| fallback_url | text | Up to 2,048 characters; empty when there is none. Kept even without an expiry |
| password_hash | text, nullable | argon2id in the format of 001; null when there is no password |

Migration `0003` adds the three columns. Existing links get no expiry, no fallback address and no password, and work as before.
No new index: a redirect still reads one row by its slug.

## Status

Worked out rather than stored. The list filter and the badge use the same rules, with the current time passed in.

| Status | Condition | Visitors get |
| --- | --- | --- |
| Deleted | `deleted_at` is set | 404 |
| Disabled | `disabled_at` is set | 410 |
| Expired | `expires_at` is set and not after now | 302 to `fallback_url`, or 410 if it is empty |
| Active | Otherwise | The password page if `password_hash` is set and the link is not unlocked; otherwise 302 |

"Has a password" is shown beside the status, not as a status of its own.

```text
            disable                    time passes
  Active <-----------> Disabled      Active ---------> Expired
     |       enable        |            ^                 |
     |                     |            +-----------------+
     +---------------------+--> Deleted     expiry moved later or removed
```

A link that is disabled and expired is shown as disabled. Enabling it makes it expired.

## Input rules

New fields, in addition to those of 002:

| Field | Cleaned | Refused when |
| --- | --- | --- |
| Expiry | Read in the instance time zone, to the minute | Not a date and time; a time skipped by a clock change; changed and not in the future |
| Fallback address | Trimmed | As a destination: too long, not `http` or `https`, no host, control characters, or Penny's own host |
| Password | Not trimmed; empty means "keep the current one" | Fewer than 4 or more than 128 characters, or control characters |
| Remove password | A checkbox | Ticked together with a new password |

An expiry submitted with the same text as the stored one, shown in the instance time zone, keeps the stored moment unchecked.

## Unlock proof

Kept in the visitor's browser only, in a cookie per link.

| Part | Content |
| --- | --- |
| Name | `penny_unlock_<slug>`; with the `__Host-` prefix when `BASE_URL` is HTTPS |
| Value | `<expiry as Unix seconds>.<HMAC-SHA256 in base64url>` |
| Signed text | The slug and the expiry |
| Key | The link's `password_hash` |

It is valid while the expiry has not passed and the signature matches the current hash. A new password, or removing it, makes
every earlier proof worthless.

## Wrong-password limit

In memory, in the same limiter as sign-in, under its own key.

| Key | Limit | Window |
| --- | --- | --- |
| Link ID and visitor address block (IPv6 /64) | 5 wrong passwords | 10 minutes |

## audit_log

No new events. A change by an admin to another person's expiry, fallback address or password is a `link_edited` entry, whose
`target` is the link's ID and slug as in 002.

## Rules that need care

| Rule | How it is kept |
| --- | --- |
| A right password never opens a deleted, disabled or expired link | Submitting runs the same checks, in the same order, before the password |
| No password is shown or logged | Only the hash is read back; forms never fill the field; logs hold route patterns only |
| Removal keeps everything | The three columns are on the row that moves |
| An expired link stays editable | An unchanged expiry is kept without the future check |
