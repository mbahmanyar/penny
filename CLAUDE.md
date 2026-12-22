# Penny

A small self-hosted link shortener: one Go binary plus Postgres, run with Docker Compose.

- Product scope: `docs/prd.md`
- Project rules, which take precedence: `.specify/memory/constitution.md`
- Current feature: the `specs/` folder named in `.specify/feature.json`

## Working rules

- Build one PRD milestone at a time with Spec Kit: specify, clarify, plan, tasks, implement.
- Stop after `spec.md` and again after `plan.md` for the maintainer's review. Write no code before
  the plan is approved.
- If a feature needs to differ from `docs/prd.md`, update the PRD first.
- Do not build anything the PRD lists under "Non-goals" or "Later".
- Database tests run against a real Postgres in Docker, never a mock.
- This repository may become public. Never write real domains, server addresses, credentials or
  personal data into any file.

## Git

- Never run git commands that change the repository from the main conversation. Delegate them to
  the `git-flow` subagent (Haiku), which holds the branch and commit rules.
- Tell it what changed and why, which files belong in the commit, and whether the feature is
  finished. It cannot see the conversation.
- Never commit directly to `main` or `dev`. Read-only commands such as `git status` and `git diff`
  are fine anywhere.
- Say a feature is finished only when its tests pass, its acceptance criteria are met and it runs
  with `docker compose up`. Finishing merges it into `dev` and stops there.
- Never merge into `main` or ask `git-flow` to, unless the maintainer asks for that exact merge. A
  merge to `main` triggers deployment, so the maintainer does it.

## Browser checks

- Never use the Chrome tools from the main conversation. Delegate to the `browser-check` subagent
  (Haiku) with the URL, the steps and the expected result.
