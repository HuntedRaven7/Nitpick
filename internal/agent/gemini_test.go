package agent

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func geminiTestHash(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func TestGeminiSessionsIn(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	base := t.TempDir()
	hash := geminiTestHash(root)
	other := geminiTestHash("/some/other/repo")

	writeSession(t, filepath.Join(base, hash, "chats", "session-a.jsonl"),
		`{"sessionId":"aaaabbbb","projectHash":"`+hash+`","startTime":"2026-01-02T10:00:00Z","lastUpdated":"2026-01-02T10:05:00Z","summary":"Fix the parser"}`+"\n"+
			`{"type":"user","timestamp":"2026-01-02T10:01:00Z","content":[{"text":"explain this change"}]}`+"\n"+
			`{"$set":{"sessionId":"cccddddd","lastUpdated":"2026-01-02T11:00:00Z"}}`+"\n")
	writeSession(t, filepath.Join(base, hash, "chats", "legacy.json"),
		`{"sessionId":"legacy-1","projectHash":"`+hash+`","startTime":"2026-01-01T00:00:00Z","messages":[{"role":"user","content":"legacy prompt"}]}`)
	writeSession(t, filepath.Join(base, other, "chats", "session-b.jsonl"),
		`{"sessionId":"other-1","projectHash":"`+other+`","startTime":"2026-01-03T00:00:00Z"}`+"\n")
	writeSession(t, filepath.Join(base, hash, "chats", "wrong-repo.jsonl"),
		`{"sessionId":"wrong-1","projectHash":"`+other+`","startTime":"2026-01-03T00:00:00Z"}`+"\n")
	writeSession(t, filepath.Join(base, hash, "chats", "sub", "child.jsonl"),
		`{"sessionId":"child-1","projectHash":"`+hash+`","startTime":"2026-01-03T00:00:00Z"}`+"\n")
	writeSession(t, filepath.Join(base, hash, "chats", "agent.jsonl"),
		`{"sessionId":"sub-1","projectHash":"`+hash+`","kind":"subagent","startTime":"2026-01-03T00:00:00Z"}`+"\n")

	sessions, err := geminiSessionsIn(base, root)
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 2 {
		t.Fatalf("got %d sessions: %+v", len(sessions), sessions)
	}
	byID := make(map[string]Session)
	for _, s := range sessions {
		byID[s.ID] = s
	}
	modern, ok := byID["cccddddd"]
	if !ok {
		t.Fatalf("missing session with updated id: %+v", byID)
	}
	if modern.Title != "Fix the parser" || modern.Directory != root {
		t.Errorf("modern session = %+v", modern)
	}
	if want := "2026-01-02T11:00:00Z"; !modern.UpdatedAt.Equal(mustTime(t, want)) {
		t.Errorf("updated = %v, want %v", modern.UpdatedAt, want)
	}
	legacy, ok := byID["legacy-1"]
	if !ok {
		t.Fatalf("missing legacy session: %+v", byID)
	}
	if legacy.Title != "legacy prompt" {
		t.Errorf("legacy title = %q", legacy.Title)
	}
}

func mustTime(t *testing.T, value string) (out time.Time) {
	t.Helper()
	out, err := time.Parse(time.RFC3339, value)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestGeminiMissingSessionDirIsEmpty(t *testing.T) {
	sessions, err := geminiSessionsIn(filepath.Join(t.TempDir(), "absent"), t.TempDir())
	if err != nil || len(sessions) != 0 {
		t.Fatalf("got %v, %v", sessions, err)
	}
}

func TestGeminiRegisteredAndDetected(t *testing.T) {
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "gemini"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	h, ok := ByID("gemini")
	if !ok || h.ID() != "gemini" {
		t.Fatalf("ByID(gemini) = %v, %v", h, ok)
	}
	if !h.Detect() {
		t.Fatal("gemini should be detected from PATH")
	}
	found := false
	for _, d := range Detected() {
		if d.ID() == "gemini" {
			found = true
		}
	}
	if !found {
		t.Fatal("gemini missing from Detected()")
	}
}

func TestGeminiSessionsDirOverride(t *testing.T) {
	t.Setenv("GEMINI_CLI_HOME", filepath.Join(t.TempDir(), "cli-home"))
	want := filepath.Join(os.Getenv("GEMINI_CLI_HOME"), "tmp")
	if got := geminiSessionsDir(); got != want {
		t.Errorf("geminiSessionsDir = %q, want %q", got, want)
	}
	t.Setenv("NITPICK_GEMINI_SESSIONS_DIR", "/custom/sessions")
	if got := geminiSessionsDir(); got != "/custom/sessions" {
		t.Errorf("override = %q", got)
	}
}

func TestGeminiSendCommands(t *testing.T) {
	bin := t.TempDir()
	logFile := filepath.Join(bin, "args.log")
	script := "#!/bin/sh\nprintf '%s\\n' \"$*\" >> " + logFile + "\n"
	if err := os.WriteFile(filepath.Join(bin, "gemini"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	root := t.TempDir()

	if err := (Gemini{}).Send(context.Background(), root, "abc-123", "explain this"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(logFile)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := strings.TrimSpace(string(data)), "-p --approval-mode auto_edit --resume abc-123 explain this"; got != want {
		t.Errorf("args = %q, want %q", got, want)
	}
	if err := (Gemini{}).Send(context.Background(), root, "", "hello"); err != nil {
		t.Fatal(err)
	}
	data, _ = os.ReadFile(logFile)
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 2 || strings.Contains(lines[1], "--resume") {
		t.Errorf("new session should omit --resume: %q", data)
	}
}
