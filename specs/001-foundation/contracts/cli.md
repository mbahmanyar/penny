# Contract: Server commands

| Command | Purpose |
| --- | --- |
| `penny` | Migrates the database and starts the server |
| `penny admin reset-password <email>` | Prints a new set-password link for an account that is not deactivated |

## `penny admin reset-password <email>`

Run it on the server: `docker compose exec app penny admin reset-password name@example.com`

- Uses the same settings as the server, and works while the server runs.
- Applies the same rules as the dashboard: valid for 72 hours, works once, cancels earlier links.
- Writes an audit entry with the source `cli`.

| Case | Output | Exit code |
| --- | --- | --- |
| Link created | The link alone on standard output, a short note on standard error | 0 |
| Unknown email, deactivated account, or database problem | A message on standard error | 1 |
| Wrong arguments | Usage on standard error | 2 |

At start-up without an admin, the server prints the setup token and the setup address to its log. This is the only secret it ever
logs.
