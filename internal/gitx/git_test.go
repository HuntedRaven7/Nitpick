package gitx

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func initRepo(t *testing.T) string {
	t.Helper()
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
	if err := os.WriteFile(filepath.Join(root, "tracked.txt"), []byte("old\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"add", "tracked.txt"}, {"commit", "-qm", "init"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	return root
}

func TestRepoRoot(t *testing.T) {
	root := initRepo(t)
	got, err := RepoRoot(root)
	if err != nil || filepath.Clean(got) != filepath.Clean(root) {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestWorkingTreeIncludesUntracked(t *testing.T) {
	root := initRepo(t)
	if err := os.WriteFile(filepath.Join(root, "tracked.txt"), []byte("new\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "brand-new.txt"), []byte("fresh\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	diff, err := Diff(root, WorkingTree, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"tracked.txt", "brand-new.txt", "+fresh"} {
		if !strings.Contains(diff, want) {
			t.Errorf("diff missing %q:\n%s", want, diff)
		}
	}
}

func TestRefRequiresExistingCommit(t *testing.T) {
	root := initRepo(t)
	if _, err := Diff(root, Ref, "does-not-exist"); err == nil {
		t.Error("expected an error for an unknown ref")
	}
}
