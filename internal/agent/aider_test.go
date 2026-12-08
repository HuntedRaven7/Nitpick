package agent

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAiderRegistered(t *testing.T) {
	h, ok := ByID("aider")
	if !ok {
		t.Fatal("aider is not registered in agent.All")
	}
	if h.ID() != "aider" || h.Name() != "aider" {
		t.Fatalf("registered harness = %q, %q", h.ID(), h.Name())
	}
}

func TestAiderListSessions(t *testing.T) {
	root := t.TempDir()
	history := filepath.Join(root, ".aider.chat.history.md")
	writeSession(t, history, "# aider chat started\n\n#### Fix the parser\n\nDone.\n")
	stamp := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	if err := os.Chtimes(history, stamp, stamp); err != nil {
		t.Fatal(err)
	}

	sessions, err := (Aider{}).ListSessions(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 1 {
		t.Fatalf("got %d sessions, want 1: %v", len(sessions), sessions)
	}
	got := sessions[0]
	if got.ID != aiderSessionID || got.Title != "Fix the parser" || got.Directory != root || !got.UpdatedAt.Equal(stamp) {
		t.Fatalf("session = %+v", got)
	}
}

func TestAiderListSessionsWithoutHistory(t *testing.T) {
	sessions, err := (Aider{}).ListSessions(t.TempDir())
	if err != nil || len(sessions) != 0 {
		t.Fatalf("got %v, %v; want no sessions and no error", sessions, err)
	}
}

func TestAiderListSessionsWithOverride(t *testing.T) {
	root := t.TempDir()
	history := filepath.Join(t.TempDir(), "custom-history.md")
	writeSession(t, history, "#### Custom chat\n")
	t.Setenv("NITPICK_AIDER_CHAT_HISTORY_FILE", history)

	sessions, err := (Aider{}).ListSessions(root)
	if err != nil || len(sessions) != 1 || sessions[0].Title != "Custom chat" || sessions[0].Directory != root {
		t.Fatalf("got %v, %v", sessions, err)
	}
}

func TestAiderSendCommands(t *testing.T) {
	bin := t.TempDir()
	logFile := filepath.Join(bin, "args.log")
	script := "#!/bin/sh\nprintf '%s\\n' \"$*\" | sed -E 's@[^ ]*nitpick-prompt-[^ ]*@<prompt-file>@g' >> " + logFile + "\n"
	if err := os.WriteFile(filepath.Join(bin, "aider"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	root := t.TempDir()

	h := Aider{}
	if !h.Detect() {
		t.Fatal("aider should be detected")
	}
	if err := h.Send(context.Background(), root, "", "explain this"); err != nil {
		t.Fatal(err)
	}
	custom := filepath.Join(t.TempDir(), "custom-history.md")
	t.Setenv("NITPICK_AIDER_CHAT_HISTORY_FILE", custom)
	if err := h.Send(context.Background(), root, aiderSessionID, "fix it"); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(logFile)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	want := []string{
		"--yes-always --chat-history-file .aider.chat.history.md --message-file <prompt-file>",
		"--yes-always --restore-chat-history --chat-history-file " + custom + " --message-file <prompt-file>",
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
