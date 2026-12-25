# Contract: Pages

All need a signed-in person and work only on their own keys. Forms follow the rules of 001.

| Address | What it does |
| --- | --- |
| `GET /app/settings` | Now also lists the person's keys that are not revoked, newest first: name, last 4 characters, "Read" or "Read and write", last day or "No expiry", "Expired" if so, and last use or "Never used". Offers "Create API key" |
| `GET /app/settings/keys/new` | Form: `name`, `scope` (`read`, chosen at first, or `read-write`) and `expires_on` (a day, optional) |
| `POST /app/settings/keys` | Creates the key and shows it once with a copy button. With problems: 422 and the form again |
| `GET /app/settings/keys/:id/revoke` | Asks for confirmation, with name and last 4 characters |
| `POST /app/settings/keys/:id/revoke` | Revokes and returns to the settings with a message |

An unknown, revoked or someone else's key ID is "not found".

**Changed texts**

- Settings, at "Change password" and "Log out everywhere": API keys keep working; revoke them below.
- Remove user: how many active API keys will stop. Nothing is said if there are none.
- A new set-password link: the person's API keys keep working. If someone else may have used the account, that person should check their
  keys after signing in.

**Messages next to fields**: a missing or too long name, an unknown right, a day that does not exist or is before today.
