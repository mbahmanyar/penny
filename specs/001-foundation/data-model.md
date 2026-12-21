# Data Model: Foundation

All times are `timestamptz` in UTC. IDs are `bigint` identity columns. Columns that the PRD lists for later features, such
as `google_sub`, are added by those features.

## users

| Column | Type | Rules |
| --- | --- | --- |
| id | bigint | Primary key |
| email | text | Unique; trimmed and lowercase, enforced by a check; at most 254 characters |
| name | text | 1 to 100 characters after trimming |
| role | text | `admin` or `user` |
| password_hash | text, nullable | argon2id with its parameters; null until a password is set |
| deactivated_at | timestamptz, nullable | Set while the user is deactivated |
| created_at | timestamptz | Default now |

**Status**, worked out rather than stored:

| Status | Condition |
| --- | --- |
| Deactivated | `deactivated_at` is set |
| Not yet set up | `password_hash` is null |
| Active | Otherwise |

An **active admin** has the role `admin` and the status Active.

```text
             set password              deactivate
Not set up ----------------> Active <------------> Deactivated
     |                         |       reactivate       |
     +-------------------------+------------------------+--> removed (row deleted)
```

A user who is not yet set up can also be deactivated, and returns to "Not yet set up" when reactivated.

## sessions

| Column | Type | Rules |
| --- | --- | --- |
| token_hash | bytea | Primary key; SHA-256 of the cookie value |
| user_id | bigint | References `users`, deleted with the user; indexed |
| expires_at | timestamptz | 30 days after sign-in, never extended; indexed |

A session is valid when it has not expired and its user is not deactivated.

## password_tokens

| Column | Type | Rules |
| --- | --- | --- |
| token_hash | bytea | Primary key; SHA-256 of the token in the link |
| user_id | bigint | References `users`, deleted with the user; indexed |
| expires_at | timestamptz | 72 hours after creation |
| used_at | timestamptz, nullable | Set in the same transaction that saves the password |

Creating a link deletes the user's earlier ones. Deactivating the user deletes them all.

## audit_log

| Column | Type | Rules |
| --- | --- | --- |
| id | bigint | Primary key |
| user_id | bigint, nullable | Who acted. No foreign key, so it survives removal. Null for the command line and for reached limits |
| event | text | See below |
| target | text, nullable | The account concerned, as its ID and email at that time |
| source | text | `web` or `cli`; `api` is added in 005 |
| ts | timestamptz | Default now |

| Event | Written when |
| --- | --- |
| `setup_completed` | The first admin is created |
| `login` | Sign-in succeeds |
| `login_limit_reached` | A limit is reached; target only if the email matches an account |
| `password_changed` | Someone changes their own password |
| `password_set` | A password is saved through a set-password link |
| `password_link_created` | An admin or the recovery command creates a link |
| `user_created`, `user_removed` | An admin adds or removes a user |
| `email_changed` | Target holds the old and new email |
| `role_changed_to_admin`, `role_changed_to_user` | A role changes |
| `user_deactivated`, `user_reactivated` | Access is withdrawn or restored |

Entries are written in the same transaction as the change they describe.

## Rules that need care

| Rule | How it is kept |
| --- | --- |
| One first admin | Advisory lock, then check that no admin exists |
| At least one active admin | The same lock, then count before demoting, deactivating or removing |
| A link is used once | One update that succeeds only if the link is unused and not expired |
| Unique email | Database constraint, shown as a field error |
| Nobody removes their own account | Checked in the service layer |

Sign-in failures and the setup token are kept only in memory.
