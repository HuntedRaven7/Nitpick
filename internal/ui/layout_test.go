package ui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	lipgloss "charm.land/lipgloss/v2"

	"github.com/HuntedRaven7/nitpick/internal/diffx"
	"github.com/HuntedRaven7/nitpick/internal/gitx"
	"github.com/HuntedRaven7/nitpick/internal/review"
)

func TestFitHeightPadsAndTruncatesLines(t *testing.T) {
	long := strings.Repeat("x", 40)
	got := fitHeight("hello\n"+long, 4, 10)
	lines := strings.Split(got, "\n")
	if len(lines) != 4 {
		t.Fatalf("lines = %d, want 4", len(lines))
	}
	for i, line := range lines {
		if w := lipgloss.Width(line); w != 10 {
			t.Errorf("line %d width = %d, want 10: %q", i, w, line)
		}
	}
	if strings.Contains(got, strings.Repeat("x", 11)) {
		t.Error("overlong line was not truncated")
	}
}

func manyFilesDiff(n int) diffx.Diff {
	var b strings.Builder
	paths := []string{
		"internal/agent/opencode.go",
		"internal/diffx/parse_test.go",
		"internal/gitx/git_test.go",
		"internal/review/review_test.go",
	}
	for i := 1; i <= n; i++ {
		p := paths[i%len(paths)]
		fmt.Fprintf(&b, "diff --git a/%s b/%s\n--- a/%s\n+++ b/%s\n@@ -0,0 +1 @@\n+line %d\n", p, p, p, p, i)
	}
	return diffx.Parse(b.String())
}

func TestAllPanesKeepBordersWithManyFiles(t *testing.T) {
	m := New("/repo", "/tmp/review.json", review.Review{}, true, gitx.WorkingTree, "")
	m.width, m.height = 100, 30
	m.resize()
	m = send(m, diffLoadedMsg{diff: manyFilesDiff(60)})
	lines := strings.Split(m.render(), "\n")
	short := 0
	for i, line := range lines {
		if i < 2 || i > len(lines)-4 {
			continue
		}
		// Top and bottom border rows use dashes; check only content rows.
		if !strings.HasPrefix(line, "│") {
			continue
		}
		// Three bordered panes give six vertical bars on every content row.
		if strings.Count(line, "│") < 6 {
			short++
			if short <= 2 {
				t.Errorf("line %d lost pane borders: %q", i, line)
			}
		}
	}
	if short > 0 {
		t.Errorf("%d body lines lost pane borders", short)
	}
}

func TestWindowSizeResizeUpdatesLayout(t *testing.T) {
	m := New("/repo", "/tmp/review.json", review.Review{}, true, gitx.WorkingTree, "")
	m = send(m, diffLoadedMsg{diff: manyFilesDiff(60)})
	m = send(m, tea.WindowSizeMsg{Width: 80, Height: 24})
	if m.width != 80 || m.height != 24 {
		t.Fatalf("size = %dx%d", m.width, m.height)
	}
	small := lipgloss.Width(strings.Split(m.render(), "\n")[2])
	m = send(m, tea.WindowSizeMsg{Width: 140, Height: 44})
	large := lipgloss.Width(strings.Split(m.render(), "\n")[2])
	if large <= small {
		t.Errorf("layout did not grow: %d -> %d", small, large)
	}
}
