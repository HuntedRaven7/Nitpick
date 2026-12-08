# Nitpick

Nitpick is a terminal review tool for diffs written by coding agents. You read the diff, pin comments to lines, then send those comments to a session of the agent that wrote the code. The agent resumes that session and works on your feedback.

Nitpick uses Bubble Tea, Bubbles, and Lip Gloss. It detects which agent CLIs are installed and shows a Nerd Font glyph next to each one.

## How a review flows

Nitpick turns a diff into an agent message in four steps:

```mermaid
flowchart LR
    source[Diff source<br/>working tree, staged, ref, or PR] --> comments[Line comments<br/>pinned with c, saved to .nitpick/review.json]
    comments --> prompt[Formatted prompt<br/>file, line number, and diff snippet]
    prompt --> session[Chosen agent session<br/>send with s; the agent resumes that session]
```

You pick the source, pin comments on the lines that need attention, and choose a session. Nitpick formats those comments with their file and line context and hands the prompt to the agent whose session you picked.

## Demo

A short terminal recording shows the flow better than a flag list. To add one:

1. Record a review session. [`vhs`](https://github.com/charmbracelet/vhs) works well: write the keystrokes in a `.tape` file and run `vhs demo.tape`. `asciinema rec` followed by a cast-to-GIF conversion is another option.
2. Save the GIF as `docs/demo.gif` in this repository.
3. Embed it in this section with `![Nitpick demo](docs/demo.gif)`.

No GIF is committed in this change; this section records where the demo will go.

## Install

You need Go 1.26 or newer. The agent names use Nerd Font glyphs, so use a terminal with a patched font.

```
git clone https://github.com/HuntedRaven7/Nitpick.git
cd Nitpick
make build
```

The binary lands in `bin/nitpick`. Run `make help` for the other targets; `make check` runs formatting checks, vet, and the tests.

## Review a diff

Run Nitpick inside a git repository:

```
./nitpick
```

Pick one of four sources:

- Working tree, staged and unstaged changes against `HEAD`
- Staged changes only
- A ref against `HEAD`, such as `main`
- A GitHub pull request, by number or URL with `--pr`

The review screen has three panes: files on the left, the diff in the middle, and comments for the current file on the right.

### Keys

An uppercase letter means Shift plus that letter.

| Key | Action |
| --- | --- |
| `j` / `k` | Move between diff lines |
| `J` / `K` | Move between comments in the current file |
| `g` / `G` | Jump to the first or last diff line |
| `ctrl+d` / `ctrl+u` | Move half a screen down or up |
| `ctrl+f` / `ctrl+b` | Move a full screen down or up |
| `n` / `p` | Next or previous file |
| `N` | Jump to the next unresolved thread (wraps around) |
| `/` | Start a diff search; in the session picker, start or extend the title or ID filter |
| `w` | Toggle word-level diff |
| `S` | Toggle side-by-side diff |
| `t` | Toggle watch mode, which polls for diff changes |
| `m` | Mark or unmark the current file as reviewed |
| `I` | Toggle the info strip |
| `c` | Add a comment on the current line |
| `R` | Start or end a range comment |
| `F` | Add a comment on the whole file |
| `e` | Edit the comment on the current line |
| `E` | Edit a comment in an external editor |
| `ctrl+t` | Insert a saved comment template (in the editor) |
| `ctrl+r` | Insert a suggestion block (in the editor) |
| `ctrl+e` | Cycle the comment type (in the editor) |
| `ctrl+s` | Submit a comment (in the editor) |
| `r` | Reply to the current thread |
| `v` | Resolve or reopen the current thread |
| `V` | Resolve all threads after confirmation |
| `d` | Delete the comment on the current line |
| `D` | List and switch saved drafts |
| `a` | Open the file actions menu (stage, unstage, or discard a file) |
| `s` | Send comments to an agent session |
| `P` | Publish unresolved threads to the PR (PR source only) |
| `X` | Export the saved draft to Markdown and a patch |
| `C` | Copy the formatted prompt to the clipboard |
| `enter` | Open the full file for the selected file. Submit a comment or confirm a selection |
| `esc` | Leave file view, close the template picker, or clear a search or filter. Cancel a comment or the send confirmation before delivery |
| `?` | Show the key help overlay |
| `q` | Quit. `ctrl+c` quits immediately |

Comments can reuse built-in snippets with `ctrl+t`: `j`/`k` choose a template, `enter` inserts it at the cursor, and `esc` returns to typing. Templates live in `internal/review`; drafts keep the same JSON format.

Comments attach to a line that exists in the new version of a file in the diff view. Deleted lines cannot take a comment there.

### Full-file view

Press `enter` in the review screen to open the selected file's full contents in the center pane. `j`/`k` move through real file lines, and `c`/`e`/`d` add, edit, and delete comments on any line — including lines outside the diff. Press `esc` to return to the diff. `n`/`p` switches files in either view.

A comment made in file view stores its source line so the delivered prompt still carries context when that line is not part of the diff.

## Send comments

Press `s` to open one session list with sessions from every detected agent, each marked with that agent's Nerd Font icon. The highlighted session determines both the agent and the conversation to resume; Nitpick formats the comments with the file, line number, and a short diff snippet, then runs that agent in print mode against the chosen session.
Every built-in keeps the prompt text out of the process argument list. Another local user cannot read it from `ps` or `/proc`.

`opencode`, `kilo`, and `continue` pipe the prompt to stdin. `aider`, Windsurf, Devin, and Cursor read it from a 0600 file that Nitpick deletes after delivery. Cursor uses a temp file when `cursor-agent --help` advertises `--prompt-file`.

A legacy Cursor CLI has no stdin or prompt-file flag. Nitpick writes the prompt to a 0600 file inside a 0700 temp directory outside the repository and passes `--add-dir <dir>` plus a fixed instruction naming the file in argv. The directory stays out of `git status`, so the agent does not mistake the prompt for part of the change. Even when `TMPDIR` points inside the repository, the helper retries outside it and returns an error if no outside directory is writable. The instruction asks the agent to read and carry out the prompt. Nitpick assumes the agent follows it and did not exercise an installed legacy CLI. [Prompt delivery evidence](docs/prompt-stdin-evidence.md) lists the sources. Claude's stdin-only path is inferred from its headless docs. Continue's `--fork <id>` flag is not verified by the cited evidence; see [issue 13542](https://github.com/continuedev/continue/issues/13542).

The first entry in the session list is **New session**. It starts a fresh conversation instead of resuming one. Type in the session picker to filter the list by title or session ID; `enter` sends to the highlighted match and `esc` clears the filter. If discovery finds no sessions, press `i` in the session picker to type or paste a session ID directly.
Each detected agent has its own **New session** entry, which starts a fresh conversation instead of resuming one. Press `i` to type or paste a session ID directly for the agent of the highlighted row.

Nitpick detects agents by looking for their binaries on `PATH`. Sessions come from each agent's own storage:

| Agent | Session source | Delivery command | Prompt |
| --- | --- | --- | --- |
| `opencode` | `opencode session list --format json` | `opencode run --session <id>` | stdin |
| `claude` | `~/.claude/projects/**/*.jsonl` | `claude -p --resume <id> --permission-mode acceptEdits` | stdin |
| `codex` | `~/.codex/sessions/**/*.jsonl` | `codex exec resume <id> -` | stdin |
| `pi` | `~/.pi/agent/sessions/**/*.jsonl` | `pi --print --session <id>` | stdin |
| `copilot` | `~/.copilot/session-state/<id>/{workspace.yaml,events.jsonl}` | `copilot --resume=<id>` | stdin |
| `cline` | `cline history --json` | `cline --id <id>` | stdin |
| `cursor` | `~/.cursor/projects/<workspace>/agent-transcripts/**/*.jsonl` | `cursor-agent --prompt-file <file> --resume <id> --yolo` (legacy: `cursor-agent -p --resume <id> --add-dir <dir> "Treat the file at <file> as the complete review prompt and carry it out. Do not modify that file."`) | 0600 file in a 0700 temp dir outside the repo |
| `gemini` | `~/.gemini/tmp/<project>/chats/*.json` or `*.jsonl` | `gemini --approval-mode auto_edit --resume <id>` | stdin |
| `amp` | `~/.local/share/amp/threads/*.json` | `amp threads continue <id> -x` | stdin |
| `kilo` | `kilo session list --format json --all` | `kilo run --session <id>` | stdin |
| `roo` | `~/.vscode-mock/global-storage/tasks/<id>/history_item.json` | `roo --print --session-id <id> --stdin-prompt-stream --output-format stream-json` | stdin (NDJSON) |
| `windsurf` | `~/.codeium/windsurf/cascade/*.pb` | `windsurf --print --resume <id> --prompt-file <file>` | temp file |
| `aider` | `.aider.chat.history.md` | `aider --yes-always --restore-chat-history --chat-history-file .aider.chat.history.md --message-file <file>` | temp file |
| `continue` | `~/.continue/sessions/*.json` | `cn --fork <id> -p` (`--fork` unverified) | stdin |

Nitpick filters sessions to the repository root, including sessions started in subdirectories or through symlinks. A `New session` choice leaves out the resume flag.

Use `--dry-run` to build the prompt and preview it without contacting an agent:

```
./nitpick --dry-run
```

## Publish to a pull request

When the review source is a PR (`--pr` or `--source=pr`), press `P` to post the unresolved threads as one GitHub review with inline comments on their lines. The command needs an authenticated `gh` and uses the same PR number or URL that loaded the diff. Local drafts stay authoritative: publishing copies them to GitHub and never rewrites `.nitpick/review.json`. Failures show in the status line.

GitHub only accepts inline comments on lines that appear in the PR diff. A thread on a line outside the diff makes the whole review request fail with the API error in the status line; resolve or edit that thread, then publish again. `--dry-run` previews the request without posting it.

## Flags

| Flag | Meaning |
| --- | --- |
| `--source working-tree\|staged\|ref\|pr` | Skip the source picker |
| `--pr <number\|url>` | Review a GitHub PR. Implies PR source even when the config sets another default source, and conflicts with an explicit `--source` |
| `--ref <ref>` | Ref to compare with `HEAD` when `--source=ref`, default `main` |
| `--review <path>` | Where to save the draft, default `<repo>/.nitpick/review.json` |
| `--dry-run` | Preview the prompt without sending it |
| `--log-file <path>` | Write structured JSON-lines diagnostics to `<path>` |
| `--export <dir>` | Write `export.md` and `export.patch` into `<dir>` and exit |
| `--config <path>` | TOML config file; defaults to the user config directory |
| `--add-plugin <src>` | Install an agent plugin from a local git repository or HTTPS URL |
| `--list-plugins` | List installed plugins |
| `--remove-plugin <id>` | Remove an installed plugin |
| `--version` | Print version, commit and build date and exit |

## Drafts

Nitpick saves comments to `.nitpick/review.json` as you add and delete them and loads that file on the next run. The `.gitignore` in this repo ignores `.nitpick/`.

## Git worktrees

Run Nitpick from the main checkout or any linked worktree. When a repository has
more than one worktree, Nitpick lists them at startup; pick one before choosing
the diff source. The draft moves with the worktree unless `--review` was given.

Sessions count as belonging to the project when they were started in the main
checkout, any linked worktree, or a subdirectory of either. You can review a
worktree and still send comments to the session you were using elsewhere.

## Icons and settings

The agent names use these Nerd Font v3 glyphs:

| Agent | Codepoint | Nerd Font name |
| --- | --- | --- |
| `opencode` | `U+F489` | `nf-fa-terminal` |
| `claude` | `U+F005` | `nf-fa-star` |
| `codex` | `U+F121` | `nf-fa-code` |
| `pi` | `U+F1EC` | `nf-fa-calculator` |
| `copilot` | `U+F09B` | `nf-fa-github` |
| `cursor` | `U+F245` | `nf-fa-mouse-pointer` |
| `gemini` | `U+F185` | `nf-fa-sun` |
| `aider` | `U+F075` | `nf-fa-comment` |

Override a glyph when your font maps it differently, for example `NITPICK_ICON_PI='π'`. Other settings:

| Variable | Meaning |
| --- | --- |
| `NITPICK_CLAUDE_PERMISSION_MODE` | Claude permission mode, default `acceptEdits` |
| `NITPICK_CLAUDE_PROJECTS_DIR` | Override Claude session directory |
| `NITPICK_CODEX_SESSIONS_DIR` | Override Codex session directory |
| `NITPICK_PI_SESSION_DIR` | Override Pi session directory |
| `NITPICK_COPILOT_SESSIONS_DIR` | Override Copilot session directory |
| `NITPICK_CURSOR_PROJECTS_DIR` | Override Cursor projects directory (defaults to `~/.cursor/projects`) |
| `COPILOT_HOME` | Copilot CLI home; sessions live in `<home>/session-state` |
| `NITPICK_GEMINI_APPROVAL_MODE` | Gemini approval mode, default `auto_edit` |
| `NITPICK_AIDER_CHAT_HISTORY_FILE` | Override aider chat history file, default `.aider.chat.history.md` in the repo |
| `NITPICK_GEMINI_SESSIONS_DIR` | Override Gemini session directory |
| `NITPICK_AMP_SESSION_DIR` | Override Amp thread directory, default `~/.local/share/amp/threads` |
| `NITPICK_ROO_SESSION_DIR` | Override Roo task directory, default `~/.vscode-mock/global-storage/tasks` |
| `NITPICK_WINDSURF_SESSION_DIR` | Override Cascade trajectory directory, default `~/.codeium/windsurf/cascade` |

Aider keeps one chat per repository, so Nitpick lists it as a single session. Sending uses `aider --message-file <file>`, and resuming adds `--restore-chat-history`. The headless delivery adds `--yes-always` so aider never waits for confirmation.
Gemini sessions live under `$GEMINI_CLI_HOME/tmp` when that variable is set, otherwise under `~/.gemini/tmp`. Session files carry a `projectHash` derived from the repository root, so sessions from other repositories are filtered out.

Amp resumes local threads through `amp threads continue <id> -x`; threads that exist only on ampcode.com cannot be listed. Kilo's CLI is an OpenCode fork, so its session listing and `kilo run --session` flags follow OpenCode's shape. Roo reads the `history_item.json` metadata that the CLI writes beside each task. Windsurf Cascade trajectories are encrypted, so their workspace cannot be read locally: Nitpick attributes each local Cascade conversation to the repository being reviewed. Windsurf and Devin Desktop share a CLI; Nitpick detects `windsurf` first and falls back to `devin`. These CLI shapes are documented in each tool's docs but were not exercised against installed binaries here; adjust the flags with the project's issue tracker if a release changes them.

## Configuration

Nitpick reads `$XDG_CONFIG_HOME/nitpick/config.toml` (or `~/.config/nitpick/config.toml`).
Use `--config <path>` to point at another file. A missing file is fine; a
malformed one is an error.

```toml
[defaults]
source = "working-tree"   # working-tree, staged, ref, or pr
ref = "main"              # used when source is "ref"
agent = "claude"          # preselect this agent's sessions

[[templates]]
label = "ask why"
body = "Why is this needed? Please explain the reasoning here."

[agents.claude]
icon = "C"
session_dir = "/home/me/.claude/projects"
permission_mode = "acceptEdits"
```

Command-line flags and `NITPICK_*` environment variables take precedence over
the file. `[agents.<id>]` keys are the agent IDs shown in the session picker;
`session_dir` maps to that agent's existing path override, and unknown keys
are ignored. Set top-level `icons = "ascii"` to show plain bracketed agent
badges instead of Nerd Font glyphs; unset keeps the glyphs, and per-agent icon
overrides still win.

## Releases

Stable releases are built when a version tag is pushed:

```
git tag v0.1.0
git push origin v0.1.0
```

The Release workflow runs GoReleaser and publishes archives and checksums for
Linux and macOS on amd64 and arm64. It also writes the cask into `Casks/` in
this repository, which makes the repository a Homebrew tap:

```
brew tap HuntedRaven7/nitpick
brew install --cask HuntedRaven7/nitpick/nitpick
```

The cask is published in the [homebrew-nitpick](https://github.com/HuntedRaven7/homebrew-nitpick) tap.

Each release archive gets an SPDX SBOM (`<archive>.sbom.json`) generated by Syft. The Release workflow also creates a checksum-backed attestation for the artifacts listed in `checksums.txt` using GitHub's OIDC-based `actions/attest`, which needs no signing key or paid tooling. Verify a downloaded archive with:

```
gh attestation verify --owner HuntedRaven7 ./nitpick_0.1.0_linux_amd64.tar.gz
```

Attestations are created only in the Release workflow on GitHub Actions, where the OIDC identity exists; Nightly snapshots and local `make release` do not attest. SBOM generation requires Syft on `PATH` for local release targets — CI installs it.

Development lands on `main`. A separate `nightly` branch is synced from `main`
by the Nightly workflow, which runs daily at 05:17 UTC and on manual dispatch.
It builds a snapshot from that branch and replaces the `nightly` prerelease with
new archives and checksums. Nightly builds do not update the cask or create
attestations; stable releases come only from `v*` tags pushed from `main`.

Locally, `make release` runs the stable release from a pushed tag and
`make nightly` builds a snapshot without publishing.

## Plugins

A plugin adds an agent without changing Nitpick or waiting for a release. Install one from a **local git repository** or an **HTTPS git URL**:

```
nitpick --add-plugin ../my-nitpick-plugin
nitpick --add-plugin https://github.com/you/my-nitpick-plugin.git
nitpick --list-plugins
nitpick --remove-plugin myagent
```

A local install clones the repository into the user config directory (`nitpick/plugins` under `os.UserConfigDir()`, or `NITPICK_PLUGIN_DIR` if set). `--add-plugin` fails if the manifest is missing or invalid. Installing the same manifest twice is a no-op; a different plugin with the same ID must be removed first. `--list-plugins` prints `id`, `name`, and `command` for each installed plugin. Removal deletes that plugin's directory.

A remote install records the source URL and the commit it cloned in `manifest.json`. Reinstalling the same URL and commit is a no-op; a new commit requires removing the plugin first, so updates are explicit. `file://` URLs are accepted for offline installs.

A plugin repository needs a `manifest.json` at its root:

```json
{
  "id": "myagent",
  "name": "My Agent",
  "icon": "󰏖",
  "command": "bin/myagent.sh",
  "protocol": 1
}
```

`id` must be lowercase letters, digits, `-` or `_`, and must not collide with a built-in agent. `command` is either a path relative to the plugin directory or a bare name found on `PATH`. `icon` is optional; `NITPICK_ICON_<ID>` still overrides it. `protocol` defaults to `1`.

The command speaks a small external-process protocol. Nitpick runs it with the working directory set to the plugin directory:

| Invocation | Contract |
| --- | --- |
| `<command> sessions <repo-root>` | Print a JSON array of `{"id","title","directory","updated_at"}` to stdout and nothing else. `updated_at` is RFC 3339. Sessions outside the repository (including its other worktrees) are filtered out. |
| `<command> send <repo-root> <session-id>` | Read the review prompt from stdin. An empty session ID starts a new session. Output is streamed into Nitpick's status line. |

A minimal plugin looks like this:

```sh
#!/bin/sh
case "$1" in
  sessions) printf '[{"id":"s1","title":"chat","directory":"%s","updated_at":"2026-01-02T03:04:05Z"}]\n' "$2" ;;
  send) cat >/dev/null ;; # read stdin, then resume "$3" in your agent
esac
```

Plugins use the same `agent.Harness` detection, session, and delivery seams as built-in agents. An external command was chosen over native Go cgo plugins: it needs no matching toolchain or build flags, works across releases, and keeps a broken plugin from crashing Nitpick.

## Add another agent

Implement `agent.Harness` in `internal/agent` and add it to `agent.All`. Detection, session listing, and delivery all live behind that interface. Open issues track the agents we have not added yet. The plugin protocol above is the alternative when the integration should live outside this repository.

## Design notes

[docs/DESIGN.md](docs/DESIGN.md) records the package layout and the decisions behind it.
