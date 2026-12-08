package agent

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestWindsurfRegistered(t *testing.T) {
	found := false
	for _, h := range All {
		if h.ID() == "windsurf" {
			found = true
			if h.Name() != "Windsurf" {
				t.Fatalf("registered harness = %q, %q", h.ID(), h.Name())
			}
		}
	}
	if !found {
		t.Fatal("windsurf is not registered in agent.All")
	}
}

func TestWindsurfSessionsIn(t *testing.T) {
	root := t.TempDir()
	base := t.TempDir()
	writeSession(t, filepath.Join(base, "cascade-1.pb"), "encrypted trajectory")
	writeSession(t, filepath.Join(base, "cascade-2.pb"), "another trajectory")
	writeSession(t, filepath.Join(base, "ignored.json"), "{}")

	sessions, err := windsurfSessionsIn(base, root)
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 2 {
		t.Fatalf("got %d sessions: %+v", len(sessions), sessions)
	}
	byID := make(map[string]Session, len(sessions))
	for _, s := range sessions {
		byID[s.ID] = s
	}
	for _, id := range []string{"cascade-1", "cascade-2"} {
		s, ok := byID[id]
		if !ok || s.Title != "Cascade session "+id || s.Directory != root {
			t.Errorf("session %s = %+v", id, s)
		}
		if s.UpdatedAt.IsZero() {
			t.Errorf("session %s has no timestamp", id)
		}
	}
}

func TestWindsurfMissingSessionDirIsEmpty(t *testing.T) {
	sessions, err := windsurfSessionsIn(filepath.Join(t.TempDir(), "absent"), t.TempDir())
	if err != nil || len(sessions) != 0 {
		t.Fatalf("got %v, %v", sessions, err)
	}
}

func TestWindsurfDetectAndSend(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fixture")
	}
	bin := t.TempDir()
	logFile := filepath.Join(bin, "args.log")
	script := "#!/bin/sh\nprintf '%s\\n' \"$*\" | sed -E 's@[^ ]*nitpick-prompt-[^ ]*@<prompt-file>@g' >> " + logFile + "\n"
	for _, name := range []string{"windsurf", "devin"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	if !(Windsurf{}).Detect() {
		t.Fatal("windsurf should be detected")
	}
	if got := windsurfCommand(); got != "windsurf" {
		t.Fatalf("windsurf command = %q, want windsurf", got)
	}

	root := t.TempDir()
	if err := (Windsurf{}).Send(context.Background(), root, "traj-1", "explain this"); err != nil {
		t.Fatal(err)
	}
	if err := (Windsurf{}).Send(context.Background(), root, "", "hello"); err != nil {
		t.Fatal(err)
	}
	stream, err := (Windsurf{}).SendStream(context.Background(), root, "traj-1", "streamed")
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
		"--print --resume traj-1 --prompt-file <prompt-file>",
		"--print --prompt-file <prompt-file>",
		"--print --resume traj-1 --prompt-file <prompt-file>",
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

func TestWindsurfDevinFallback(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fixture")
	}
	bin := t.TempDir()
	logFile := filepath.Join(bin, "args.log")
	script := "#!/bin/sh\nprintf '%s\\n' \"$*\" | sed -E 's@[^ ]*nitpick-prompt-[^ ]*@<prompt-file>@g' >> " + logFile + "\n"
	if err := os.WriteFile(filepath.Join(bin, "devin"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	if !(Windsurf{}).Detect() {
		t.Fatal("windsurf should be detected through the devin CLI")
	}
	if got := windsurfCommand(); got != "devin" {
		t.Fatalf("windsurf command = %q, want devin", got)
	}
	if err := (Windsurf{}).Send(context.Background(), t.TempDir(), "traj-1", "hello"); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(logFile)
	if got := strings.TrimSpace(string(data)); got != "--print --resume traj-1 --prompt-file <prompt-file>" {
		t.Errorf("devin command = %q", got)
	}
}
