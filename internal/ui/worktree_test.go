package ui

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/HuntedRaven7/nitpick/internal/gitx"
	"github.com/HuntedRaven7/nitpick/internal/review"
)

func makeRepoWithWorktree(t *testing.T) (string, string) {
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
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("old\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"add", "a.txt"}, {"commit", "-qm", "init"}} {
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
	return root, linked
}

func TestWorktreePicker(t *testing.T) {
	root, linked := makeRepoWithWorktree(t)
	m := New(root, DefaultDraftPath(root), review.Review{}, false, "", "")
	if m.screen != screenWorktree {
		t.Fatalf("screen = %v, want worktree picker", m.screen)
	}
	m = send(m, tea.WindowSizeMsg{Width: 120, Height: 40})
	m = press(m, 'j')
	m = send(m, tea.KeyPressMsg{Code: tea.KeyEnter})
	if filepath.Clean(m.repoRoot) != filepath.Clean(linked) {
		t.Fatalf("repoRoot = %q, want %q", m.repoRoot, linked)
	}
	if m.draftPath != DefaultDraftPath(linked) {
		t.Errorf("draftPath = %q", m.draftPath)
	}
	if m.screen != screenSource {
		t.Errorf("screen = %v, want source picker", m.screen)
	}
}

func TestWorktreePickerWithPresetSource(t *testing.T) {
	root, _ := makeRepoWithWorktree(t)
	m := New(root, DefaultDraftPath(root), review.Review{}, false, gitx.WorkingTree, "")
	m = send(m, tea.WindowSizeMsg{Width: 120, Height: 40})
	m = send(m, tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.screen != screenReview || !m.loading {
		t.Errorf("screen = %v, loading = %v", m.screen, m.loading)
	}
}
