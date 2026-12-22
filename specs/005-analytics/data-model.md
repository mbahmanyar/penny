# Data Model: Click analytics

Extends the [004 data model](../004-admin-oversight/data-model.md). Migration `0005`.

## clicks: new table

| Column | Type | Rules |
| --- | --- | --- |
| id | uuid, primary key | Random, made by Penny before writing, so a repeated write is recognised |
| link_id | bigint, references links | Links are never removed from the table, so no cascade |
| ts | timestamptz | When the visit was answered |
| country | text | Two capital letters, or empty for unknown |
| device | text | `desktop`, `mobile`, `tablet`, or empty for unknown |
| os | text | A name from Penny's list, or empty |
| browser | text | A name from Penny's list, or empty |
| referrer_domain | text | Host in lowercase, up to 253 characters, or empty |
| is_qr | boolean | The visit had exactly `src=qr` |
| is_bot | boolean | Left out of all figures and of `click_count` |
| visitor_hash | bytea | 16 bytes; see below |

Indexes: `(link_id, ts)` for one link, and `(ts)` for the overview. Rows are never changed.

## links: new column

| Column | Type | Rules |
| --- | --- | --- |
| click_count | bigint, default 0 | Clicks since counting began, without bots. Never below 0 |

Existing links start at 0. The column only changes in the transaction that adds the clicks. Deleting old clicks by hand does not lower it.

## In memory only

| What | Content | Kept |
| --- | --- | --- |
| Visit | Time, link, visitor address, browser name, referrer, country header, QR mark | Until the worker takes it, normally milliseconds |
| Waiting click | The columns above | Until written; at most 10,000 |
| Daily secret | 32 random bytes and their day | Until the first click of another day, or a restart |
| Lost clicks | A number | Until logged |

**Visitor mark**: the first 16 bytes of HMAC-SHA256 with the daily secret over the visitor's address and browser name.

## Range

| Range | Starts | Ends | Grouped by |
| --- | --- | --- | --- |
| 24 hours | The start of the hour, 23 hours ago | Now | Hour |
| 7, 30, 90 days | The start of the day, 6, 29 or 89 days ago | Now | Day |
| Custom | The start of the first day | The end of the last day, or now if earlier | Day |

Days and hours follow `TIMEZONE`. A custom range is refused if a day is missing or does not exist, the last is before the first, or
the first is before 2026 or after today.

## Figures

| Figure | How it is counted |
| --- | --- |
| Clicks | Rows in the range that are not bots |
| Unique visitors | Different `visitor_hash` values among them |
| Left out | Rows in the range that are bots |
| Over time | Clicks per hour or day, with zeros |
| Breakdowns | Clicks per value, the 10 largest and "Other". Ties are in alphabetical order |
| QR code | Clicks with `is_qr`, and all others |
| Top links | The 10 links with the most clicks; overview only |

**Which links**: one link that the person may see; or all links that are not deleted, of the chosen owner, with the chosen tag today.
Users always get only their own.

## Rules that need care

| Rule | How it is kept |
| --- | --- |
| No click counted twice | Random ID and `ON CONFLICT DO NOTHING`; the total grows by the rows really added |
| `click_count` matches the clicks | Same transaction. A test compares them after failures and retries |
| No address stored or logged | Only the worker's result reaches the database; errors are logged by code |
| Removal keeps the figures | `clicks` points to the link, whose `user_id` changes |
| Batches and removal do not block each other | Both first lock links in the order of their IDs; removal includes links the user held |
