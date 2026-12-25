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

## Who does what

The main conversation talks to the maintainer, decides and coordinates. Agents set their own model and
effort in `.claude/agents/`.

| Step | Runs in | Model, effort |
| --- | --- | --- |
| specify, clarify | Main conversation, because they ask questions | Opus, high |
| plan | Main conversation | Opus, medium |
| tasks, converge | `spec-worker` | Sonnet, high |
| analyze, review of a phase | `spec-reviewer`, read-only | Opus, medium |
| implement | `implementer`, one phase or part at a time | Sonnet, high |
| Checks before merging | `check-runner` | Haiku, medium |
| Git | `git-flow` | Haiku, medium |
| Browser | `browser-check` | Haiku, medium |

The settings of specify, clarify and plan apply only when the maintainer types the command, and only
until the turn ends. Ask questions with AskUserQuestion, so that the answers stay in the same turn.

### Implement

For `/speckit-implement`, the main conversation does not write the code itself. The loop below replaces
the skill's steps for ignore files and for executing tasks; its checklist gate still applies. Start on
the feature branch, with the spec, plan and tasks committed.

Take the phases of `tasks.md` in order. Split a phase of more than about 8 tasks into parts that each
end with passing tests, and keep each test task with the code it tests. For each phase or part:

1. Give it to `implementer`. Pass `model: opus` when it is about concurrency, permissions, sign-in or
   losing data. Never run two at once: they share files and the test database.
2. Give the task IDs and changed files to `spec-reviewer`. Send confirmed critical and high findings
   back to the same `implementer`, and decide on the rest yourself. If only dependencies, copied files
   or documentation changed, read the diff yourself instead.
3. Run `go vet ./...` and `go test ./...` yourself. When they pass, have `git-flow` commit the work and
   `tasks.md`, then report it in a few lines and go on.

In the final phase, run the hand checks yourself, with `browser-check` for pages, `spec-reviewer` for the
comparison with the spec and `check-runner` for the checks before merging. Fixes go to `implementer`.
Mark these tasks `[X]` only when you saw them pass, and list what only the maintainer can check.

Stop and ask the maintainer when an agent reports an open question or a needed change to the plan, or
when the same problem is still there after two attempts.

After an interruption, only committed work counts as finished. Check `git status`: a task marked `[X]` but
not committed still needs steps 2 and 3. If the earlier `implementer` is gone, give a new one the
findings and the changed files.

### Updating Spec Kit

`specify integration upgrade` stops because `.claude/skills/speckit-*/SKILL.md` files were changed. After
using `--force`, put back the lines it removed from their frontmatter (`git diff` shows them): `model`
and `effort` for specify, clarify and plan, and `context`, `agent` and `background` for tasks, converge
and analyze. A preset cannot hold these settings.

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
