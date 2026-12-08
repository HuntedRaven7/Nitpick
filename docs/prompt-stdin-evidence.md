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
| `cursor` | The Grok Build 2.x CLI accepts `--prompt-file`. The legacy Cursor CLI has no stdin or prompt-file flag. Nitpick probes `cursor-agent --help` and keeps the positional prompt when the flag is absent. | `cursor-agent --prompt-file <file> --resume <id> --yolo` (legacy: `cursor-agent -p --resume <id> <prompt>`) | https://github.com/xai-org/grok-build/blob/main/crates/codegen/xai-grok-pager/docs/user-guide/14-headless-mode.md and https://docs.grok.com/build/cli/reference |
| `gemini` | Yes. The headless docs accept prompts on stdin; `--prompt` is a string flag appended to stdin input, so it is omitted here. | `gemini --approval-mode <mode> --resume <id>` | https://google-gemini.github.io/gemini-cli/docs/cli/headless.html and https://github.com/google-gemini/gemini-cli/blob/main/docs/cli/cli-reference.md |
| `aider` | No piped prompt. `--message-file <file>` reads the prompt from a file. | `aider --yes-always --restore-chat-history --chat-history-file <file> --message-file <prompt-file>` | https://aider.chat/docs/scripting.html and https://github.com/Aider-AI/aider/blob/main/aider/args.py |
| `amp` | Yes. Execute mode accepts piped input with `-x`; `amp threads continue <id>` attaches to a thread. | `amp threads continue <id> -x` | https://ampcode.com/docs/cli/execute-mode and https://ampcode.com/docs/threads |
| `kilo` | Yes. Kilo's OpenCode fork reads stdin in `run` when no message argument is given. | `kilo run --session <id>` with the prompt on stdin | https://github.com/Kilo-Org/kilocode/blob/main/packages/opencode/src/cli/cmd/run.ts#L446-L461 and https://github.com/Kilo-Org/kilocode/blob/main/packages/opencode/test/cli/run/run-stdin.process.test.ts |
| `roo` | Yes, through the documented NDJSON start command. The CLI source requires `--print` and `--output-format stream-json` with this mode. | `roo --print --session-id <id> --stdin-prompt-stream --output-format stream-json` with `{"command":"start","requestId":"1","prompt":"..."}` on stdin | https://github.com/RooCodeInc/Roo-Code/blob/main/apps/cli/README.md and https://github.com/RooCodeInc/Roo-Code/blob/main/apps/cli/src/index.ts |
| `windsurf` | No piped prompt. `--prompt-file <file>` supplies the prompt in print mode. | `windsurf --print --resume <id> --prompt-file <file>` | https://docs.devin.ai/cli/reference/commands.md |
| `continue` | Yes. `-p` reads stdin. It must be the last token so `--fork <id>` is not parsed as the prompt. The `--fork <id>` flag is not verified by the cited docs; see [issue 13542](https://github.com/continuedev/continue/issues/13542). | `cn --fork <id> -p` with the prompt on stdin | https://docs.continue.dev/cli/headless-mode, https://github.com/continuedev/continue/blob/main/extensions/cli/src/index.ts, and https://github.com/continuedev/continue/blob/main/extensions/cli/src/util/stdin.ts |
Changed adapters: all 14 built-ins. `claude`, `codex`, `pi`, `copilot`, `cline`, `gemini`, `amp`, `roo`, `opencode`, `kilo`, and `continue` use stdin. `aider`, `windsurf`, and `cursor` use a 0600 prompt file.

Exception: a legacy Cursor CLI without `--prompt-file` still takes the prompt as a positional argument.

## Test evidence

The first red run covered `opencode`, `kilo`, and `continue` in both `Send` and `SendStream`. Each case showed an empty stdin log, the sentinel in argv, and the old flag order for `cn`. The second red run covered `aider`, `windsurf`, and `cursor` in both modes. Each case showed the sentinel in argv with no prompt file. A legacy Cursor help fixture passed throughout as the control. After each fix, `go test ./internal/agent -count=1` passed, including exact argv checks, mode 0600 checks, and removal of every prompt file after delivery. Fakes only; no installed CLI was exercised.

## Gate

Run at the final worktree head:

- `go test ./...`: pass, all packages.
- `go vet ./...`: pass.
- `make build`: pass.
- `./scripts/e2e.sh`: `e2e ok`.
- `gofmt -l .`: no output.
