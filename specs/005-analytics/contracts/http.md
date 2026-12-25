# Contract: Analytics pages, files and counting

Extends the contracts of [002](../../002-links/contracts/http.md), [003](../../003-qr-expiry-password/contracts/http.md) and
[004](../../004-admin-oversight/contracts/http.md), which still apply unless changed here.

## Counting, on `/{slug}`

Answers to visitors do not change. What is recorded:

| Request | Answer | Recorded |
| --- | --- | --- |
| GET | 302 to the destination | One click |
| POST, right password or no password set | 303 to the destination | One click |
| GET or POST | Redirect to the fallback address | Nothing |
| GET or POST | Password page, 403, 404, 410, 422, 429 or 503 | Nothing |
| HEAD | Any | Nothing |
| Any | `/`, dashboard pages, static files | Nothing |

A click is marked as a scan if the query has exactly one `src`, with the value `qr`. No cookie is set for counting.

## Signed in

| Method | Path | Result |
| --- | --- | --- |
| GET | `/app/analytics` | New: the overview |
| GET | `/app/analytics.csv` | New: its file |
| GET | `/app/links/{id}` | Changed: also shows the link's figures, and accepts the range |
| GET | `/app/links/{id}/clicks.csv` | New: the link's file |
| GET | `/app` | Changed: a "Clicks" column, labelled as all time; two more sort orders |
| GET | `/app/links/{id}/delete` | Changed: says that the figures disappear, and that disabling keeps them |

The main navigation gets "Analytics" after "Links".

**Parameters**

| Name | Values | Where | Default |
| --- | --- | --- | --- |
| `range` | `24h`, `7d`, `30d`, `90d`, `custom` | All four analytics addresses | `30d` |
| `from`, `to` | `YYYY-MM-DD`, first and last day; only with `custom` | All four | None |
| `tag` | One tag | Overview and its file | All |
| `owner` | `all` or a user's ID; ignored for users who are not admins | Overview and its file | Own links |
| `sort` | Also `clicks` (most first) and `clicks-asc` | `/app` | Newest |

Unknown values of `range` and `sort`, and an `owner` that is neither `all` nor a number, count as not set. A tag that no link has, or
the ID of an unknown user, gives no clicks, as in the list. Clicks sort before the date, so links with the same number are newest
first.

**On the page**, in this order: range and filters; total clicks and unique visitors, with the note about returning visitors; clicks
by bots that were left out, if any; clicks over time with its table; breakdowns; QR code compared with others; top links (overview only);
the download. The time zone is named. Without clicks, one sentence takes the place of charts and breakdowns.
If no click has a known country, the countries are left out.

## Files

`text/csv; charset=utf-8`, sent as a download, with `private, no-store`. The name holds the range:
`penny-clicks-2026-11-23-to-2026-12-22.csv`, or `summer-sale-clicks-….csv` for one link.

| Column | Content |
| --- | --- |
| `day` | `YYYY-MM-DD` in the instance time zone |
| `short_address` | The full short address |
| `title` | As entered, or empty |
| `tags` | Joined with a comma and a space |
| `owner` | The owner's name |
| `clicks` | Without bots |
| `unique_visitors` | On that day, for that link |

One row per link and day with clicks, by day and then slug. A range without clicks gives the first line only. A cell that starts with
`=`, `+`, `-` or `@` gets a `'` in front.

## Statuses

| Case | Status |
| --- | --- |
| Figures or file of someone else's link, for a user; a deleted link; an unknown ID | 404, the same page as before |
| A custom range that is refused | 422: the page with a message beside the field and no figures; for a file, the same page |
| Not signed in | To the login page, as before |
