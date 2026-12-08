# Prompt delivery evidence

Sources reviewed on 2026-12-08. A CLI was changed only when its own documentation or source shows the delivery path. No installed CLI was run for this work. Cases based on inference are marked below.

| Built-in | Prompt on stdin? | Invocation used | Official source |
| --- | --- | --- | --- |
| `opencode` | Yes. `run` reads stdin as the prompt when no message argument is given. | `opencode run --session <id>` with the prompt on stdin | https://github.com/anomalyco/opencode/blob/dev/packages/cli-rs/crates/cli/src/commands/run.rs#L83-L96, https://github.com/anomalyco/opencode/blob/dev/packages/cli-rs/crates/cli/src/commands/run.rs#L231-L237, and https://opencode.ai/docs/cli/commands.md |
| `claude` | Yes, inferred. The headless docs say non-interactive mode reads stdin and show piped input with a prompt argument; they do not give an explicit stdin-only example. Piped input is capped at 10 MB. | `claude -p --resume <id> --permission-mode <mode>` | https://code.claude.com/docs/en/headless.md and https://code.claude.com/docs/en/cli-reference.md |
| `codex` | Yes. "Use `codex exec -` when stdin should become the full prompt." | `codex exec resume <id> -` | https://learn.chatgpt.com/docs/non-interactive-mode |
| `pi` | Yes. Piped stdin is prepended to the first prompt; with no message argument it is the prompt. | `pi --print --session <id>` | https://docs.pi.dev/latest/cli |
| `copilot` | Yes. Piping a prompt runs Copilot programmatically; piped input is ignored when `-p` also supplies a prompt, so `-p` is omitted. | `copilot --resume=<id>` | https://docs.github.com/en/copilot/how-tos/copilot-cli/automate-copilot-cli/run-cli-programmatically |
| `cline` | Yes. The CLI reference shows `echo "prompt" | cline`; `--id` resumes a session. | `cline --id <id>` | https://docs.cline.bot/cli/cli-reference |
| `cursor` | The Grok Build 2.x CLI accepts `--prompt-file`. The legacy Cursor CLI has no stdin or prompt-file flag. Nitpick probes `cursor-agent --help`. Without the flag it writes the full prompt to a 0600 file inside a 0700 temp directory outside `repoRoot`, passes `--add-dir <dir>`, and passes only a fixed instruction naming the file in argv. When `TMPDIR` points inside `repoRoot`, the helper discards that directory and retries outside, or returns an error if none is writable. This assumes the agent reads the file and carries out the prompt; no installed legacy CLI was exercised here. | `cursor-agent --prompt-file <file> --resume <id> --yolo` (legacy: `cursor-agent -p --resume <id> --add-dir <dir> <fixed instruction>`) | https://github.com/xai-org/grok-build/blob/main/crates/codegen/xai-grok-pager/docs/user-guide/14-headless-mode.md and https://docs.grok.com/build/cli/reference |
| `gemini` | Yes. The headless docs accept prompts on stdin; `--prompt` is a string flag appended to stdin input, so it is omitted here. | `gemini --approval-mode <mode> --resume <id>` | https://google-gemini.github.io/gemini-cli/docs/cli/headless.html and https://github.com/google-gemini/gemini-cli/blob/main/docs/cli/cli-reference.md |
| `aider` | No piped prompt. `--message-file <file>` reads the prompt from a file. | `aider --yes-always --restore-chat-history --chat-history-file <file> --message-file <prompt-file>` | https://aider.chat/docs/scripting.html and https://github.com/Aider-AI/aider/blob/main/aider/args.py |
| `amp` | Yes. Execute mode accepts piped input with `-x`; `amp threads continue <id>` attaches to a thread. | `amp threads continue <id> -x` | https://ampcode.com/docs/cli/execute-mode and https://ampcode.com/docs/threads |
| `kilo` | Yes. Kilo's OpenCode fork reads stdin in `run` when no message argument is given. | `kilo run --session <id>` with the prompt on stdin | https://github.com/Kilo-Org/kilocode/blob/main/packages/opencode/src/cli/cmd/run.ts#L446-L461 and https://github.com/Kilo-Org/kilocode/blob/main/packages/opencode/test/cli/run/run-stdin.process.test.ts |
| `roo` | Yes, through the documented NDJSON start command. The CLI source requires `--print` and `--output-format stream-json` with this mode. | `roo --print --session-id <id> --stdin-prompt-stream --output-format stream-json` with `{"command":"start","requestId":"1","prompt":"..."}` on stdin | https://github.com/RooCodeInc/Roo-Code/blob/main/apps/cli/README.md and https://github.com/RooCodeInc/Roo-Code/blob/main/apps/cli/src/index.ts |
| `windsurf` | No piped prompt. `--prompt-file <file>` supplies the prompt in print mode. | `windsurf --print --resume <id> --prompt-file <file>` | https://docs.devin.ai/cli/reference/commands.md |
| `continue` | Yes. `-p` reads stdin. It must be the last token so `--fork <id>` is not parsed as the prompt. `--fork` is defined in the CLI source but not listed in the headless docs; see [issue 13542](https://github.com/continuedev/continue/issues/13542). | `cn --fork <id> -p` with the prompt on stdin | https://docs.continue.dev/cli/headless-mode, https://github.com/continuedev/continue/blob/main/extensions/cli/src/index.ts, and https://github.com/continuedev/continue/blob/main/extensions/cli/src/util/stdin.ts |

The legacy file-reading pattern comes from a recorded case using `cursor-agent -p --mode ask --trust --output-format text` with a ~131 KB prompt: [issue 669](https://github.com/open-gsd/gsd-core/issues/669) and [PR 686](https://github.com/open-gsd/gsd-core/pull/686). Nitpick omits `--mode ask` and `--output-format text` because its review prompt asks the agent to change code. The legacy CLI's recorded [help text](https://raw.githubusercontent.com/garrytan/g-harness-evals/main/harnesses/cursor/cli-help.txt) has no prompt flag and does list `--add-dir <path>`; piped prompts are ignored ([ORCH issue 14](https://github.com/oxgeneral/ORCH/issues/14)).

Changed in this PR: legacy `cursor` prompt delivery. An earlier PR changed `opencode`, `kilo`, `continue`, `aider`, `windsurf`, and `cursor`; the other eight built-ins were changed before that.

Legacy Cursor receives a fixed instruction naming a 0600 file in a 0700 temp directory outside `repoRoot` instead of the prompt in argv. `--add-dir` grants the CLI access to that directory.

## Test evidence

The legacy Cursor red run showed `args = ["-p" "--resume" "ses_42" "Treat the file at ..."], want 6 arguments` in `Send`, `SendStream`, and both help-probe tests. After the fix, `go test ./internal/agent -count=1` passed with the sentinel in a 0600 file inside a 0700 directory outside the repo, absent from argv and stdin, no entry in `git status`, and the directory removed after delivery or `Stream.Close`. Fakes only; no installed CLI was exercised.

## Gate

Run at the final worktree head:

- `go test ./...`: pass, all packages.
- `go vet ./...`: pass.
- `make build`: pass.
- `./scripts/e2e.sh`: `e2e ok`.
- `gofmt -l .`: no output.
