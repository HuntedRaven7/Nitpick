package ui

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	lipgloss "charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/HuntedRaven7/nitpick/internal/diffx"
	"github.com/HuntedRaven7/nitpick/internal/gitx"
	"github.com/HuntedRaven7/nitpick/internal/review"
)

const sideBySideDiff = `diff --git a/a.txt b/a.txt
--- a/a.txt
+++ b/a.txt
@@ -1,3 +1,3 @@
 context before
-old value here
+new value here
 context after
`

func TestPairSideBySideZipsDiffxLines(t *testing.T) {
	lines := diffx.Parse(sideBySideDiff).Files[0].Hunks[0].Lines
	rows := pairSideBySide(lines)
	if len(rows) != 3 {
		t.Fatalf("got %d rows, want 3", len(rows))
	}
	pair := rows[1]
	if pair.oldIdx != 1 || pair.newIdx != 2 {
		t.Fatalf("paired indices = (%d, %d), want (1, 2)", pair.oldIdx, pair.newIdx)
	}
	if pair.oldLine.Content != "old value here" || pair.newLine.Content != "new value here" {
		t.Fatalf("paired content = %q / %q", pair.oldLine.Content, pair.newLine.Content)
	}
	if pair.oldLine.NewNo != 0 || pair.newLine.NewNo != 2 {
		t.Fatalf("paired new numbers = (%d, %d), want (0, 2)", pair.oldLine.NewNo, pair.newLine.NewNo)
	}
	if rows[0].oldIdx != 0 || rows[0].newIdx != 0 || rows[2].oldIdx != 3 || rows[2].newIdx != 3 {
		t.Fatal("context lines must occupy one row with both indices")
	}
}

func TestSideBySideToggleKeepsSelectionNavigationAndMarkers(t *testing.T) {
	m := New(t.TempDir(), "/tmp/review.json", review.Review{}, false, gitx.WorkingTree, "")
	m = send(m, tea.WindowSizeMsg{Width: 120, Height: 40})
	m = send(m, diffLoadedMsg{diff: diffx.Parse(sideBySideDiff)})

	lines := m.currentLines()
	if len(lines) != 4 {
		t.Fatalf("got %d lines, want 4", len(lines))
	}
	const selected = 2
	m.lineIdx = selected
	lineNo := lines[selected].NewNo
	m.review.Add(review.NewComment("a.txt", lineNo, "nit"))
	m.refreshView()

	marker := ansi.Strip(threadMarker(m.review.At("a.txt", lineNo)))
	if marker == "" {
		t.Fatal("expected a comment marker")
	}
	lineMode := m.vp.GetContent()

	m = press(m, 'S')
	if !m.sideBySide {
		t.Fatal("S did not enable side-by-side view")
	}
	if m.lineIdx != selected || m.currentLines()[m.lineIdx].NewNo != lineNo {
		t.Fatal("toggling view moved the selection or its anchor")
	}
	pairMode := m.vp.GetContent()
	if pairMode == lineMode {
		t.Fatal("side-by-side view did not change the rendering")
	}
	var paired bool
	for _, row := range strings.Split(ansi.Strip(pairMode), "\n") {
		if strings.Contains(row, "old value here") && strings.Contains(row, "new value here") {
			paired = true
		}
	}
	if !paired {
		t.Fatalf("old and new lines are not on one row:\n%s", ansi.Strip(pairMode))
	}
	if !strings.Contains(ansi.Strip(pairMode), marker) {
		t.Fatalf("comment marker lost in side-by-side view:\n%s", ansi.Strip(pairMode))
	}
	if !strings.Contains(ansi.Strip(m.View().Content), "SIDE BY SIDE") {
		t.Fatal("header does not show side-by-side mode")
	}
	if m.diffRowForLine[selected] < 0 {
		t.Fatal("selected line has no rendered row")
	}

	// Navigation and comment actions still use the same diffx line index.
	m = press(m, 'j')
	if m.lineIdx != selected+1 {
		t.Fatalf("down moved to %d, want %d", m.lineIdx, selected+1)
	}
	m = press(m, 'k')
	if m.lineIdx != selected {
		t.Fatalf("up moved to %d, want %d", m.lineIdx, selected)
	}
	m.openEditor(true)
	if m.editFile != "a.txt" || m.editLine != lineNo {
		t.Fatalf("comment anchored to %s:%d, want a.txt:%d", m.editFile, m.editLine, lineNo)
	}
	m = send(m, tea.KeyPressMsg{Code: tea.KeyEscape})
	m.refreshView()

	m = press(m, 'S')
	if m.sideBySide {
		t.Fatal("S did not disable side-by-side view")
	}
	if m.vp.GetContent() != lineMode {
		t.Fatal("toggling back did not restore the unified view")
	}
}

func TestSideBySideFitsCenterPaneAfterFitHeight(t *testing.T) {
	oldLine := "old " + strings.Repeat("a", 26)
	newLine := "new " + strings.Repeat("b", 26)
	diff := fmt.Sprintf("diff --git a/a.txt b/a.txt\n--- a/a.txt\n+++ b/a.txt\n@@ -1 +1 @@\n-%s\n+%s\n", oldLine, newLine)
	m := New(t.TempDir(), filepath.Join(t.TempDir(), "review.json"), review.Review{}, false, gitx.WorkingTree, "")
	m = send(m, tea.WindowSizeMsg{Width: 160, Height: 30})
	m = send(m, diffLoadedMsg{diff: diffx.Parse(diff)})
	m.sideBySide = true
	m.refreshView()

	_, center, _, _ := m.paneWidths()
	fitted := fitHeight(m.vp.GetContent(), m.innerHeight(), center)
	for _, line := range strings.Split(fitted, "\n") {
		if w := lipgloss.Width(ansi.Strip(line)); w != center {
			t.Fatalf("fitted line width = %d, want pane width %d: %q", w, center, line)
		}
	}
	for _, want := range []string{oldLine, newLine} {
		if !strings.Contains(ansi.Strip(fitted), want) {
			t.Errorf("fitted pane lost %q:\n%s", want, ansi.Strip(fitted))
		}
	}
}

func TestSideBySideFitsCenterPaneAt80Columns(t *testing.T) {
	oldLine := "OLD-01 " + strings.Repeat("a", 20)
	newLine := "NEW-01 " + strings.Repeat("b", 20)
	diff := fmt.Sprintf("diff --git a/a.txt b/a.txt\n--- a/a.txt\n+++ b/a.txt\n@@ -1 +1 @@\n-%s\n+%s\n", oldLine, newLine)
	m := New(t.TempDir(), filepath.Join(t.TempDir(), "review.json"), review.Review{}, false, gitx.WorkingTree, "")
	m = send(m, tea.WindowSizeMsg{Width: 80, Height: 30})
	m = send(m, diffLoadedMsg{diff: diffx.Parse(diff)})
	m.sideBySide = true
	m.refreshView()

	_, center, _, _ := m.paneWidths()
	if center != 38 {
		t.Fatalf("center pane width = %d, want 38", center)
	}
	fitted := fitHeight(m.vp.GetContent(), m.innerHeight(), center)
	for _, line := range strings.Split(fitted, "\n") {
		if w := lipgloss.Width(ansi.Strip(line)); w != center {
			t.Fatalf("fitted line width = %d, want pane width %d: %q", w, center, line)
		}
	}
	for _, line := range strings.Split(ansi.Strip(fitted), "\n") {
		if strings.Contains(line, "OLD-01") && strings.Contains(line, "NEW-01") {
			return
		}
	}
	t.Fatalf("fitted pane lost an old or new half:\n%s", ansi.Strip(fitted))
}
