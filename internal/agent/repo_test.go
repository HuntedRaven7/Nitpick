package agent

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestSameRepoIncludesSubdirectories(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "internal", "ui")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if !sameRepo(sub, root) {
		t.Errorf("subdirectory %s was not matched to root %s", sub, root)
	}
	if !sameRepo(root, root) {
		t.Error("root did not match itself")
	}
	if sameRepo(t.TempDir(), root) {
		t.Error("unrelated directory matched the repo")
	}
}

func TestSameRepoResolvesSymlinks(t *testing.T) {
	root := t.TempDir()
	link := filepath.Join(t.TempDir(), "repo-link")
	if err := os.Symlink(root, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if !sameRepo(link, root) {
		t.Errorf("symlink %s was not matched to root %s", link, root)
	}
}

func TestRepoMatcherSpansWorktrees(t *testing.T) {
	root := t.TempDir()
	for _, args := range [][]string{
		{"init", "-q"},
		{"config", "user.email", "t@e.com"},
		{"config", "user.name", "T"},
	} {
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "seed.txt"), []byte("x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"add", "seed.txt"}, {"commit", "-qm", "init"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	linked := filepath.Join(t.TempDir(), "linked")
	cmd := exec.Command("git", "worktree", "add", "-q", "-b", "review", linked)
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git worktree add: %v: %s", err, out)
	}

	fromMain := repoMatcher(root)
	for _, dir := range []string{linked, filepath.Join(linked, "internal")} {
		if !fromMain(dir) {
			t.Errorf("session dir %s not matched from main worktree", dir)
		}
	}
	fromLinked := repoMatcher(linked)
	if !fromLinked(root) {
		t.Error("session dir in main worktree not matched from linked worktree")
	}
	if fromMain(t.TempDir()) {
		t.Error("unrelated directory matched the project")
	}
}
