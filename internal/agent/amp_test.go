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

func TestAmpRegistered(t *testing.T) {
	found := false
	for _, h := range All {
		if h.ID() == "amp" {
			found = true
			if h.Name() != "Amp" {
				t.Fatalf("registered harness = %q, %q", h.ID(), h.Name())
			}
		}
	}
	if !found {
		t.Fatal("amp is not registered in agent.All")
	}
}

func TestAmpSessionsIn(t *testing.T) {
	root := t.TempDir()
	other := t.TempDir()
	base := t.TempDir()
	writeSession(t, filepath.Join(base, "matching.json"), `{"id":"amp-1","title":"Fix parser","created":"2026-01-02T03:04:05Z","env":{"initial":{"trees":[{"uri":"file://`+root+`"}]}}}`+"\n")
	writeSession(t, filepath.Join(base, "subdir.json"), `{"id":"amp-2","created":"2026-01-03T03:04:05Z","env":{"initial":{"trees":[{"uri":"file://`+filepath.Join(root, "sub")+`"}]}}}`+"\n")
	writeSession(t, filepath.Join(base, "elsewhere.json"), `{"id":"amp-3","title":"Other repo","created":"2026-01-04T03:04:05Z","env":{"initial":{"trees":[{"uri":"file://`+other+`/"}]}}}`+"\n")
	writeSession(t, filepath.Join(base, "no-tree.json"), `{"id":"amp-4","title":"No project"}`+"\n")

	sessions, err := ampSessionsIn(base, root)
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 2 {
		t.Fatalf("got %d sessions: %+v", len(sessions), sessions)
	}
	if sessions[0].ID != "amp-2" || sessions[0].Title != "Amp thread amp-2" || sessions[0].Directory != filepath.Join(root, "sub") || sessions[0].UpdatedAt.Year() != 2026 {
		t.Errorf("session 0 = %+v", sessions[0])
	}
	if sessions[1].ID != "amp-1" || sessions[1].Title != "Fix parser" || sessions[1].Directory != root || !sessions[1].UpdatedAt.Equal(time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)) {
		t.Errorf("session 1 = %+v", sessions[1])
	}
}

func TestAmpMissingSessionDirIsEmpty(t *testing.T) {
	sessions, err := ampSessionsIn(filepath.Join(t.TempDir(), "absent"), t.TempDir())
	if err != nil || len(sessions) != 0 {
		t.Fatalf("got %v, %v", sessions, err)
	}
}

func TestAmpDetectAndSend(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fixture")
	}
	bin := t.TempDir()
	logFile := filepath.Join(bin, "args.log")
	script := "#!/bin/sh\nprintf '%s\\n' \"$*\" >> " + logFile + "\n"
	if err := os.WriteFile(filepath.Join(bin, "amp"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	if !(Amp{}).Detect() {
		t.Fatal("amp should be detected")
	}

	root := t.TempDir()
	if err := (Amp{}).Send(context.Background(), root, "thr_1", "explain this"); err != nil {
		t.Fatal(err)
	}
	if err := (Amp{}).Send(context.Background(), root, "", "hello"); err != nil {
		t.Fatal(err)
	}
	stream, err := (Amp{}).SendStream(context.Background(), root, "thr_1", "streamed")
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

	data, err := os.ReadFile(logFile)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	want := []string{
		"threads continue thr_1 -x explain this",
		"-x hello",
		"threads continue thr_1 -x streamed",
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
