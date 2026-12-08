package agent

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const promptSentinel = "PROMPT-SENTINEL-7F3A9C"

var stdinHarnesses = []struct {
	id       string
	h        Harness
	wantArgs string
}{
	{"claude", Claude{}, "-p --resume ses_42 --permission-mode acceptEdits"},
	{"codex", Codex{}, "exec resume ses_42 -"},
	{"pi", Pi{}, "--print --session ses_42"},
	{"copilot", Copilot{}, "--resume=ses_42"},
	{"cline", Cline{}, "--id ses_42"},
	{"gemini", Gemini{}, "--approval-mode auto_edit --resume ses_42"},
	{"amp", Amp{}, "threads continue ses_42 -x"},
	{"roo", Roo{}, "--print --session-id ses_42 --stdin-prompt-stream --output-format stream-json"},
	{"opencode", Opencode{}, "run --session ses_42"},
	{"kilo", Kilo{}, "run --session ses_42"},
	{"continue", Continue{}, "--fork ses_42 -p"},
}

func installPromptFakes(t *testing.T, bin string) {
	t.Helper()
	script := "#!/bin/sh\nprintf '%s\\n' \"$*\" >> \"$NITPICK_TEST_ARGS_LOG\"\ncat > \"$NITPICK_TEST_STDIN_LOG\"\n"
	for _, name := range []string{"opencode", "claude", "codex", "pi", "copilot", "cline", "cn", "cursor-agent", "gemini", "aider", "amp", "kilo", "roo", "windsurf"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestPromptDeliveredOnStdin(t *testing.T) {
	bin := t.TempDir()
	installPromptFakes(t, bin)

	for _, tc := range stdinHarnesses {
		for _, mode := range []string{"Send", "SendStream"} {
			t.Run(tc.id+"/"+mode, func(t *testing.T) {
				argsLog := filepath.Join(bin, tc.id+"-"+mode+"-args.log")
				stdinLog := filepath.Join(bin, tc.id+"-"+mode+"-stdin.log")
				t.Setenv("NITPICK_TEST_ARGS_LOG", argsLog)
				t.Setenv("NITPICK_TEST_STDIN_LOG", stdinLog)

				ctx := context.Background()
				if mode == "Send" {
					if err := tc.h.Send(ctx, t.TempDir(), "ses_42", promptSentinel); err != nil {
						t.Fatalf("%s.Send: %v", tc.id, err)
					}
				} else {
					stream, err := tc.h.SendStream(ctx, t.TempDir(), "ses_42", promptSentinel)
					if err != nil {
						t.Fatalf("%s.SendStream: %v", tc.id, err)
					}
					for {
						if _, err := stream.ReadLine(); err == io.EOF {
							break
						} else if err != nil {
							t.Fatalf("%s ReadLine: %v", tc.id, err)
						}
					}
					if err := stream.Close(); err != nil {
						t.Fatalf("%s Close: %v", tc.id, err)
					}
				}

				stdin, err := os.ReadFile(stdinLog)
				if err != nil {
					t.Fatal(err)
				}
				if !strings.Contains(string(stdin), promptSentinel) {
					t.Errorf("%s %s stdin = %q, want prompt sentinel", tc.id, mode, stdin)
				}
				args, err := os.ReadFile(argsLog)
				if err != nil {
					t.Fatal(err)
				}
				if strings.Contains(string(args), promptSentinel) {
					t.Errorf("%s %s args = %q, want no prompt", tc.id, mode, args)
				}
				if got := strings.TrimSpace(string(args)); got != tc.wantArgs {
					t.Errorf("%s %s args = %q, want %q", tc.id, mode, got, tc.wantArgs)
				}
			})
		}
	}
}

func TestArgvHarnessesKeepPromptOnCommandLine(t *testing.T) {
	bin := t.TempDir()
	installPromptFakes(t, bin)
	argsLog := filepath.Join(bin, "argv.log")
	stdinLog := filepath.Join(bin, "argv-stdin.log")
	t.Setenv("NITPICK_TEST_ARGS_LOG", argsLog)
	t.Setenv("NITPICK_TEST_STDIN_LOG", stdinLog)

	for _, h := range []Harness{Opencode{}, Cursor{}, Kilo{}, Windsurf{}, Aider{}, Continue{}} {
		if err := h.Send(context.Background(), t.TempDir(), "ses_42", promptSentinel); err != nil {
			t.Fatalf("%s.Send: %v", h.ID(), err)
		}
	}
	args, err := os.ReadFile(argsLog)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(args)), "\n")
	if len(lines) != 6 {
		t.Fatalf("got %d commands: %q", len(lines), lines)
	}
	for i, line := range lines {
		if !strings.Contains(line, promptSentinel) {
			t.Errorf("command %d = %q, want prompt sentinel", i, line)
		}
	}
	content, err := os.ReadFile(stdinLog)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(content), promptSentinel) {
		t.Errorf("argv harnesses received prompt on stdin: %q", content)
	}
}
