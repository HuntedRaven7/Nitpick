package agent

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestResolveBinaryFromHomebrewPrefix(t *testing.T) {
	prefix := t.TempDir()
	binDir := filepath.Join(prefix, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(binDir, "brew-agent")
	if err := os.WriteFile(path, []byte("#!/bin/sh\necho ok\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOMEBREW_PREFIX", prefix)
	t.Setenv("PATH", "")

	if got := resolveBinary("brew-agent"); got != path {
		t.Fatalf("resolveBinary = %q, want %q", got, path)
	}
	if !onPath("brew-agent") {
		t.Error("brew binary was not detected")
	}
	out, err := runHarness(context.Background(), t.TempDir(), "brew-agent")
	if err != nil || out != "ok\n" {
		t.Errorf("runHarness = %q, %v", out, err)
	}
}

func TestResolveBinaryMissing(t *testing.T) {
	t.Setenv("HOMEBREW_PREFIX", t.TempDir())
	t.Setenv("PATH", "")
	if got := resolveBinary("definitely-not-an-agent"); got != "" {
		t.Errorf("resolveBinary = %q, want empty", got)
	}
}
