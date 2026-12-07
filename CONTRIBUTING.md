# Contributing

Nitpick accepts changes from humans and agents. This file covers local setup,
the checks a change must pass, and the conventions for commits, pull requests,
and issues. `AGENTS.md` is the source of truth for repository ownership and
working agreements; `docs/TESTING.md` explains the testing ladder.

## Setup

You need Go 1.26 or newer (see `go.mod`). Agent glyphs use a Nerd Font, so run
Nitpick in a terminal with a patched font.

```
git clone https://github.com/HuntedRaven7/Nitpick.git
cd Nitpick
make build
```

The binary lands in `bin/nitpick`. `make help` lists every target; `make install`
installs into `GOPATH/bin` instead.

## Layout

One owner per concern: `internal/gitx` (repository root, diff sources,
worktrees, git actions), `internal/diffx` (diff parsing and line addressing),
`internal/review` (comments, drafts, prompts), `internal/agent` (detection,
sessions, delivery), and `internal/ui` (Bubble Tea model, screens, rendering).
`docs/DESIGN.md` has the full sketch. Add an agent by implementing
`agent.Harness` and registering it in `agent.All`.

## Test gate

Run these from the repository root before opening a pull request:

1. `go test ./...`
2. `go vet ./...`
3. `make build`
4. `./scripts/e2e.sh`
5. `gofmt -l .` returns nothing

`make check` covers formatting, vet, and tests in one command. `make test-race`
runs the race detector, and `make test-ladder` runs every rung described in
`docs/TESTING.md`. Use `--dry-run` and fake binaries in tests; never contact a
real agent session from a test.

## Working together

Do not use Orca in this repository. Fan out work with native subagents in
separate git worktrees. Each agent works only in its assigned worktree, runs
the full gate above, pushes one branch, and opens exactly one pull request.
`main` is protected: changes arrive by pull request, the `format`, `vet`,
`test`, `race`, and `e2e` checks must pass, and branches must be up to date.
Never rewrite pushed history or bypass branch protection.

## Commits

Use conventional commit subjects such as `feat(agent): add X harness`,
`fix(ui): ...`, `docs: ...`, and `ci: ...`. The body explains why the change is
needed and what it does.

## Pull requests

The title matches the commit subject. The body starts with `Closes #N` or
`Fixes #N`, followed by `## Why`, `## What changed`, and `## Verification`.
Run the test gate before requesting review and paste the output in
`## Verification`.

## Scope

Prefer the smallest coherent change that fixes the root cause. Do not add
config, providers, extension points, or dependencies unless the task requires
them. Preserve draft JSON compatibility when changing review data. Confirm
before any destructive action, in code and in the UI.
