# Quickstart: checking Foundation

How to prove the finished feature works. Details are in [contracts/](contracts/) and [data-model.md](data-model.md).

## You need

- Docker with Compose
- Go 1.27, only for running the tests

## Run it

```sh
cp .env.example .env     # set BASE_URL=http://localhost:8080 and POSTGRES_PASSWORD
docker compose up -d
docker compose logs app  # shows the setup token
```

Expected: `http://localhost:8080/healthz` answers `ok`, and any page leads to `/setup`.

## Run the tests

```sh
docker compose -f compose.test.yaml up -d --wait
export TEST_DATABASE_URL=...   # value given in compose.test.yaml
go test ./...
```

## Check by hand

| # | Do | Expect | Story |
| --- | --- | --- | --- |
| 1 | Submit setup with a wrong token, then the right one | Refused, then signed in at `/app` | 1 |
| 2 | Open `/setup` again, then restart and try once more | 404 both times, and no new token in the log | 1 |
| 3 | Remove `BASE_URL` from `.env` and start | Penny stops and names it | 1 |
| 4 | Fail to sign in 5 times, then use the right password | Refused with "try again later" | 2 |
| 5 | Add a user, open the link in another browser, set a password | Signed in; the link then no longer works | 3 |
| 6 | As that user, open `/app/users` | 404 | 3 |
| 7 | Correct the user's email | They sign in with the new one and the same password | 3 |
| 8 | Deactivate the user while they are signed in | Their next click leads to sign-in | 4 |
| 9 | Try to demote or deactivate the only admin | Refused with the reason | 4 |
| 10 | Change your password with two browsers signed in | Only the other one is signed out | 5 |
| 11 | Run the recovery command and open its link | A new password can be set | 6 |
| 12 | Send a forged `CF-Connecting-IP` from an untrusted address | Sign-in limits ignore it (also an automated test) | 7 |
| 13 | Put an existing proxy in front with Caddy off, first without and then with the proxy settings | One warning in the log, then none; ports 80 and 443 unused by Penny | 7 |
| 14 | Set an accent colour, then an invalid one | Buttons stay readable; then Penny refuses to start | 8 |

## Check in the browser

Every page, in light and dark: 360 pixels wide without sideways scrolling, all actions by keyboard with visible focus, no serious
problems in an automated accessibility check, and no console errors.

## Check for leaks

Search the logs and a database dump for the passwords, set-password links and client address used above. Expected: nothing except the
setup token in the log.

## Finished when

- Everything above passes from a fresh clone.
- The checks under "Before merging" in the README pass.
