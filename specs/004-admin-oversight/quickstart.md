# Quickstart: checking admin oversight

How to prove the finished feature works. Details are in [contracts/http.md](contracts/http.md) and [data-model.md](data-model.md).

## Run it

Start Penny as in the [003 quickstart](../003-qr-expiry-password/quickstart.md), on a copy of a 003 database with links that
have passwords and expiries. Existing links must keep working unchanged. Have two admins (Admin 1, Admin 2) and two users
(A, B), with links of each.

## Run the tests

```sh
docker compose -f compose.test.yaml up -d --wait
export TEST_DATABASE_URL=...   # value given in README.md
go test ./...
```

## Check by hand

| # | Do | Expect | Story |
| --- | --- | --- | --- |
| 1 | As Admin 1, choose "All links" | Everyone's links, with status | 1 |
| 2 | Open A's link | Its page and QR code; no Edit or Delete; "Only A can change this link" | 2 |
| 3 | Open A's edit address, and post its edit and delete forms with curl and Admin 1's session | 403 each time; the link unchanged; no new audit entry | 2 |
| 4 | Do the same with Admin 2's link | 403 | 2 |
| 5 | Disable A's link from its page with the reason "Leads to an old offer" | Visitors get 410; audit has `link_disabled` without the reason | 1 |
| 6 | As A, open the link and the list | "Admin 1 switched this link off on …", the reason, "Off by admin"; no Enable | 1 |
| 7 | As A, post the enable form with curl | 403; still off | 1 |
| 8 | As A, edit the link's destination | Saved; still off | 1 |
| 9 | As Admin 2, enable it | Redirects again; the reason is gone | 1 |
| 10 | As A, switch the link off; then, as Admin 1, disable it from the list | Held, without a reason; A cannot enable it | 1 |
| 11 | As Admin 1, edit and delete your own link | Works as before | 2 |
| 12 | Remove B while one of B's links is held | The link moves to Admin 1, still off; Admin 1 can edit, delete and enable it | 3 |
| 13 | Hold a link of A as Admin 2, then remove Admin 2 | Still held; A sees "An admin switched this link off" | 3 |
| 14 | As A, try to open B's link page by its address | 404, as before | 2 |
| 15 | Type `<b>hi</b>` as a reason | Shown as text, not bold | 1 |
| 16 | Turn JavaScript off and repeat 5 and 9 | Everything works | 1 |

## Check in the browser

The link page as an admin on someone else's link, the link page and list as the owner of a held link, and the refusal page,
in light and dark: 360 pixels wide without sideways scrolling, every action by keyboard with visible focus, no serious
problems in an automated accessibility check, and no console errors.

## Check for leaks

Search the audit log and the logs for the reasons used above. Expected: none.

## Finished when

- Everything above passes from a fresh clone, and on a copy of a 003 database.
- The checks under "Before merging" in the README pass.
