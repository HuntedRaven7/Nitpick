# AGENTS.md

Instructions for agents working in this repository.

## What this is

Nitpick is a Go TUI for reviewing diffs written by coding agents. It uses the
Charmbracelet v2 stack (Bubble Tea, Bubbles, Lip Gloss). A reviewer reads a diff,
pins comments to lines, chooses an agent and session, and sends the comments
through that agent's headless resume command.

## Commands

Run these from the repository root:

- `make build` builds `bin/nitpick`.
- `make check` runs `fmt-check`, `vet`, and all tests.
- `make test-race` runs the race detector.
- `./scripts/e2e.sh` runs the PTY smoke test against a temporary git repo.
- `make help` lists every target.

Use a Nerd Font terminal for the agent icons. `NITPICK_ICON_<AGENT>` overrides a
glyph. `--dry-run` builds the review prompt without contacting an agent; use it
and fake binaries in tests, never a real session.

## Layout and ownership

See `docs/DESIGN.md` for the full sketch. Keep one owner per concern:

- `internal/gitx` — repository root, diff sources, worktrees, git actions.
- `internal/diffx` — unified-diff parsing and line addressing.
- `internal/review` — comments, draft load/save, prompt formatting.
- `internal/agent` — detection, session discovery, delivery for each agent.
- `internal/ui` — Bubble Tea model, screens, key handling, rendering.

Add an agent by implementing `agent.Harness` and registering it in `agent.All`.
Detect binaries with `resolveBinary` (PATH plus Homebrew prefixes) and filter
sessions with `repoMatcher`, which spans every worktree of the project. A new
harness must implement every method of `agent.Harness`, including `SendStream`
when that method is present on the interface.

Keep the UI model pointer-based. Pane sizing must use the live window size from
`tea.WindowSizeMsg`; never cache pane dimensions. Pane lines are capped to the
pane width so Lip Gloss cannot wrap them and silently grow a pane.

## Worktrees

`gitx.Worktrees` and `gitx.CommonRoot` describe the checkout layout. When more
than one worktree exists, the UI starts on a worktree picker and the draft
follows the selected worktree unless `--review` was given. Do not treat a
session from another worktree of the same repository as a different project.

## Working together

Do not use Orca in this repository. Fan out work with native subagents in
separate git worktrees. Each agent works only in its assigned worktree, runs
the full gate below, pushes one branch, and opens exactly one PR.

Before opening a PR:

1. `go test ./...`
2. `go vet ./...`
3. `make build`
4. `./scripts/e2e.sh`
5. `gofmt -l .` returns nothing

Report the PR URL, verification evidence, and unresolved risks.

## Commits and PRs

Use the style of `HuntedRaven7/Mjolnir`:

- Conventional commit subjects such as `feat(agent): add X harness`,
  `fix(ui): ...`, `docs: ...`, `ci: ...`.
- Commit bodies explain why the change is needed and what it does.
- PR titles match the commit subject. PR bodies start with `Closes #N` or
  `Fixes #N`, then `## Why`, `## What changed`, and `## Verification`.

`main` is protected: changes arrive by PR, the `format`, `vet`, `test`, `race`,
and `e2e` checks must pass, and branches must be up to date. Force pushes and
branch deletion are blocked. Never rewrite pushed history or bypass the
protection.

## Scope

Prefer the smallest coherent change that fixes the root cause. Do not add
config, providers, extension points, or dependencies unless the task requires
them. Preserve draft JSON compatibility when changing review data. Confirm
before any destructive action, in code and in the UI.
