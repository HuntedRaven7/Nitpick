# Nitpick — architecture sketch

Traced systems: git working tree/index/refs, each agent's session storage, each agent's
headless resume CLI, and the Bubble Tea event loop. The diff source and the delivery
target are independent choices; the review itself is local state.

## Shape A — layered packages behind a `Harness` interface

```
cmd/nitpick/main.go          flags, repo root, wiring
internal/gitx/               repo root, diff acquisition (working tree / staged / ref)
internal/diffx/              unified-diff parser -> File/Hunk/Line
internal/review/             Comment, Review, save/load, prompt formatting
internal/agent/              Harness interface, registry, 5 adapters, session models
internal/ui/                 Bubble Tea model, screens, views, key handling
```

`Harness` is implemented five times, so the interface earns its keep. UI depends only
on the interface; adding a harness is one file plus one registration line.

## Shape B — one app package with `switch harnessID`

All discovery and delivery live in `internal/app` with switches on the harness ID.
Fewer files, but every new harness edits several switches and the UI learns agent
specifics. Rejected: the user asked for more harnesses via issues, so the seam has to
be real, not a switch.

## Decision: Shape A

- One owner per state: `gitx` owns git bytes; `diffx` owns parsed lines; `review` owns
  comments and their persistence; each adapter owns its session format; `ui` owns
  cursors and screen state.
- One way per task: adding a harness = implement `Harness` + register it.
- Callers know least: `main` wires; `ui` calls interfaces.

## Data shapes

```go
type LineKind int // context, added, deleted
type DiffLine struct { Kind LineKind; OldNo, NewNo int; Content string }
type Hunk struct { Header string; Lines []DiffLine }
type FileDiff struct { Path string; Hunks []Hunk; Binary bool }
type Diff struct { Source string; Files []FileDiff }

type Comment struct { ID string; File string; Line int; Body string; Created time.Time }
type Review struct { Comments []Comment }

type Session struct { ID, Title, Directory string; UpdatedAt time.Time }
type Harness interface {
    ID() string
    Name() string
    Icon() string          // Nerd Font glyph
    Detect() bool          // binary on PATH
    ListSessions(repoRoot string) ([]Session, error)
    Send(ctx context.Context, repoRoot, sessionID, prompt string) error
}
```

## UI screens

`source` (working tree / staged / ref vs HEAD) -> `review` (files | diff | comments,
`c` comment, `d` delete, `n/p` files, `j/k` lines, `s` send) -> `harness` (detected
agents, icons) -> `session` (that harness's sessions for this repo) -> `sending` -> `done`.

## Delivery

Headless continue: `opencode run --session ID`, `claude -p --resume ID`,
`codex exec resume ID`, `pi --session ID --print`, `copilot -p PROMPT --resume=ID`.
`codex exec resume ID`, `pi --session ID --print`, `cline --id ID`. All with `cmd.Dir = repoRoot`.
`codex exec resume ID`, `pi --session ID --print`, `cn -p --fork ID`.
`codex exec resume ID`, `pi --session ID --print`, `cursor-agent -p --resume ID`.
`codex exec resume ID`, `pi --session ID --print`, `gemini -p --resume ID`. All with `cmd.Dir = repoRoot`.
All with `cmd.Dir = repoRoot`.
`--dry-run` prints the prompt instead of sending (used for safe local verification).

## Full-file view

Press Enter in the review screen to load the selected file's full contents into
the center pane. `j/k` move through real file lines; `c/e/d` add, edit, and
delete comments on any line. Esc returns to the diff. `n/p` switches files in
either view.

```go
type Comment struct { ...; LineContent string } // context when a line is outside the diff

type model struct {
    fileView    bool
    fileLines   []string
    fileLineIdx int
    editContent string
}
```

A comment stores the source line at creation time. `review.Format` uses the diff
snippet when one exists and falls back to that stored line, so comments on
unchanged lines still reach the agent with context.

## Git worktree support

`gitx.Worktrees` parses `git worktree list --porcelain`; `gitx.CommonRoot` returns
the main checkout root via `--git-common-dir`. With more than one worktree, the
UI starts on a worktree picker and loads the chosen worktree's diff and draft.

Session discovery uses `agent.repoMatcher(root)`: a session belongs to the
project if its directory is at or under any worktree root or the common root.
The `Harness.ListSessions(string)` signature stays unchanged.

## Deviations from sketch

- The Bubble Tea model uses pointer receivers throughout. v2 key handling returns
  a mutated model, and a mixed value/pointer model lost editor focus state.
- Input is ignored while the diff loads. Keys typed before `diffLoadedMsg` used to
  reach an empty review state.
- `enter` submits a comment. `^S` is XOFF in a PTY and never reached the app.
- LF arrives as `ctrl+j` in a PTY and is normalized to `enter`.
- The session list includes a `New session` entry. Adapters omit the resume flag
  for it so a review works even when an agent has no sessions yet.
