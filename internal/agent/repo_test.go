package agent

import (
	"os"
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
