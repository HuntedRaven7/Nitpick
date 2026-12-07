package ui

import (
	"os"
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/HuntedRaven7/nitpick/internal/diffx"
	"github.com/HuntedRaven7/nitpick/internal/gitx"
	"github.com/HuntedRaven7/nitpick/internal/review"
)

func writeDiffFixtureFile(t *testing.T, root, name string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, name), []byte("one\ntwo\nthree\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestDiffNavigationRepaintsSelection(t *testing.T) {
	m := New(t.TempDir(), "/tmp/review.json", review.Review{}, false, gitx.WorkingTree, "")
	m = send(m, tea.WindowSizeMsg{Width: 120, Height: 40})
	m = send(m, diffLoadedMsg{diff: diffx.Parse(fileViewDiff)})
	m = press(m, 'g')
	before := m.vp.GetContent()

	m = press(m, 'j')
	if m.lineIdx == 0 {
		t.Fatal("j did not move the cursor")
	}
	if m.vp.GetContent() == before {
		t.Error("j moved the cursor but did not repaint the selected line")
	}

	m = press(m, 'g')
	if m.lineIdx != 0 {
		t.Fatalf("g: lineIdx = %d", m.lineIdx)
	}
	if m.vp.GetContent() != before {
		t.Error("g did not restore the first selection")
	}
}

func TestFileViewNavigationRepaintsSelection(t *testing.T) {
	root := t.TempDir()
	writeDiffFixtureFile(t, root, "a.txt")
	m := New(root, "/tmp/review.json", review.Review{}, false, gitx.WorkingTree, "")
	m = send(m, tea.WindowSizeMsg{Width: 120, Height: 40})
	m = send(m, diffLoadedMsg{diff: diffx.Parse(fileViewDiff)})
	m = send(m, tea.KeyPressMsg{Code: tea.KeyEnter})
	before := m.vp.GetContent()

	m = press(m, 'j')
	if m.vp.GetContent() == before {
		t.Error("j did not repaint the selected file line")
	}
}
