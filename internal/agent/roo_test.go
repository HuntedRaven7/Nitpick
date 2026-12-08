package agent

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestRooRegistered(t *testing.T) {
	found := false
	for _, h := range All {
		if h.ID() == "roo" {
			found = true
			if h.Name() != "Roo Code" {
				t.Fatalf("registered harness = %q, %q", h.ID(), h.Name())
			}
		}
	}
	if !found {
		t.Fatal("roo is not registered in agent.All")
	}
}

func TestRooSessionsIn(t *testing.T) {
	root := t.TempDir()
	other := t.TempDir()
	base := t.TempDir()
	writeSession(t, filepath.Join(base, "task-1", "history_item.json"), `{"id":"task-1","task":"Fix the parser","workspace":"`+root+`","ts":1767323045000}`+"\n")
	writeSession(t, filepath.Join(base, "task-2", "history_item.json"), `{"workspace":"`+filepath.Join(root, "sub")+`","ts":"2026-01-03T03:04:05Z"}`+"\n")
	writeSession(t, filepath.Join(base, "task-3", "history_item.json"), `{"id":"task-3","task":"Other repo","workspace":"`+other+`","ts":1767326645000}`+"\n")

	sessions, err := rooSessionsIn(base, root)
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 2 {
		t.Fatalf("got %d sessions: %+v", len(sessions), sessions)
	}
	if sessions[0].ID != "task-2" || sessions[0].Title != "Roo task task-2" || sessions[0].Directory != filepath.Join(root, "sub") || !sessions[0].UpdatedAt.Equal(time.Date(2026, 1, 3, 3, 4, 5, 0, time.UTC)) {
		t.Errorf("session 0 = %+v", sessions[0])
	}
	if sessions[1].ID != "task-1" || sessions[1].Title != "Fix the parser" || sessions[1].Directory != root || sessions[1].UpdatedAt.Year() != 2026 {
		t.Errorf("session 1 = %+v", sessions[1])
	}
}

func TestRooMissingSessionDirIsEmpty(t *testing.T) {
	sessions, err := rooSessionsIn(filepath.Join(t.TempDir(), "absent"), t.TempDir())
	if err != nil || len(sessions) != 0 {
		t.Fatalf("got %v, %v", sessions, err)
	}
}

func TestRooDetectAndSend(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fixture")
	}
	bin := t.TempDir()
	logFile := filepath.Join(bin, "args.log")
	script := "#!/bin/sh\nprintf '%s\\n' \"$*\" >> " + logFile + "\n"
	if err := os.WriteFile(filepath.Join(bin, "roo"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	if !(Roo{}).Detect() {
		t.Fatal("roo should be detected")
	}

	root := t.TempDir()
	if err := (Roo{}).Send(context.Background(), root, "task-1", "explain this"); err != nil {
		t.Fatal(err)
	}
	if err := (Roo{}).Send(context.Background(), root, "", "hello"); err != nil {
		t.Fatal(err)
	}
	stream, err := (Roo{}).SendStream(context.Background(), root, "task-1", "streamed")
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := stream.ReadLine(); err == io.EOF {
			break
		} else if err != nil {
			t.Fatal(err)
		}
	}
	stream.Close()

	data, _ := os.ReadFile(logFile)
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	want := []string{
		"--print --session-id task-1 --stdin-prompt-stream --output-format stream-json",
		"--print --stdin-prompt-stream --output-format stream-json",
		"--print --session-id task-1 --stdin-prompt-stream --output-format stream-json",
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
