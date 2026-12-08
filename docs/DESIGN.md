# Nitpick — architecture sketch

Traced systems: git working tree/index/refs, each agent's session storage, each agent's
headless resume CLI, and the Bubble Tea event loop. The diff source and the delivery
target are independent choices; the review itself is local state.

## Shape A — layered packages behind a `Harness` interface

```
cmd/nitpick/main.go          flags, repo root, wiring
internal/gitx/               repo root, diff acquisition (working tree / staged / ref / PR)
internal/diffx/              unified-diff parser -> File/Hunk/Line
internal/review/             Comment, Review, save/load, prompt formatting
internal/agent/              Harness interface, registry, 14 built-ins + plugins, session models
internal/ui/                 Bubble Tea model, screens, views, key handling
```

`Harness` is implemented by 14 built-in adapters and by installed plugins, so
the interface earns its keep. UI depends only on the interface. A built-in
adapter means one file plus one registration line in `agent.All`; a plugin
needs a manifest and a command that speaks the external protocol.

## Shape B — one app package with `switch harnessID`

All discovery and delivery live in `internal/app` with switches on the harness ID.
Fewer files, but every new harness edits several switches and the UI learns agent
specifics. Rejected: the user asked for more harnesses via issues, so the seam has to
be real, not a switch.

## Decision: Shape A

- One owner per state: `gitx` owns git bytes; `diffx` owns parsed lines; `review` owns
  comments and their persistence; each adapter owns its session format; `ui` owns
  cursors and screen state.
- One way per task: adding a built-in means all six `Harness` methods, including `SendStream`, plus one line in `agent.All`; a plugin needs a manifest.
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

type Session struct { ID, Title, Directory, AgentID string; UpdatedAt time.Time }
type Harness interface {
    ID() string
    Name() string
    Icon() string          // Nerd Font glyph
    Detect() bool          // binary on PATH
    ListSessions(repoRoot string) ([]Session, error)
    Send(ctx context.Context, repoRoot, sessionID, prompt string) error
    SendStream(ctx context.Context, repoRoot, sessionID, prompt string) (*Stream, error)
}
```

## UI screens

With more than one worktree, the UI starts on `worktree`. It then moves through
`source` (working tree, staged, ref, or PR), `ref` when the ref source needs a
selector, and `review` with its files, diff, and comments panes. From `review`,
`/` opens `search`, `a` opens `fileAction`, and `D` opens `draft` and
`draftName`. Sending opens `session`, `sessionID`, `confirmSend`, `sending`,
then `done`. `resolve`, `confirmResolveAll`, and `confirmDiscard` are
confirmations reached from `review`. Esc backs out and cancels a confirmation
before it changes state.

## Delivery

Each harness sets `cmd.Dir = repoRoot`. Resume, permission, and session flags stay in argv. A CLI that documents stdin prompt input reads the prompt from stdin. Aider, Windsurf/Devin, and current Cursor read a 0600 temp file whose path Nitpick passes in argv; legacy Cursor reads a 0600 file inside a 0700 temp directory outside `repoRoot`, passes `--add-dir <dir>`, and receives a fixed instruction that names the file. Nitpick removes the file after `Send` returns or when `Stream.Close` runs, and removes the legacy directory with it. Keeping it outside the working tree keeps it out of `git status`. When `TMPDIR` points inside `repoRoot`, the helper discards that directory, retries in the parent of `repoRoot`, and returns an error if no outside directory is writable. Nitpick assumes the agent follows the legacy instruction and did not exercise an installed legacy CLI. Claude's stdin-only path is inferred from its headless docs. Continue's `--fork <id>` flag is not verified by the cited docs. A `cursor-agent --help` probe selects the legacy path when `--prompt-file` is absent.

| Prompt | Harnesses |
| --- | --- |
| stdin | `claude`, `codex`, `pi`, `copilot`, `cline`, `gemini`, `amp`, `roo`, `opencode`, `kilo`, `continue` |
| 0600 file | `aider`, `windsurf`, `cursor` (legacy: 0700 temp dir outside `repoRoot`) |

`roo` uses its documented NDJSON `--stdin-prompt-stream` command. Source links and the Claude, Continue, and legacy Cursor caveats are in [the evidence log](prompt-stdin-evidence.md). The Continue flag has a [reported issue](https://github.com/continuedev/continue/issues/13542).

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
