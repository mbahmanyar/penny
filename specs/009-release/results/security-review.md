# Security review

- **Date**: 2026-12-27
- **Reviewed**: all of Penny at commit `c711f34`: dashboard, redirects, API, connector, server command, supplied configuration and
  documentation
- **How**: four separate reviews that read the code and sent requests to a running trial Penny. Every critical, high and medium finding was
  then reproduced or confirmed in the code, corrected, and tried again on the corrected version
- **Result**: no critical or high finding. All 10 medium findings are corrected. Of the low ones, 3 are accepted and the others corrected

Ratings are those of FR-012 in [spec.md](../spec.md).

## Areas

"Requests" means that they were sent to the trial Penny.

| Area | How it was checked | Result |
| --- | --- | --- |
| First setup | Code, existing tests; requests after setup | The token is random, only its hash is kept, and it is replaced at each start. A second admin cannot be made this way |
| Login, sessions and login limits | Code; requests, up to 20 at once; planted and copied cookies; times of 36 pairs of failed logins | Findings 1, 2, 4 and 9. Sessions end at once after logout, a password change, deactivation and removal. Answers do not show whether an account exists |
| What each role and API key can reach | Every route and connector tool as stranger, other user, owner, admin, and with keys that may read or write, are expired or revoked | Findings 3 and 5. Nobody reached another person's link, and other people's links look the same as missing ones |
| Forged requests from other websites | 11 addresses with 4 kinds of foreign origin; the API with a session cookie only | All refused |
| Injected text in pages, files and database requests | All templates, scripts and queries; script and quote text in every field and parameter | Finding 6. Pages always escape text, and database requests use parameters only |
| Where links may lead | About 30 addresses, with other schemes, control characters, and Penny's own host in many spellings | Finding 10. Only `http` and `https`, never Penny itself |
| Link passwords | Code; requests with changed, copied and expired proofs, 20 guesses at once | Finding 2. A proof opens only its own link, and ends when the password changes |
| Visitor addresses and proxy headers | 9 ways to fake an address; wrong settings; an untrusted sender | A faked header did not get past correct settings. Unsafe settings stop the start |
| Secrets in logs, errors and the database | Every logging call; marked texts in all fields, then a search through the complete log and database | Findings 11 and 13. No password, token, key or full visitor address was found |
| Protective headers and caching | 18 addresses with 3 methods | Present everywhere; nothing private is cached |
| Excessive requests | Code; size and time limits; cost of the slowest pages and of a password check; redirects beside large statistics, with the [load test](load-test.md) | Findings 1, 9, 18 and 19 |
| What the supplied installation exposes | Published ports, rights in the containers, image contents, CI, the backup script, and the nginx example in a trial | Findings 7, 8, 12, 14, 15 and 16. Only `127.0.0.1` is published, and the database has no port outside |

## Findings

All of them are corrected. Tests are in the folder of the code concerned.

