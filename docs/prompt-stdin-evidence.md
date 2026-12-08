# Prompt delivery evidence

Sources checked on 2026-12-08. A CLI was changed only when its own documentation covers stdin prompt input. Cases based on inference are marked below. No flag was borrowed from another CLI.

| Built-in | Prompt on stdin? | Invocation used | Official source |
| --- | --- | --- | --- |
| `opencode` | No. `run` takes the message as a positional argument; stdin is used by ACP, not by `run`. | `opencode run --session <id> <prompt>` | https://opencode.ai/docs/cli/commands/ |
| `claude` | Yes, inferred. The headless docs say non-interactive mode reads stdin and show piped input with a prompt argument; they do not give an explicit stdin-only example. Piped input is capped at 10 MB. | `claude -p --resume <id> --permission-mode <mode>` | https://code.claude.com/docs/en/headless.md and https://code.claude.com/docs/en/cli-reference.md |
| `codex` | Yes. "Use `codex exec -` when stdin should become the full prompt." | `codex exec resume <id> -` | https://learn.chatgpt.com/docs/non-interactive-mode |
| `pi` | Yes. Piped stdin is prepended to the first prompt; with no message argument it is the prompt. | `pi --print --session <id>` | https://docs.pi.dev/latest/cli |
| `copilot` | Yes. Piping a prompt runs Copilot programmatically; piped input is ignored when `-p` also supplies a prompt, so `-p` is omitted. | `copilot --resume=<id>` | https://docs.github.com/en/copilot/how-tos/copilot-cli/automate-copilot-cli/run-cli-programmatically |
| `cline` | Yes. The CLI reference shows `echo "prompt" | cline`; `--id` resumes a session. | `cline --id <id>` | https://docs.cline.bot/cli/cli-reference |
| `cursor` | No. The current Cursor CLI documentation shows a headless prompt flag and an ACP protocol; it does not document a piped prompt. | `cursor-agent -p --resume <id> <prompt>` | https://cursor.com/cli and https://docs.grok.com/build/cli/headless-scripting |
| `gemini` | Yes. The headless docs accept prompts on stdin; `--prompt` is a string flag appended to stdin input, so it is omitted here. | `gemini --approval-mode <mode> --resume <id>` | https://google-gemini.github.io/gemini-cli/docs/cli/headless.html and https://github.com/google-gemini/gemini-cli/blob/main/docs/cli/cli-reference.md |
| `aider` | No. The options reference lists `--message` and `--message-file`; no stdin prompt option is documented. | `aider --yes-always --restore-chat-history --chat-history-file <file> --message <prompt>` | https://aider.chat/docs/config/options.html |
| `amp` | Yes. Execute mode accepts piped input with `-x`; `amp threads continue <id>` attaches to a thread. | `amp threads continue <id> -x` | https://ampcode.com/docs/cli/execute-mode and https://ampcode.com/docs/threads |
| `kilo` | No. The CLI reference describes `kilo run [message..]` and does not document stdin prompt input. | `kilo run --session <id> <prompt>` | https://kilo.ai/docs/code-with-ai/platforms/cli-reference |
| `roo` | Yes, through the documented NDJSON start command. The CLI source requires `--print` and `--output-format stream-json` with this mode. | `roo --print --session-id <id> --stdin-prompt-stream --output-format stream-json` with `{"command":"start","requestId":"1","prompt":"..."}` on stdin | https://github.com/RooCodeInc/Roo-Code/blob/main/apps/cli/README.md and https://github.com/RooCodeInc/Roo-Code/blob/main/apps/cli/src/index.ts |
| `windsurf` | No. The Devin/Windsurf CLI reference documents `--print [PROMPT]` and `--prompt-file`, not a piped prompt. | `windsurf --print --resume <id> <prompt>` | https://docs.devin.ai/cli/reference/commands |
| `continue` | No. Piping adds context to `cn -p "<prompt>"`; the docs do not document a piped prompt. The `--fork <id>` flag is not verified by the cited docs; see [issue 13542](https://github.com/continuedev/continue/issues/13542). | `cn -p --fork <id> <prompt>` | https://docs.continue.dev/cli/headless-mode and https://github.com/continuedev/continue/issues/13542 |
Changed adapters: `claude`, `codex`, `pi`, `copilot`, `cline`, `gemini`, `amp`, `roo`.

Unchanged argv adapters: `opencode`, `cursor`, `aider`, `kilo`, `windsurf`, `continue`.

## Test evidence

Before the fix, `go test ./internal/agent -run 'TestPromptDeliveredOnStdin|TestArgvHarnessesKeepPromptOnCommandLine' -count=1` failed for all eight changed adapters in both `Send` and `SendStream`. Each failure showed an empty stdin log and the sentinel in argv. After the fix, `go test ./internal/agent -count=1` passes, including the exact argv expectations and the guard that the six argv adapters still receive the prompt on the command line.

## Gate

Run at the final worktree head:

- `go test ./...`: pass, all packages.
- `go vet ./...`: pass.
- `make build`: pass.
- `./scripts/e2e.sh`: `e2e ok`.
- `gofmt -l .`: no output.
