package agent

import (
	"os"
	"path/filepath"
	"testing"
)

// withDetectedBins puts only the named harness binaries on PATH so detection
// is deterministic and does not depend on the developer machine.
func withDetectedBins(t *testing.T, names ...string) {
	t.Helper()
	bin := t.TempDir()
	for _, name := range names {
		if err := os.WriteFile(filepath.Join(bin, name), nil, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin)
}

func TestAllSessionsAcrossAgents(t *testing.T) {
	root := t.TempDir()
	withDetectedBins(t, "claude", "codex")
	claudeDir := t.TempDir()
	codexDir := t.TempDir()
	t.Setenv("NITPICK_CLAUDE_PROJECTS_DIR", claudeDir)
	t.Setenv("NITPICK_CODEX_SESSIONS_DIR", codexDir)

	writeSession(t, filepath.Join(claudeDir, "-repo", "claude-1.jsonl"), `{"type":"summary","summary":"Fix parser","cwd":"`+root+`"}
`)
	writeSession(t, filepath.Join(codexDir, "2026", "01", "02", "rollout-1.jsonl"), `{"type":"session_meta","payload":{"id":"codex-9","cwd":"`+root+`","timestamp":"2026-01-02T03:04:05Z"}}
`)

	got := map[string]string{}
	for _, s := range AllSessions(root) {
		got[s.ID] = s.AgentID
	}
	if got["claude-1"] != "claude" {
		t.Errorf("claude-1 agent = %q, want claude (all: %v)", got["claude-1"], got)
	}
	if got["codex-9"] != "codex" {
		t.Errorf("codex-9 agent = %q, want codex (all: %v)", got["codex-9"], got)
	}
}

func TestAllSessionsSkipsUnreadableAgent(t *testing.T) {
	root := t.TempDir()
	withDetectedBins(t, "claude", "codex")
	broken := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(broken, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("NITPICK_CLAUDE_PROJECTS_DIR", broken)
	codexDir := t.TempDir()
	t.Setenv("NITPICK_CODEX_SESSIONS_DIR", codexDir)
	writeSession(t, filepath.Join(codexDir, "2026", "01", "02", "rollout-1.jsonl"), `{"type":"session_meta","payload":{"id":"codex-9","cwd":"`+root+`","timestamp":"2026-01-02T03:04:05Z"}}
`)

	sessions := AllSessions(root)
	if len(sessions) != 1 || sessions[0].ID != "codex-9" || sessions[0].AgentID != "codex" {
		t.Fatalf("sessions = %+v, want just the codex session", sessions)
	}
}
