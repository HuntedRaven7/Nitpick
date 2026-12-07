package review

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLastUsedRoundTrip(t *testing.T) {
	root := t.TempDir()
	if _, err := LoadLastUsed(root); err != nil {
		t.Fatalf("missing state: %v", err)
	}
	if err := SaveLastUsed(root, "claude", "session-1"); err != nil {
		t.Fatal(err)
	}
	last, err := LoadLastUsed(root)
	if err != nil {
		t.Fatal(err)
	}
	if last.AgentID != "claude" || last.SessionID != "session-1" {
		t.Fatalf("last used = %+v", last)
	}
	if err := SaveLastUsed(root, "opencode", "session-2"); err != nil {
		t.Fatal(err)
	}
	last, err = LoadLastUsed(root)
	if err != nil || last.AgentID != "opencode" || last.SessionID != "session-2" {
		t.Fatalf("last used = %+v, %v", last, err)
	}
}

func TestLastUsedStaysLocal(t *testing.T) {
	root := t.TempDir()
	if err := SaveLastUsed(root, "claude", "session-1"); err != nil {
		t.Fatal(err)
	}
	path := LastUsedPath(root)
	if !strings.Contains(filepath.ToSlash(path), "/.nitpick/") {
		t.Fatalf("state path = %q, want a .nitpick path", path)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("state mode = %v, want 0600", info.Mode().Perm())
	}
}

func TestLoadLastUsedRejectsCorruptState(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Dir(LastUsedPath(root)), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(LastUsedPath(root), []byte("not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadLastUsed(root); err == nil {
		t.Fatal("expected an error for corrupt state")
	}
}
