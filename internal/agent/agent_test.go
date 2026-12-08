package agent

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func writeSession(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestClaudeSessionsIn(t *testing.T) {
	root := t.TempDir()
	base := t.TempDir()
	writeSession(t, filepath.Join(base, "-repo", "abc-123.jsonl"), `{"type":"summary","summary":"Fix the parser"}
{"type":"user","message":{"role":"user","content":[{"type":"text","text":"please fix the parser"}]},"cwd":"`+root+`","timestamp":"2026-01-02T03:04:05Z"}
`+`{"type":"assistant","message":{"role":"assistant"},"timestamp":"2026-01-02T03:05:05Z"}`+"\n")

	sessions, err := claudeSessionsIn(base, root)
	if err != nil || len(sessions) != 1 {
		t.Fatalf("got %v, %v", sessions, err)
	}
	if sessions[0].ID != "abc-123" || sessions[0].Title != "Fix the parser" {
		t.Errorf("session = %+v", sessions[0])
	}
}

func TestCodexSessionsIn(t *testing.T) {
	root := t.TempDir()
	base := t.TempDir()
	writeSession(t, filepath.Join(base, "2026", "01", "02", "rollout-x.jsonl"), `{"type":"session_meta","payload":{"id":"codex-9","cwd":"`+root+`","timestamp":"2026-01-02T03:04:05Z"}}
{"type":"event_msg","payload":{"type":"user_message","message":"explain this change"}}
`)

	sessions, err := codexSessionsIn(base, root)
	if err != nil || len(sessions) != 1 {
		t.Fatalf("got %v, %v", sessions, err)
	}
	if sessions[0].ID != "codex-9" || sessions[0].Title != "explain this change" {
		t.Errorf("session = %+v", sessions[0])
	}
}
func TestSessionTitlesStripTerminalControls(t *testing.T) {
	root := t.TempDir()
	claudeBase := t.TempDir()
	writeSession(t, filepath.Join(claudeBase, "-repo", "ctrl.jsonl"), `{"type":"summary","summary":"Fix \u001b]52;c;cGF5bG9hZA==\u0007the \u00e9\ue0b0 parser"}
{"type":"user","message":{"role":"user","content":[{"type":"text","text":"irrelevant"}]},"cwd":"`+root+`"}`+"\n")
	claudeSessions, err := claudeSessionsIn(claudeBase, root)
	if err != nil || len(claudeSessions) != 1 {
		t.Fatalf("claude sessions = %v, %v", claudeSessions, err)
	}
	if want := "Fix ]52;c;cGF5bG9hZA==the \u00e9\ue0b0 parser"; claudeSessions[0].Title != want {
		t.Errorf("claude title = %q, want %q", claudeSessions[0].Title, want)
	}

	codexBase := t.TempDir()
	writeSession(t, filepath.Join(codexBase, "2026", "rollout.jsonl"), `{"type":"session_meta","payload":{"id":"codex-ctrl","cwd":"`+root+`","timestamp":"2026-01-02T03:04:05Z"}}
{"type":"event_msg","payload":{"type":"user_message","message":"Fix \u001b]52;c;cGF5bG9hZA==\u0007the \u009fparser \u00e9\ue0b0"}}
`)
	codexSessions, err := codexSessionsIn(codexBase, root)
	if err != nil || len(codexSessions) != 1 {
		t.Fatalf("codex sessions = %v, %v", codexSessions, err)
	}
	if want := "Fix ]52;c;cGF5bG9hZA==the parser \u00e9\ue0b0"; codexSessions[0].Title != want {
		t.Errorf("codex title = %q, want %q", codexSessions[0].Title, want)
	}
}

func TestPiSessionsIn(t *testing.T) {
	root := t.TempDir()
	base := t.TempDir()
	writeSession(t, filepath.Join(base, "--repo--", "20260102_123456_pi-1.jsonl"), `{"type":"session","version":3,"id":"pi-1","cwd":"`+root+`","timestamp":"2026-01-02T03:04:05Z"}
{"type":"message","message":{"role":"user","content":[{"type":"text","text":"why this loop?"}]},"timestamp":"2026-01-02T03:04:06Z"}
`)

	sessions, err := piSessionsIn(base, root)
	if err != nil || len(sessions) != 1 {
		t.Fatalf("got %v, %v", sessions, err)
	}
	if sessions[0].ID != "pi-1" || sessions[0].Title != "why this loop?" {
		t.Errorf("session = %+v", sessions[0])
	}
}

func TestContinueSessionsIn(t *testing.T) {
	root := t.TempDir()
	base := t.TempDir()
	writeSession(t, filepath.Join(base, "sessions.json"), `[{"sessionId":"cn-1","title":"Fix the parser","dateCreated":"2026-01-02T03:04:05Z","workspaceDirectory":"`+root+`"},{"sessionId":"cn-2","title":"Other repo","dateCreated":"2026-01-02T03:04:05Z","workspaceDirectory":"`+t.TempDir()+`"}]`)
	writeSession(t, filepath.Join(base, "cn-1.json"), `{"sessionId":"cn-1","title":"Fix the parser","workspaceDirectory":"`+root+`","history":[{"message":{"role":"user","content":[{"type":"text","text":"please fix the parser"}]}}]}`)
	writeSession(t, filepath.Join(base, "cn-2.json"), `{"sessionId":"cn-2","title":"Other repo","workspaceDirectory":"`+t.TempDir()+`","history":[]}`)
	writeSession(t, filepath.Join(base, "cn-3.json"), `{"workspaceDirectory":"`+root+`","history":[{"message":{"role":"user","content":"why this loop?"}}]}`)

	sessions, err := continueSessionsIn(base, root)
	if err != nil || len(sessions) != 2 {
		t.Fatalf("got %v, %v", sessions, err)
	}
	byID := map[string]Session{}
	for _, session := range sessions {
		byID[session.ID] = session
	}
	first := byID["cn-1"]
	if first.ID != "cn-1" || first.Title != "Fix the parser" || first.Directory != root || first.UpdatedAt.Year() != 2026 {
		t.Errorf("session = %+v", first)
	}
	fallback := byID["cn-3"]
	if fallback.ID != "cn-3" || fallback.Title != "why this loop?" || fallback.UpdatedAt.IsZero() {
		t.Errorf("session = %+v", fallback)
	}
}

func TestContinueListSessionsUsesGlobalDir(t *testing.T) {
	global := t.TempDir()
	t.Setenv("CONTINUE_GLOBAL_DIR", global)
	root := t.TempDir()
	base := filepath.Join(global, "sessions")
	writeSession(t, filepath.Join(base, "cn-4.json"), `{"sessionId":"cn-4","title":"From global dir","workspaceDirectory":"`+root+`","history":[]}`)

	h, ok := ByID("continue")
	if !ok {
		t.Fatal("continue is not registered in agent.All")
	}
	sessions, err := h.ListSessions(root)
	if err != nil || len(sessions) != 1 || sessions[0].ID != "cn-4" {
		t.Fatalf("got %v, %v", sessions, err)
	}
}

func TestMissingSessionDirIsEmpty(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "nope")
	for _, check := range []func(string, string) ([]Session, error){
		claudeSessionsIn, codexSessionsIn, piSessionsIn, copilotSessionsIn,
		claudeSessionsIn, codexSessionsIn, piSessionsIn, continueSessionsIn,
		claudeSessionsIn, codexSessionsIn, piSessionsIn, cursorSessionsIn,
	} {
		sessions, err := check(missing, t.TempDir())
		if err != nil || len(sessions) != 0 {
			t.Errorf("got %v, %v", sessions, err)
		}
	}
}

