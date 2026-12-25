# Quickstart: checking the MCP server

How to prove the finished feature works. Details are in [contracts/](contracts/) and [data-model.md](data-model.md).

## Run the tests

```sh
docker compose -f compose.test.yaml up -d --wait
export TEST_DATABASE_URL=...   # value given in README.md
go test ./...
```

## Prepare

Start Penny as in the README, with an admin and a user A, each with a link and an API key that may write, and a second key of A that may only
read. Give one link of A clicks. Build the connector with the README's command and enter it in an assistant with A's first key.

## Check by hand

| # | Do | Expect | Story |
| --- | --- | --- | --- |
| 1 | With a timer and only the README, go from a running Penny to a first link made by the assistant | Under 10 minutes (SC-001); the short address leads to the page with the UTM fields | 1, 2 |
| 2 | Look at the assistant's list of tools | Exactly four; three marked as reading only, where the assistant shows it | 1, 4 |
| 3 | Ask for a link to a sale for an Instagram campaign, without naming UTM fields | Source, medium and campaign filled in by the rules and shown to you | 1 |
| 4 | Ask for a link without saying what it is for | The assistant asks | 1 |
| 5 | Ask for a link with a slug, two tags and an end on a certain evening; then for the same slug again | As asked, with the right time zone; then told that it is taken | 1 |
| 6 | Run `penny mcp` in a terminal without settings, with an incomplete key, and with `http://links.example.com` | Exit code 1, each problem named, no key shown | 2 |
| 7 | Stop Penny, ask for the list, start Penny, ask again | Told that Penny cannot be reached; then it works without a restart | 2 |
| 8 | Use the read-only key: ask for figures, then for a new link | Works; told that the key may only read | 2 |
| 9 | Revoke the key in use and ask for the list | Told to check the key in the settings | 2 |
| 10 | Ask for everything about one link in a certain month | The same numbers as the link's page for these days | 3 |
| 11 | Ask how all links did, then those with one tag, and which was best | The same numbers and top links as the page "Analytics" | 3 |
| 12 | With more than 25 links, ask for all | Every link once | 3 |
| 13 | Ask to change, disable and delete a link, and to set a password | Nothing happens; sent to the dashboard | 4 |
| 14 | With the admin's key, ask for figures of A's link by its ID, and for the overview | The same answer as for ID 999999; only the admin's own clicks | 4 |
| 15 | Close the assistant and look at the running processes, on Windows and one other system | No `penny` left | 2 |
| 16 | Search the assistant's log of the connector and Penny's log for the key | Not found | 4 |
| 17 | Make 10 everyday requests in plain words that cover all tools | At least 9 work without explaining a tool (SC-002) | all |
| 18 | Ask for 10 links on different channels, some of them twice | At least 9 without being asked for UTM fields; the same channel gets the same names (SC-011) | 1 |
| 19 | Compare the time of a call with the same request by `curl`, 20 times each | Less than 0.1 seconds more on average (SC-008) | all |
| 20 | Repeat 1 to 3 with a second assistant, and start the files on Windows, macOS and Linux | They work (SC-010) | 1, 2 |
| 21 | Load `/api/openapi.yaml` into an API tool and call the overview from there | Works, and the fields are as described | 3 |

Only the maintainer can do the parts of 15 and 20 that need a Mac or a second assistant.
