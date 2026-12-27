# Penny Constitution

## Core Principles

### I. Simplest Design Wins

- When two designs meet the requirement, the one with fewer parts MUST be chosen.
- Work listed under "Non-goals" or "Later" in `docs/prd.md` MUST NOT be built, or prepared for with
  unused abstractions, until the PRD is changed.
- A new third-party dependency MUST be justified in the feature's `plan.md`. The Go standard library
  is the default.

Rationale: Penny is a personal project with one maintainer. Every extra part is upkeep.

### II. One Binary, One Database

- The dashboard, redirects, REST API and MCP server MUST ship in a single Go binary with embedded
  assets.
- Postgres MUST be the only required service. The app MUST start and serve redirects without
  optional parts such as Google sign-in.
- Every feature MUST run from a fresh clone with a filled-in `.env` and `docker compose up`.
  Schema changes MUST be migrations that run at startup.

Rationale: deployment has to stay easy enough to repeat on a new server in minutes.

### III. One Service Layer

- Validation and permission checks MUST live in the service layer. The dashboard and REST API are
  thin adapters over it, and MCP MUST go through the REST API.
- Users MUST reach only their own links; admins reach all links through the dashboard. API keys
  MUST reach only their owner's links, even when the owner is an admin.
- Reading another user's link without permission MUST look the same as a link that does not exist.

Rationale: a rule written once cannot be forgotten in one of three interfaces.

### IV. Links Always Work

- A redirect MUST NOT wait for click logging, or fail because of it.
- Every response from the redirect route, errors included, MUST send
  `Cache-Control: private, no-store`.
- Slugs MUST be case-insensitive, MUST NOT change, and MUST NOT be reused after deletion.
- Removing or deactivating a user MUST NOT stop their links.

Rationale: short links end up on printed QR codes, which cannot be corrected later.

### V. Private and Safe to Publish

- Visitor IP addresses MUST NOT be written to the database or logs. They may be used in memory for
  rate limits and the daily-salted visitor hash.
- Secrets MUST come only from environment variables. Passwords, tokens and keys MUST be stored
  hashed and MUST NOT be logged. The one-time setup token printed at first run is the only exception.
- CDN headers MUST be trusted only from addresses in the configured trusted proxy ranges.
- The repository MUST be safe to make public at any commit: no real domains, server addresses,
  credentials or user data, in code, docs, tests or history.

Rationale: the code may be published at any time, and git history cannot be reliably taken back.

### VI. Core Logic Is Tested

- Redirect rules, permissions, authentication and click counting MUST have automated tests,
  delivered in the same feature as the code.
- Tests that depend on SQL behaviour MUST run against a real Postgres, not a mock.
- A bug fix MUST include a test that fails without the fix.
- Other code SHOULD be tested where a failure would be hard to notice. There is no coverage target.

Rationale: tests belong where a silent mistake would leak data, break links or corrupt numbers.

## Technical Constraints

- **Stack**: current stable Go, Gin, `pgx` with `sqlc`, `golang-migrate`, `log/slog`, and
  server-rendered templates with htmx. No Node build step.
- **Performance**: redirects MUST stay under 20 ms p95 at the server at 100 requests per second,
  checked by the load test before v1.0.
- **Scale**: one app instance. In-memory state such as rate limits and the click buffer is allowed;
  the click buffer MUST be flushed on shutdown.
- **Configuration**: environment variables only, each documented in `.env.example`. The app MUST
  refuse to start when a required one is missing.
- **Interface**: English only, usable by keyboard and on a phone.

## Development Workflow

- `docs/prd.md` defines the product. Each PRD milestone is one Spec Kit feature, built in order on
  its own `feature/NNN-name` branch.
- Gitflow applies: finished features merge into `dev`, then `dev` into `main`, which is what gets
  deployed. Nothing is committed directly to `dev` or `main`.
- Each feature goes through specify, clarify, plan, tasks and implement. The maintainer reviews
  `spec.md` and `plan.md` before implementation starts.
- If a feature needs to differ from the PRD, the PRD MUST be updated first.
- A feature is done when lint, tests, the secret scan and the image build pass, its acceptance
  criteria are met, and it runs with `docker compose up`. These checks
  MUST be run before each merge with the commands in `README.md`. CI repeats them on every push and
  pull request, and a failure there MUST be corrected before the next merge. CI MUST hold no secrets
  and MUST NOT deploy, tag or publish.

## Governance

- This constitution takes precedence over specs, plans and tasks. For product scope, `docs/prd.md`
  is the authority.
- Every `plan.md` MUST include a constitution check. A deviation MUST be recorded there with its
  reason and the simpler option that was rejected.
- Amendments are made by editing this file in their own commit, approved by the maintainer.
- Versions follow semantic versioning: MAJOR for removing or redefining a principle, MINOR for
  adding one or materially expanding guidance, PATCH for wording.

**Version**: 1.2.0 | **Ratified**: 2026-12-21 | **Last Amended**: 2026-12-27
