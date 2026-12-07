package ui

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/HuntedRaven7/nitpick/internal/gitx"
	"github.com/HuntedRaven7/nitpick/internal/review"
)

func actionRepo(t *testing.T) (string, *model) {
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
	writeActionFile(t, root, "tracked.txt", "old\n")
	gitAction(t, root, "add", "tracked.txt")
	gitAction(t, root, "commit", "-qm", "init")

	m := New(root, filepath.Join(root, "review.json"), review.Review{}, true, gitx.WorkingTree, "")
	m.width, m.height = 120, 40
	return root, m
}

func gitAction(t *testing.T, root string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func writeActionFile(t *testing.T, root, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func loadActionDiff(t *testing.T, m *model) {
	t.Helper()
	loaded := loadDiffCmd(m.repoRoot, m.source, m.refBuf)()
	if msg, ok := loaded.(diffLoadedMsg); !ok || msg.err != nil {
		t.Fatalf("load diff = %+v", loaded)
	}
	m.Update(loaded)
}

func runAction(t *testing.T, m *model, index int) {
	t.Helper()
	m = press(m, 'a')
	if m.screen != screenFileAction {
		t.Fatalf("screen = %v, want file action menu", m.screen)
	}
	m.actionList.Select(index)
	_, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("action produced no command")
	}
	done := cmd()
	msg, ok := done.(fileActionDoneMsg)
	if !ok || msg.err != nil {
		t.Fatalf("action result = %+v", done)
	}
	_, reload := m.Update(done)
	if reload == nil {
		t.Fatal("action did not refresh the diff")
	}
	m.Update(reload())
	if m.screen != screenReview {
		t.Fatalf("screen after refresh = %v, want review", m.screen)
	}
}

func TestDiscardRequiresConfirmation(t *testing.T) {
	root, m := actionRepo(t)
	writeActionFile(t, root, "tracked.txt", "old\nchanged\n")
	loadActionDiff(t, m)

	m = press(m, 'a')
	if m.screen != screenFileAction {
		t.Fatalf("screen = %v, want file action menu", m.screen)
	}
	m.actionList.Select(2)
	_, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if cmd != nil {
		t.Fatal("discard ran without confirmation")
	}
	if m.screen != screenConfirmDiscard {
		t.Fatalf("screen = %v, want discard confirmation", m.screen)
	}
	if got := m.View().Content; !strings.Contains(got, "Discard changes to tracked.txt?") {
		t.Fatalf("confirmation view = %q", got)
	}
	if got := gitAction(t, root, "diff", "--name-only"); got != "tracked.txt" {
		t.Fatalf("file changed before confirmation: %q", got)
	}

	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.screen != screenReview {
		t.Fatalf("enter did not cancel: screen = %v", m.screen)
	}

	m = press(m, 'a')
	m.actionList.Select(2)
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.screen != screenConfirmDiscard {
		t.Fatalf("screen = %v, want discard confirmation", m.screen)
	}
	_, cmd = m.Update(tea.KeyPressMsg{Code: 'y'})
	done := cmd()
	msg, ok := done.(fileActionDoneMsg)
	if !ok || msg.err != nil {
		t.Fatalf("discard result = %+v", done)
	}
	_, reload := m.Update(done)
	m.Update(reload())

	data, err := os.ReadFile(filepath.Join(root, "tracked.txt"))
	if err != nil || string(data) != "old\n" {
		t.Fatalf("content after discard = %q (%v), want old", data, err)
	}
	if got := gitAction(t, root, "status", "--porcelain"); got != "" {
		t.Fatalf("status after discard = %q, want clean", got)
	}
}

func TestStageAndUnstageFromMenu(t *testing.T) {
	root, m := actionRepo(t)
	writeActionFile(t, root, "new.txt", "fresh\n")
	loadActionDiff(t, m)

	runAction(t, m, 0)
	if got := gitAction(t, root, "diff", "--cached", "--name-only"); got != "new.txt" {
		t.Fatalf("staged = %q, want new.txt", got)
	}

	runAction(t, m, 1)
	if got := gitAction(t, root, "diff", "--cached", "--name-only"); got != "" {
		t.Fatalf("staged after unstage = %q, want empty", got)
	}
	if got := gitAction(t, root, "status", "--porcelain"); got != "?? new.txt" {
		t.Fatalf("status after unstage = %q, want untracked new.txt", got)
	}
}

func TestActionKeyWithNoFiles(t *testing.T) {
	_, m := actionRepo(t)
	loadActionDiff(t, m)
	m = press(m, 'a')
	if m.screen != screenReview {
		t.Fatalf("screen = %v, want review", m.screen)
	}
	if m.status != "no file selected" {
		t.Fatalf("status = %q, want no file selected", m.status)
	}
}
