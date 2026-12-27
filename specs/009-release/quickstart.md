# Quickstart: checking the release

How to prove the finished feature works. Details are in [contracts/](contracts/) and [data-model.md](data-model.md). Write results into `results/`.

## Run the checks

All commands under "Before merging" in `README.md`, including the new ones: known weaknesses in the code's libraries, known weaknesses in the
images, and the test of the backup script. Then, on its own because it needs a quiet computer:

```sh
sh loadtest/run.sh
```

Expected: `result PASSED` after about 12 minutes.

## Check by hand

Use separate folders, project names and ports. Never use the data of a Penny in use.

| # | Do | Expect | Story |
| --- | --- | --- | --- |
| 1 | Fill a Penny with two users, active, disabled, expired and deleted links, a link password, a QR code, clicks and API keys. Note the counts of every table. Run the backup command while opening links | One dated file; links kept working | 1 |
| 2 | Remove that installation with its volumes, clone afresh, and follow only "Restoring", with a clock and another database password | Under 30 minutes (SC-001); all counts equal | 1 |
| 3 | Open links, the downloaded QR code's address and the link with a password; log in with an old password; use an old key; ask for the deleted slug | All as before; the slug is refused | 1 |
| 4 | Run the cron line's command with a copy to a second container that accepts `ssh`; then with that container stopped | A copy there; then an error, and the backup on the server stays | 1 |
| 5 | Stop the database and run the backup | Error, no new file, older ones still there | 1 |
| 6 | Follow "Trying a backup" beside the running Penny | The counts match, and Penny is not affected | 1 |
| 7 | Read `results/security-review.md` against FR-010 to FR-014 | A result for each area; nothing critical, high or medium open; the maintainer agreed to each accepted low one | 2 |
| 8 | List every email address, domain and IP address in the history | Only examples, public services and what the maintainer accepted | 2 |
| 9 | With an empty Docker build cache and only the README, go from a fresh clone to a first working link, with a clock | Under 10 minutes (SC-006) | 4 |
| 10 | Start the state before this feature with data, follow "Updating" to the new one, then follow the way back | Counts equal both times (SC-007) | 4 |
| 11 | Try every command in the README and the deployment guide, open every link, and compare each setting with `.env.example` and the code | All work; what needs a real CDN, hosting panel or Mac is listed | 4 |
| 12 | Read `results/release-checks.md` against the PRD | Every criterion passed, with evidence | 5 |
| 13 | Follow `docs/releasing.md` in a scratch clone without a remote, up to the tag. The maintainer allowed the merge and tag there, and only there | The tag marks the same files that were checked | 5 |
| 14 | Start the older version with the removed preset and a header from a trusted proxy, then follow the steps before updating, and update. Also update without them | Failed logins are still counted per visitor; without the steps, a clear refusal to start | 4 |
| 15 | Search all current files for the two company names, ignoring letter case | Nothing | 2 |
| 16 | Follow the guide's nginx example with a self-made certificate | HTTPS works, the login cookie is `Secure`, and visitors are told apart | 4 |
| 17 | On a branch for trying, push a failing test, then a lint error, then a correct state. Look at "Actions" on GitHub | Failed, failed, passed, each within 15 minutes; no job has more than reading rights | 2 |

Only the maintainer can do: changing the settings of the running server before the update, a phone and a printed code, a real CDN or hosting panel, a Mac, turning on private reporting at GitHub, and the release itself.
