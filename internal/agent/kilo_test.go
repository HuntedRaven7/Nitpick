package agent

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestKiloRegistered(t *testing.T) {
	found := false
	for _, h := range All {
		if h.ID() == "kilo" {
			found = true
			if h.Name() != "Kilo Code" {
				t.Fatalf("registered harness = %q, %q", h.ID(), h.Name())
			}
		}
	}
	if !found {
		t.Fatal("kilo is not registered in agent.All")
	}
}

func TestKiloListSessions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fixture")
	}
	root := t.TempDir()
	other := t.TempDir()
	bin := t.TempDir()
	logFile := filepath.Join(bin, "args.log")
	payload := fmt.Sprintf(`[
	{"id":"kil-1","title":"Fix parser","updated":1767323045000,"directory":%q},
	{"id":"kil-2","updated":1767326645000,"directory":%q},
	{"id":"kil-3","title":"Other repo","updated":1767326645000,"directory":%q}
	]`, root, filepath.Join(root, "sub"), other)
	script := "#!/bin/sh\nprintf '%s\\n' \"$*\" >> " + logFile + "\ncat " + filepath.Join(bin, "sessions.json") + "\n"
	if err := os.WriteFile(filepath.Join(bin, "sessions.json"), []byte(payload), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "kilo"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	if !(Kilo{}).Detect() {
		t.Fatal("kilo should be detected")
	}
	sessions, err := (Kilo{}).ListSessions(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 2 {
		t.Fatalf("got %d sessions: %+v", len(sessions), sessions)
	}
	if sessions[0].ID != "kil-2" || sessions[0].Title != "kil-2" || sessions[0].Directory != filepath.Join(root, "sub") {
		t.Errorf("session 0 = %+v", sessions[0])
	}
	if sessions[1].ID != "kil-1" || sessions[1].Title != "Fix parser" || sessions[1].Directory != root {
		t.Errorf("session 1 = %+v", sessions[1])
	}
	data, _ := os.ReadFile(logFile)
	if got := strings.TrimSpace(string(data)); got != "session list --format json --all" {
		t.Errorf("session list args = %q", got)
	}
}

func TestKiloDetectAndSend(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fixture")
	}
	bin := t.TempDir()
	logFile := filepath.Join(bin, "args.log")
	script := "#!/bin/sh\nprintf '%s\\n' \"$*\" >> " + logFile + "\n"
	if err := os.WriteFile(filepath.Join(bin, "kilo"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	if !(Kilo{}).Detect() {
		t.Fatal("kilo should be detected")
	}

	root := t.TempDir()
	if err := (Kilo{}).Send(context.Background(), root, "ses_42", "explain this"); err != nil {
		t.Fatal(err)
	}
	if err := (Kilo{}).Send(context.Background(), root, "", "hello"); err != nil {
		t.Fatal(err)
	}
	stream, err := (Kilo{}).SendStream(context.Background(), root, "ses_42", "streamed")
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
		"run --session ses_42 explain this",
		"run hello",
		"run --session ses_42 streamed",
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
