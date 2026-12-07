package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/HuntedRaven7/nitpick/internal/diffx"
	"github.com/HuntedRaven7/nitpick/internal/gitx"
	"github.com/HuntedRaven7/nitpick/internal/review"
)

const twoFileDiff = `diff --git a/a.txt b/a.txt
--- a/a.txt
+++ b/a.txt
@@ -1,5 +1,6 @@
 one
+two
 three
 four
+five
 six
diff --git a/b.txt b/b.txt
--- a/b.txt
+++ b/b.txt
@@ -1,5 +1,6 @@
 alpha
+beta
 gamma
 delta
+epsilon
 zeta
`

// reviewClick points at the middle of a content row in the given pane, using
// the same geometry the renderer uses for pane borders and padding.
func reviewClick(m *model, pane clickPane, row int) tea.MouseClickMsg {
	side, center, comments, _ := m.paneWidths()
	var x int
	switch pane {
	case clickFiles:
		x = 2 + (side-4)/2
	case clickDiff:
		x = side + 2 + center/2
	case clickComments:
		x = side + center + 6 + (comments-4)/2
	}
	return tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: 2 + row}
}

func mouseModel(t *testing.T, r review.Review) *model {
	t.Helper()
	m := New("/repo", "/tmp/review.json", r, true, gitx.WorkingTree, "")
	m = send(m, tea.WindowSizeMsg{Width: 120, Height: 40})
	m = send(m, diffLoadedMsg{diff: diffx.Parse(twoFileDiff)})
	if len(m.diff.Files) != 2 {
		t.Fatalf("fixture parsed %d files, want 2", len(m.diff.Files))
	}
	return m
}

func TestMouseViewEnablesClicks(t *testing.T) {
	m := mouseModel(t, review.Review{})
	if got := m.View().MouseMode; got != tea.MouseModeCellMotion {
		t.Fatalf("MouseMode = %v, want %v", got, tea.MouseModeCellMotion)
	}
}

func TestClickFileReusesFileUpdate(t *testing.T) {
	m := mouseModel(t, review.Review{})
	byKey := mouseModel(t, review.Review{})

	// Row 0 is the title, row 1 is blank, row 2 is the first file.
	m = send(m, reviewClick(m, clickFiles, 2))
	if m.fileIdx != 0 {
		t.Fatalf("click on first file: fileIdx = %d", m.fileIdx)
	}
	m = send(m, reviewClick(m, clickFiles, 3))
	byKey = press(byKey, 'n')
	if m.fileIdx != byKey.fileIdx || m.status != byKey.status {
		t.Fatalf("click gave (fileIdx=%d, status=%q), key gave (fileIdx=%d, status=%q)",
			m.fileIdx, m.status, byKey.fileIdx, byKey.status)
	}

	// Title, blank and out-of-range rows do nothing.
	before := *m
	m = send(m, reviewClick(m, clickFiles, 0))
	m = send(m, reviewClick(m, clickFiles, 1))
	m = send(m, reviewClick(m, clickFiles, 99))
	if m.fileIdx != before.fileIdx || m.status != before.status {
		t.Fatal("clicking a non-file row changed the selection")
	}
}

func TestClickDiffLineReusesLineUpdate(t *testing.T) {
	m := mouseModel(t, review.Review{})
	byKey := mouseModel(t, review.Review{})
	m = press(m, 'g')
	byKey = press(byKey, 'g')

	// The viewport starts at row 0, so row 3 is the fourth diff line.
	m = send(m, reviewClick(m, clickDiff, 3))
	for i := 0; i < 3; i++ {
		byKey = press(byKey, 'j')
	}
	if m.lineIdx != 3 || m.lineIdx != byKey.lineIdx {
		t.Fatalf("click lineIdx = %d, j j j lineIdx = %d", m.lineIdx, byKey.lineIdx)
	}
	if m.vp.GetContent() != byKey.vp.GetContent() {
		t.Fatal("click did not repaint the same content as j")
	}
}

func TestClickCommentJumpsToItsLine(t *testing.T) {
	r := review.Review{}
	// A multi-line first body takes an extra row, so the second block starts at 6.
	r.Add(review.NewComment("a.txt", 1, "first\ncontinued"))
	r.Add(review.NewComment("a.txt", 3, "second"))
	r.Comments[1].Replies = []review.Reply{{Body: "reply"}}
	m := mouseModel(t, r)

	if got := strings.Count(m.commentsView(), "\n"); got < 10 {
		t.Fatalf("comments view has %d newlines, expected blocks through row 9", got)
	}
	m = send(m, reviewClick(m, clickComments, 7))
	lines := m.currentLines()
	if m.lineIdx >= len(lines) || lines[m.lineIdx].NewNo != 3 {
		t.Fatalf("comment click selected lineIdx %d (NewNo %v), want NewNo 3", m.lineIdx, lineNoAt(lines, m.lineIdx))
	}
}

func TestClickIgnoresOtherButtonsAndScreens(t *testing.T) {
	m := mouseModel(t, review.Review{})
	before := *m
	right := reviewClick(m, clickDiff, 3)
	right.Button = tea.MouseRight
	m = send(m, right)
	if m.lineIdx != before.lineIdx {
		t.Fatal("right click changed the selection")
	}

	m.screen = screenSession
	m = send(m, reviewClick(m, clickDiff, 3))
	if m.lineIdx != before.lineIdx {
		t.Fatal("click on another screen changed the selection")
	}

	// Keyboard still moves after mouse handling is in place.
	m.screen = screenReview
	m = send(m, reviewClick(m, clickDiff, 2))
	m = press(m, 'j')
	if m.lineIdx != 3 {
		t.Fatalf("j after a click: lineIdx = %d, want 3", m.lineIdx)
	}
}

func lineNoAt(lines []diffx.DiffLine, i int) int {
	if i < 0 || i >= len(lines) {
		return -1
	}
	return lines[i].NewNo
}
