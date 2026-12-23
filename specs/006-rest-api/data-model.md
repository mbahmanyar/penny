# Data Model: REST API

Extends the [005 data model](../005-analytics/data-model.md). Migration `0006`.

## api_keys: new table

| Column | Type | Rules |
| --- | --- | --- |
| id | bigint, primary key | Generated |
| user_id | bigint, references users, on delete cascade | The person the key acts for |
| name | text | Trimmed, 1 to 100 characters, no control characters |
| key_hash | bytea, unique | SHA-256 of the whole key, 32 bytes |
| last4 | text | The last 4 characters |
| scope | text | `read` or `read-write` |
| expires_on | date, may be null | The last day the key works, in the instance time zone |
| last_used_at | timestamptz, may be null | Accurate to about a minute |
| revoked_at | timestamptz, may be null | Never emptied again |
| created_at | timestamptz | |

Index: `(user_id)`. Only `last_used_at` and `revoked_at` ever change.

**States**: active until it is revoked, its last day is over, or its owner is deactivated. Reactivating the owner makes the key active
again; the other two are final, except that a new time zone can move the end of the last day by hours.

## users, links, clicks, audit_log: unchanged

New events in the audit log, with source `web`: `api_key_created` and `api_key_revoked`. The target is the key's name and last 4
characters.

## In memory only

| What | Content | Kept |
| --- | --- | --- |
| Own-links-only mark | On the user that a key stands for | During the request |
| Counted requests | Times of a key's requests, by the key's ID | 1 minute |

## Rules that need care

| Rule | How it is kept |
| --- | --- |
| The key is never stored | Only the hash and last 4 characters reach the database; the page gets the key straight from the service |
| Removal deletes keys with the user | The foreign key, within the existing transaction. The confirmation counts active keys |
| A key made while its owner is being removed | It is deleted too, or the foreign key refuses it, and the person gets "not found" |
| A person revokes only their own keys | The query needs both the key's ID and the person's ID |
| Only own links | `SeesAllLinks` decides in `internal/links`; see [research.md](research.md) |
| Half a change is never saved | Fields, password and status change in one transaction |
