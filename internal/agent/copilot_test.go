package agent

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestCopilotSessionsIn(t *testing.T) {
	root := t.TempDir()
	base := t.TempDir()
	other := t.TempDir()

	writeSession(t, filepath.Join(base, "ses-1", "workspace.yaml"),
		"id: ses-1\ncwd: "+root+"\nname: Fix the parser\ncreated_at: 2026-01-02T03:00:00Z\n")
	writeSession(t, filepath.Join(base, "ses-1", "events.jsonl"),
		`{"type":"user/message","id":"1","timestamp":"2026-01-02T03:04:05Z","data":{"content":"please fix the parser"}}`+"\n")

	writeSession(t, filepath.Join(base, "ses-2", "workspace.yaml"),
		"id: ses-2\ncwd: "+other+"\nname: Other repository\n")
	writeSession(t, filepath.Join(base, "ses-2", "events.jsonl"),
		`{"type":"user/message","id":"2","timestamp":"2026-01-04T03:04:05Z","data":{"content":"unrelated"}}`+"\n")

	writeSession(t, filepath.Join(base, "ses-3", "workspace.yaml"),
		"id: ses-3\ncwd: \""+root+"\"\nname: \"\"\n")
	writeSession(t, filepath.Join(base, "ses-3", "events.jsonl"),
		`{"type":"user/message","id":"3","timestamp":"2026-01-03T03:04:05Z","data":{"content":"why this loop?"}}`+"\n")

	writeSession(t, filepath.Join(base, "orphan", "events.jsonl"), "")

	sessions, err := copilotSessionsIn(base, root)
	if err != nil || len(sessions) != 2 {
		t.Fatalf("got %v, %v", sessions, err)
	}
	want := []Session{
		{ID: "ses-3", Title: "why this loop?", Directory: root, UpdatedAt: time.Date(2026, 1, 3, 3, 4, 5, 0, time.UTC)},
		{ID: "ses-1", Title: "Fix the parser", Directory: root, UpdatedAt: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)},
	}
	for i := range want {
		if sessions[i].ID != want[i].ID || sessions[i].Title != want[i].Title ||
			sessions[i].Directory != want[i].Directory || !sessions[i].UpdatedAt.Equal(want[i].UpdatedAt) {
			t.Errorf("session %d = %+v, want %+v", i, sessions[i], want[i])
		}
	}
}

func TestCopilotSessionsDir(t *testing.T) {
	t.Setenv("NITPICK_COPILOT_SESSIONS_DIR", "")
	home := t.TempDir()
	t.Setenv("COPILOT_HOME", home)
	if got, want := copilotSessionsDir(), filepath.Join(home, "session-state"); got != want {
		t.Errorf("COPILOT_HOME dir = %q, want %q", got, want)
	}

	override := t.TempDir()
	t.Setenv("NITPICK_COPILOT_SESSIONS_DIR", override)
	if got := copilotSessionsDir(); got != override {
		t.Errorf("override dir = %q, want %q", got, override)
	}
}

func TestCopilotDetectAndSend(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fixture")
	}
	bin := t.TempDir()
	logFile := filepath.Join(bin, "args.log")
	script := "#!/bin/sh\nprintf '%s\\n' \"$*\" >> " + logFile + "\n"
	if err := os.WriteFile(filepath.Join(bin, "copilot"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	if !(Copilot{}).Detect() {
		t.Fatal("copilot should be detected")
	}

	root := t.TempDir()
	if err := (Copilot{}).Send(context.Background(), root, "ses_1", "explain this"); err != nil {
		t.Fatal(err)
	}
	if err := (Copilot{}).Send(context.Background(), root, "", "hello"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(logFile)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	want := []string{"-p explain this --resume=ses_1", "-p hello"}
	if len(lines) != len(want) {
		t.Fatalf("got %d commands: %q", len(lines), lines)
	}
	for i := range want {
		if lines[i] != want[i] {
			t.Errorf("command %d = %q, want %q", i, lines[i], want[i])
		}
	}
}
