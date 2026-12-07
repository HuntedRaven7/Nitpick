//go:build e2e

package e2e

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func run(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s: %v: %s", strings.Join(args, " "), err, out)
	}
}

func TestDryRunReviewInPTY(t *testing.T) {
	if _, err := exec.LookPath("script"); err != nil {
		t.Skip("script(1) unavailable")
	}
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(t.TempDir(), "nitpick")
	run(t, root, "go", "build", "-o", binary, "./cmd/nitpick")

	repo := t.TempDir()
	run(t, repo, "git", "init", "-q")
	run(t, repo, "git", "config", "user.email", "e2e@example.com")
	run(t, repo, "git", "config", "user.name", "E2E")
	if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("hello\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	run(t, repo, "git", "add", "a.txt")
	run(t, repo, "git", "commit", "-qm", "init")
	if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("hello\nworld\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	logFile := filepath.Join(t.TempDir(), "screen.log")
	keys := "ce2e note\\nsq"
	command := "{ sleep 1; printf '%b' '" + keys + "'; } | script -qec 'cd " + repo + " && " + binary + " --source working-tree --dry-run' " + logFile
	cmd := exec.Command("sh", "-c", command)
	done := make(chan error, 1)
	go func() { done <- cmd.Run() }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(25 * time.Second):
		_ = cmd.Process.Kill()
		t.Fatal("e2e run timed out")
	}

	data, err := os.ReadFile(logFile)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "Dry run") || !strings.Contains(string(data), "a.txt:2") {
		t.Fatalf("screen missing dry-run result:\n%s", data)
	}
	var draft struct {
		Comments []struct{ Body string } `json:"comments"`
	}
	raw, err := os.ReadFile(filepath.Join(repo, ".nitpick", "review.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &draft); err != nil {
		t.Fatal(err)
	}
	if len(draft.Comments) != 1 || draft.Comments[0].Body != "e2e note" {
		t.Fatalf("draft = %+v", draft)
	}
}
