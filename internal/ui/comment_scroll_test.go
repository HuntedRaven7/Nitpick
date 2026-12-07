package ui

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/HuntedRaven7/nitpick/internal/diffx"
	"github.com/HuntedRaven7/nitpick/internal/gitx"
	"github.com/HuntedRaven7/nitpick/internal/review"
)

const scrollSampleDiff = `diff --git a/a.txt b/a.txt
--- a/a.txt
+++ b/a.txt
@@ -1 +1,10 @@
-old
+line01
+line02
+line03
+line04
+line05
+line06
+line07
+line08
+line09
+line10
`

// scrollModel builds a review whose comment list is taller than the pane so
// scrolling can be observed.
func scrollModel(t *testing.T, height int) *model {
	t.Helper()
	m := New("/repo", filepath.Join(t.TempDir(), "draft.json"), review.Review{}, true, gitx.WorkingTree, "")
	m = send(m, tea.WindowSizeMsg{Width: 110, Height: height})
	m = send(m, diffLoadedMsg{diff: diffx.Parse(scrollSampleDiff)})
	f, ok := m.currentFile()
	if !ok {
		t.Fatal("no current file")
	}
	for _, line := range m.currentLines() {
		if line.NewNo == 0 {
			continue
		}
		c := review.NewComment(f.Path, line.NewNo, fmt.Sprintf("thread %d", line.NewNo))
		m.review.Add(c)
		m.review.AddReply(c.ID, fmt.Sprintf("reply %d", line.NewNo))
	}
	return m
}

func visibleComments(m *model) string {
	return ansi.Strip(m.scrollComments(m.innerHeight()))
}

func TestCommentsPaneScrollsWithMouseWheel(t *testing.T) {
	m := scrollModel(t, 15)
	first := visibleComments(m)
	if !strings.Contains(first, "thread 1") {
		t.Fatalf("initial view missing first thread:\n%s", first)
	}
	if strings.Contains(first, "thread 10") {
		t.Fatalf("initial view should not show the last thread:\n%s", first)
	}

	m = send(m, tea.MouseWheelMsg{Button: tea.MouseWheelDown})
	if m.commentOffset != 1 {
		t.Fatalf("wheel down: offset = %d, want 1", m.commentOffset)
	}
	m = send(m, tea.MouseWheelMsg{Button: tea.MouseWheelUp})
	if m.commentOffset != 0 {
		t.Fatalf("wheel up: offset = %d, want 0", m.commentOffset)
	}

	for i := 0; i < 100; i++ {
		m = send(m, tea.MouseWheelMsg{Button: tea.MouseWheelDown})
	}
	last := visibleComments(m)
	if !strings.Contains(last, "thread 10") {
		t.Fatalf("scrolled view missing last thread:\n%s", last)
	}
	if strings.Contains(last, "thread 2") {
		t.Fatalf("scrolled view still shows an early thread:\n%s", last)
	}
	m = send(m, tea.MouseWheelMsg{Button: tea.MouseWheelDown})
	lines := strings.Split(strings.TrimSuffix(m.commentsView(), "\n"), "\n")
	want := max(0, len(lines)-m.innerHeight())
	if m.commentOffset != want {
		t.Fatalf("offset past end = %d, want clamped %d", m.commentOffset, want)
	}
}

func TestCommentsPaneScrollsWithJK(t *testing.T) {
	m := scrollModel(t, 15)
	m = press(m, 'J')
	if m.commentOffset != 1 {
		t.Fatalf("J: offset = %d, want 1", m.commentOffset)
	}
	m = press(m, 'K')
	if m.commentOffset != 0 {
		t.Fatalf("K: offset = %d, want 0", m.commentOffset)
	}
}

func TestClickCommentUsesScrolledRows(t *testing.T) {
	m := scrollModel(t, 15)
	for i := 0; i < 5; i++ {
		m = press(m, 'j')
	}
	if m.commentOffset == 0 {
		t.Fatal("navigation did not scroll the comments pane")
	}
	c, ok := m.selectedComment()
	if !ok {
		t.Fatal("no thread under the cursor after navigation")
	}
	row := m.commentStarts()[c.ID] - m.commentOffset
	if row < 0 || row >= m.innerHeight() {
		t.Fatalf("thread row %d outside the pane (offset %d, height %d)", row, m.commentOffset, m.innerHeight())
	}
	m = send(m, reviewClick(m, clickComments, row))
	got, ok := m.selectedComment()
	if !ok || got.ID != c.ID {
		t.Fatalf("click at scrolled row %d selected %q, want %s", row, got.ID, c.ID)
	}
}

func TestReviewViewReflectsCommentScroll(t *testing.T) {
	m := scrollModel(t, 15)
	top := ansi.Strip(m.reviewView())
	if !strings.Contains(top, "thread 1") || strings.Contains(top, "thread 10") {
		t.Fatalf("review view at top:\n%s", top)
	}
	for i := 0; i < 100; i++ {
		m = send(m, tea.MouseWheelMsg{Button: tea.MouseWheelDown})
	}
	bottom := ansi.Strip(m.reviewView())
	if !strings.Contains(bottom, "thread 10") {
		t.Fatalf("review view did not scroll to last thread:\n%s", bottom)
	}
}

func TestSelectedThreadStaysVisibleWhileNavigating(t *testing.T) {
	m := scrollModel(t, 15)
	// Move the diff cursor onto a thread well past the first pane of comments.
	target := m.currentLines()[5].NewNo
	for i := 0; i < 5; i++ {
		m = press(m, 'j')
	}
	if m.commentOffset == 0 {
		t.Fatal("cursor moved to a later thread but comments pane did not scroll")
	}
	view := visibleComments(m)
	if !strings.Contains(view, fmt.Sprintf("L%d", target)) {
		t.Fatalf("selected thread L%d not visible after navigation:\n%s", target, view)
	}
	if m.status == "no comment on this line" {
		t.Fatal("navigation must not overwrite status with a comment-miss message")
	}
}

func TestScrollKeepsMarkersAndResolveState(t *testing.T) {
	m := scrollModel(t, 15)
	// Resolve a thread past the first pane and scroll it into view.
	c := m.review.Comments[7]
	m.review.SetResolved(c.ID, true)
	for i := 0; i < 7; i++ {
		m = press(m, 'j')
	}
	view := visibleComments(m)
	if !strings.Contains(view, fmt.Sprintf("L%d", c.Line)) {
		t.Fatalf("resolved thread not visible:\n%s", view)
	}
	if !strings.Contains(view, "✓ resolved") {
		t.Fatalf("resolve state lost after scrolling:\n%s", view)
	}
	if !strings.Contains(view, "✓") {
		t.Fatalf("comment marker lost after scrolling:\n%s", view)
	}
}

func TestResizeReClampsCommentOffset(t *testing.T) {
	m := scrollModel(t, 15)
	for i := 0; i < 100; i++ {
		m = send(m, tea.MouseWheelMsg{Button: tea.MouseWheelDown})
	}
	before := m.commentOffset
	m = send(m, tea.WindowSizeMsg{Width: 110, Height: 60})
	if m.commentOffset >= before {
		t.Fatalf("resize did not re-clamp offset: before %d, after %d", before, m.commentOffset)
	}
	lines := strings.Split(strings.TrimSuffix(m.commentsView(), "\n"), "\n")
	want := max(0, len(lines)-m.innerHeight())
	if m.commentOffset != want {
		t.Fatalf("offset after resize = %d, want %d", m.commentOffset, want)
	}
}
