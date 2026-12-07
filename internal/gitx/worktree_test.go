package gitx

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func addWorktree(t *testing.T, repo, path, branch string) {
	t.Helper()
	cmd := exec.Command("git", "worktree", "add", "-q", "-b", branch, path)
	cmd.Dir = repo
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git worktree add: %v: %s", err, out)
	}
}

func TestWorktreesAndCommonRoot(t *testing.T) {
	mainRoot := initRepo(t)
	linked := filepath.Join(t.TempDir(), "linked")
	addWorktree(t, mainRoot, linked, "review-branch")

	worktrees, err := Worktrees(mainRoot)
	if err != nil {
		t.Fatal(err)
	}
	if len(worktrees) != 2 {
		t.Fatalf("got %d worktrees, want 2: %+v", len(worktrees), worktrees)
	}
	if filepath.Clean(worktrees[0].Path) != filepath.Clean(mainRoot) || !worktrees[0].Main {
		t.Errorf("main worktree = %+v", worktrees[0])
	}
	if filepath.Clean(worktrees[1].Path) != filepath.Clean(linked) || worktrees[1].Branch != "review-branch" {
		t.Errorf("linked worktree = %+v", worktrees[1])
	}

	fromLinked, err := CommonRoot(linked)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Clean(fromLinked) != filepath.Clean(mainRoot) {
		t.Errorf("common root from linked worktree = %q, want %q", fromLinked, mainRoot)
	}
	if err := os.WriteFile(filepath.Join(linked, "new.txt"), []byte("x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestWorktreesSingleRepo(t *testing.T) {
	root := initRepo(t)
	worktrees, err := Worktrees(root)
	if err != nil || len(worktrees) != 1 || !worktrees[0].Main {
		t.Fatalf("got %+v, %v", worktrees, err)
	}
}
