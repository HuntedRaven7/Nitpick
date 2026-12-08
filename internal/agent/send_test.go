package agent

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSendCommands(t *testing.T) {
	bin := t.TempDir()
	logFile := filepath.Join(bin, "args.log")
	for _, name := range []string{"opencode", "claude", "codex", "pi", "copilot", "cline", "cn", "cursor-agent", "gemini", "aider", "amp", "kilo", "roo", "windsurf"} {
		script := "#!/bin/sh\nif [ \"$1\" = \"--help\" ]; then printf '%s\\n' '--prompt-file'; exit 0; fi\nprintf '%s\\n' \"$*\" | sed -E 's@[^ ]*nitpick-prompt-[^ ]*@<prompt-file>@g' >> " + logFile + "\n"
		if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	root := t.TempDir()

	for _, h := range All {
		if err := h.Send(context.Background(), root, "ses_42", "explain this"); err != nil {
			t.Fatalf("%s.Send: %v", h.ID(), err)
		}
	}
	data, err := os.ReadFile(logFile)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	want := []string{
		"run --session ses_42",
		"-p --resume ses_42 --permission-mode acceptEdits",
		"exec resume ses_42 -",
		"--print --session ses_42",
		"--resume=ses_42",
		"--id ses_42",
		"--fork ses_42 -p",
		"--prompt-file <prompt-file> --resume ses_42 --yolo",
		"--approval-mode auto_edit --resume ses_42",
		"--yes-always --restore-chat-history --chat-history-file .aider.chat.history.md --message-file <prompt-file>",
		"threads continue ses_42 -x",
		"run --session ses_42",
		"--print --session-id ses_42 --stdin-prompt-stream --output-format stream-json",
		"--print --resume ses_42 --prompt-file <prompt-file>",
	}
	if len(lines) != len(want) {
		t.Fatalf("got %d commands: %q", len(lines), lines)
	}
	for i := range want {
		if lines[i] != want[i] {
			t.Errorf("command %d = %q, want %q", i, lines[i], want[i])
		}
	}
}

func TestSendNewSessionOmitsResume(t *testing.T) {
	bin := t.TempDir()
	logFile := filepath.Join(bin, "args.log")
	script := "#!/bin/sh\nprintf '%s\\n' \"$*\" >> " + logFile + "\n"
	if err := os.WriteFile(filepath.Join(bin, "opencode"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	if err := (Opencode{}).Send(context.Background(), t.TempDir(), "", "hello"); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(logFile)
	if strings.Contains(string(data), "--session") {
		t.Errorf("new session should not pass --session: %q", data)
	}
}

func TestClineSendNewSessionOmitsID(t *testing.T) {
	bin := t.TempDir()
	logFile := filepath.Join(bin, "args.log")
	stdinFile := filepath.Join(bin, "stdin.log")
	script := "#!/bin/sh\nprintf '%s\\n' \"$*\" >> " + logFile + "\ncat > " + stdinFile + "\n"
	if err := os.WriteFile(filepath.Join(bin, "cline"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	if err := (Cline{}).Send(context.Background(), t.TempDir(), "", "hello"); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(logFile)
	if strings.TrimSpace(string(data)) != "" {
		t.Errorf("new session command = %q, want no arguments", data)
	}
	stdin, _ := os.ReadFile(stdinFile)
	if strings.TrimSpace(string(stdin)) != "hello" {
		t.Errorf("new session stdin = %q, want hello", stdin)
	}
}