| # | Rating | What was wrong | Correction | Test or check |
| --- | --- | --- | --- | --- |
| 1 | Medium | The limits on failed logins also stored refused attempts, with the text that was entered | Refused attempts store nothing, and a text that is no email is not kept | `TestRefusedAttemptsStoreNothing`, `TestTextsThatAreNoEmailShareACount` |
| 2 | Medium | The limits on wrong passwords did not count a wide IPv6 block as a whole | A further limit for each /48 block. The form advises longer link passwords | `TestLimitPerWideIPv6Block`, `TestWrongPasswordLimitPerWideIPv6Block` |
| 3 | Medium | Unused set-password links outlived a changed password or email, and the removal, deactivation or demotion of the admin who made them | They are cancelled in all these cases, and the user pages say so | `TestWhatEndsUnusedLinks`, `TestLinkCreatedWhileItsAdminLosesAccess` |
| 4 | Medium | A prepared login address could lead out of the dashboard after login | Only pages of the dashboard are accepted | `TestLoginReturnsOnlyToPenny` |
| 5 | Medium | A request to the API that was still being sent when its key was revoked was carried out | The key is checked once the whole request has arrived | `TestAKeyIsCheckedAfterTheWholeRequestArrived` |
| 6 | Medium | In CSV files, a formula was made harmless only at the start of a cell, although some spreadsheets start a cell elsewhere too | Every place where a spreadsheet may start a cell is covered | `TestSafeCells`, `TestSafeCellsAfterASemicolon` |
| 7 | Medium | The README could be read as advice to publish Penny's port on every network | It gives the full value and a warning | With the README's value, `docker compose config` shows `host_ip: 127.0.0.1` |
| 8 | Medium | Other accounts on the server could read `.env` | The README and the restore steps set its rights | After `chmod 600 .env`, a second user cannot read it |
| 9 | Low | A login waited for its password check without a time limit | At most 10 seconds | `TestSignInDoesNotWaitForever` |
| 10 | Low | Titles, names and addresses could hold invisible characters that change the direction of text | They are refused | `TestCheck` and the tests of titles and names |
| 11 | Low | A database password with certain special characters could appear in part in a connection error | Such a setting is refused, without showing it | Tests in `internal/config` |
| 12 | Low | Container logs had no size limit | Three files of 10 MB for each container | `docker inspect` shows the limit |
| 13 | Low | Postgres logged an email address that was already used | Postgres logs no values of rows | The same action on a trial no longer logs it |
| 14 | Low | Images of tools in CI were named by a tag, which can be moved | They are fixed to a digest | `.github/workflows/checks.yml` |
| 15 | Low | The guide had only one way to let in nothing but the CDN, and did not say who can delete copied backups | Both are explained | The nginx lines were tried: an allowed address got an answer, another one 403 |
| 16 | Low | The connector's hint that texts are data did not name all of them | It covers all texts | Tests in `internal/mcp` |
| 17 | Low | A login could collide with a change to the same account, and one of them had to be repeated | Both lock in the same order | `TestSignInDuringAChangeToTheAccount` |
| 18 | Medium | A few large statistics pages at once could take all database connections, and redirects then failed | Statistics use at most half of the connections. Others wait up to 10 seconds, and are then asked to try again | `TestFiguresLeaveConnectionsFree`, `TestFiguresDoNotStopLinks`, and the measurement in [load-test.md](load-test.md) |
| 19 | Medium | One very large CSV file could use up Penny's memory where it is limited, and Penny then started again | The file is made row by row and kept compressed: at most 31 MB of memory for a file of 42 MB, where 256 MB were not enough before | `TestFileDoesNotHoldAllRows`, `TestFileWithManyLines`, and the same measurement |

Findings 18 and 19 came up while the load test was built. Finding 17 is no weakness, but came up during the corrections.

## Accepted

The maintainer accepted these on 2026-12-27. Each is rated low.

- **Penny's database user has all rights in its own database server.** This matters only together with another weakness, and none is known.
  Changing it would need a manual step for every existing installation.
- **An admin who loses this role at the very same moment can still finish switching one link on or off.** This takes thousandths of a second
  and can be undone.
- **Names of websites that visitors came from can reach an AI assistant.** They can only hold letters, digits, dots and hyphens. The
  connector says that they are data, and it has no tool that changes or deletes a link.

## Known weaknesses in the parts

- **Libraries**: none.
- **Images**: 5 published weaknesses, for which the images of Alpine and Postgres are not renewed yet. None can be reached in Penny's setup.
  The reasons are in `.grype.yaml`, and the check fails for anything else.
  It lists only weaknesses for which a correction exists. Others cannot be corrected here and are not counted.

## The history of the repository

The complete history was searched for credentials, email addresses, domains and IP addresses. There are no credentials, and no address of a
real server. The maintainer decided about two personal details: a name was removed from the byline of the PRD, and the address on the commits stays.
The history was not rewritten.

## Not checked

- Real browsers, a real CDN and a hosting panel, and IPv6 from outside
- A spreadsheet program opening the CSV files: how it splits them was simulated
- How long one read of the figures may take: nothing limits it, but it no longer holds up redirects
