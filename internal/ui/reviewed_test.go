package ui

import (
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/HuntedRaven7/nitpick/internal/diffx"
	"github.com/HuntedRaven7/nitpick/internal/gitx"
	"github.com/HuntedRaven7/nitpick/internal/review"
)

func reviewMarkModel(t *testing.T) (*model, string) {
	t.Helper()
	root := t.TempDir()
	path := filepath.Join(root, "review.json")
	m := New(root, path, review.Review{}, false, gitx.WorkingTree, "")
	m = send(m, tea.WindowSizeMsg{Width: 120, Height: 40})
	m = send(m, diffLoadedMsg{diff: diffx.Parse(fileFilterDiff)})
	return m, path
}

func TestReviewedMarkTogglesAndPersists(t *testing.T) {
	m, path := reviewMarkModel(t)
	marked := "internal/ui/view.go"

	// A resolved thread is unrelated to the new mark.
	resolved := review.NewComment(marked, 1, "old note")
	resolved.Resolved = true
	m.review.Add(resolved)

	m = press(m, 'm')
	if !m.reviewed[marked] {
		t.Fatal("m did not mark the current file")
	}
	if len(review.Unresolved(m.review)) != 0 || !m.review.Comments[0].Resolved {
		t.Fatal("reviewed mark changed comment resolution")
	}
	if view := ansi.Strip(m.filesView()); !strings.Contains(view, "R ✓ "+marked) {
		t.Errorf("sidebar lacks reviewed marker alongside resolved thread: %q", view)
	}
	if header := ansi.Strip(m.headerView()); !strings.Contains(header, "1/3 reviewed") {
		t.Errorf("progress lacks reviewed count: %q", header)
	}

	marks := loadReviewed(path)
	if !marks[marked] {
		t.Fatalf("draft has no reviewed mark: %v", marks)
	}
	loaded, err := review.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.Comments) != 1 || !loaded.Comments[0].Resolved {
		t.Fatalf("draft comments changed: %+v", loaded.Comments)
	}

	// A fresh UI reading the same draft keeps the mark.
	reopened := New(filepath.Dir(path), path, loaded, false, gitx.WorkingTree, "")
	if !reopened.reviewed[marked] {
		t.Fatal("reviewed mark did not survive reload")
	}
	reopened = send(reopened, diffLoadedMsg{diff: diffx.Parse(fileFilterDiff)})
	reopened = press(reopened, 'm')
	if reopened.reviewed[marked] {
		t.Fatal("m did not unmark the file")
	}
	if marks := loadReviewed(path); marks[marked] {
		t.Fatalf("unmark did not persist: %v", marks)
	}
}

func TestReviewedMarkSurvivesDraftReloadWithoutComments(t *testing.T) {
	m, path := reviewMarkModel(t)
	m = press(m, 'm')

	// Replacing the review in memory (as draft switching does) must not drop
	// the persisted mark.
	m.review = review.Review{}
	m.reviewed = loadReviewed(path)
	if !m.reviewed["internal/ui/view.go"] {
		t.Fatal("reviewed mark lost on reload")
	}
}