func TestOpencodeListSessions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fixture")
	}
	bin := t.TempDir()
	script := "#!/bin/sh\nprintf '[{\"id\":\"ses_1\",\"title\":\"Fix parser\",\"updated\":1700000000000,\"directory\":\"%s\"}]\\n' \"$PWD\"\n"
	if err := os.WriteFile(filepath.Join(bin, "opencode"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	root := t.TempDir()

	if !(Opencode{}).Detect() {
		t.Fatal("opencode should be detected")
	}
	sessions, err := (Opencode{}).ListSessions(root)
	if err != nil || len(sessions) != 1 {
		t.Fatalf("got %v, %v", sessions, err)
	}
	if sessions[0].ID != "ses_1" || sessions[0].Title != "Fix parser" {
		t.Errorf("session = %+v", sessions[0])
	}
}

func TestClineListSessions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fixture")
	}
	root := t.TempDir()
	other := t.TempDir()
	bin := t.TempDir()
	payload := fmt.Sprintf(`[
{"sessionId":"cline-1","cwd":%q,"workspaceRoot":%q,"prompt":"fix the parser","updatedAt":"2026-01-02T03:04:05Z","metadata":{"title":"Fix parser"}},
{"sessionId":"cline-2","cwd":%q,"workspaceRoot":%q,"prompt":"explain this","updatedAt":"2026-01-03T03:04:05Z","title":"Inferred title"},
{"sessionId":"cline-3","cwd":%q,"workspaceRoot":%q,"prompt":"a long prompt to fall back on","updatedAt":"2026-01-01T03:04:05Z"},
{"sessionId":"cline-other","cwd":%q,"workspaceRoot":%q,"prompt":"not this repo","updatedAt":"2026-01-04T03:04:05Z"}
]`, root, root, filepath.Join(root, "sub"), root, root, root, other, other)
	if err := os.WriteFile(filepath.Join(bin, "history.json"), []byte(payload), 0o600); err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\ncat " + filepath.Join(bin, "history.json") + "\n"
	if err := os.WriteFile(filepath.Join(bin, "cline"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	if !(Cline{}).Detect() {
		t.Fatal("cline should be detected")
	}
	sessions, err := (Cline{}).ListSessions(root)
	if err != nil {
		t.Fatal(err)
	}
	want := []Session{
		{ID: "cline-2", Title: "Inferred title", Directory: filepath.Join(root, "sub"), UpdatedAt: time.Date(2026, 1, 3, 3, 4, 5, 0, time.UTC)},
		{ID: "cline-1", Title: "Fix parser", Directory: root, UpdatedAt: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)},
		{ID: "cline-3", Title: "a long prompt to fall back on", Directory: root, UpdatedAt: time.Date(2026, 1, 1, 3, 4, 5, 0, time.UTC)},
	}
	if len(sessions) != len(want) {
		t.Fatalf("got %d sessions: %+v", len(sessions), sessions)
	}
	for i := range want {
		if sessions[i] != want[i] {
			t.Errorf("session %d = %+v, want %+v", i, sessions[i], want[i])
		}
	}
}

func TestIconOverride(t *testing.T) {
	t.Setenv("NITPICK_ICON_PI", "<pi>")
	if got := (Pi{}).Icon(); got != "<pi>" {
		t.Errorf("icon = %q", got)
	}
}

func TestConfiguredSendUsesContext(t *testing.T) {
	// No harness binary is invoked here; this just proves Send accepts a
	// cancelled context without panicking at the interface boundary.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var h Harness = Opencode{}
	_ = h.Send(ctx, t.TempDir(), "ses_1", "hello")
}

func TestShortTitle(t *testing.T) {
	if got := shortTitle("a  b\n c", 10); got != "a b c" {
		t.Errorf("shortTitle = %q", got)
	}
	if got := shortTitle(strings.Repeat("x", 20), 5); utf8.RuneCountInString(got) != 5 {
		t.Errorf("shortTitle length = %d", len(got))
	}
}
