package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/HuntedRaven7/nitpick/internal/diffx"
	"github.com/HuntedRaven7/nitpick/internal/gitx"
	"github.com/HuntedRaven7/nitpick/internal/review"
)

const searchDiff = `diff --git a/alpha.txt b/alpha.txt
--- a/alpha.txt
+++ b/alpha.txt
@@ -1,4 +1,4 @@
 context alpha
-TODO one
+TODO two
 plain alpha
diff --git a/beta.txt b/beta.txt
--- a/beta.txt
+++ b/beta.txt
@@ -1,4 +1,4 @@
 context beta
-TODO three
+TODO four
 plain beta
`

func searchModel(t *testing.T) *model {
	t.Helper()
	m := New(t.TempDir(), "", review.Review{}, false, gitx.WorkingTree, "")
	m = send(m, tea.WindowSizeMsg{Width: 120, Height: 40})
	m = send(m, diffLoadedMsg{diff: diffx.Parse(searchDiff)})
	return m
}

func typeSearch(m *model, text string) *model {
	for _, r := range text {
		m = press(m, r)
	}
	return m
}

func TestDiffSearchNavigateAndEscape(t *testing.T) {
	m := searchModel(t)
	before := m.diffAnchor()

	m = press(m, '/')
	if m.screen != screenSearch {
		t.Fatalf("screen = %v, want search prompt", m.screen)
	}
	m = typeSearch(m, "TODO")
	if m.fileFilter != "/TODO" {
		t.Fatalf("filter during search = %q, want /TODO", m.fileFilter)
	}
	m = send(m, tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.screen != screenReview || m.searchQuery != "TODO" {
		t.Fatalf("after enter: screen=%v query=%q", m.screen, m.searchQuery)
	}
	if len(m.searchMatches) != 4 {
		t.Fatalf("matches = %d, want 4", len(m.searchMatches))
	}
	if m.fileFilter != "" {
		t.Fatalf("filter after search = %q, want empty", m.fileFilter)
	}
	if path := m.diff.Files[m.fileIdx].Path; path != "alpha.txt" || m.lineIdx != 1 {
		t.Fatalf("first match = %s:%d, want alpha.txt:1", path, m.lineIdx)
	}

	m = press(m, 'n')
	if m.lineIdx != 2 {
		t.Fatalf("n moved to line %d, want 2", m.lineIdx)
	}
	m = press(m, 'N')
	if m.lineIdx != 1 {
		t.Fatalf("N moved to line %d, want 1", m.lineIdx)
	}
	m = press(m, 'N') // wraps to the last match in beta.txt
	if path := m.diff.Files[m.fileIdx].Path; path != "beta.txt" || m.lineIdx != 2 {
		t.Fatalf("wrapped match = %s:%d, want beta.txt:2", path, m.lineIdx)
	}

	m = send(m, tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.searchQuery != "" || m.searchBuf != "" {
		t.Fatalf("escape left query %q / buf %q", m.searchQuery, m.searchBuf)
	}
	after := m.diffAnchor()
	if after.path != before.path || after.line.Content != before.line.Content {
		t.Fatalf("escape did not restore cursor: %+v -> %+v", before, after)
	}
}

func TestDiffSearchWorksAlongsideFileFilterAndUnresolved(t *testing.T) {
	m := searchModel(t)
	m = typeSearch(m, "beta")
	if m.fileFilter != "beta" {
		t.Fatalf("filter = %q, want beta", m.fileFilter)
	}

	// A filter is already active, so / opens search without echoing into it.
	m = press(m, '/')
	if m.screen != screenSearch || m.fileFilter != "beta" {
		t.Fatalf("screen=%v filter=%q", m.screen, m.fileFilter)
	}
	m = typeSearch(m, "TODO")
	m = send(m, tea.KeyPressMsg{Code: tea.KeyEnter})
	if len(m.searchMatches) != 2 {
		t.Fatalf("filtered matches = %d, want 2", len(m.searchMatches))
	}
	if m.fileFilter != "beta" {
		t.Fatalf("search cleared the file filter: %q", m.fileFilter)
	}
	m = press(m, 'n')
	if m.lineIdx != 2 {
		t.Fatalf("n moved to line %d, want 2", m.lineIdx)
	}

	m = send(m, tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.searchQuery != "" || m.fileFilter != "beta" {
		t.Fatalf("escape: query=%q filter=%q", m.searchQuery, m.fileFilter)
	}

	// A second Escape clears the filter; with no active search or filter, N
	// still jumps to the next unresolved thread.
	m = send(m, tea.KeyPressMsg{Code: tea.KeyEscape})
	m.review.Add(review.NewComment("beta.txt", 2, "fix this"))
	m = press(m, 'N')
	if !strings.HasPrefix(m.status, "unresolved thread") {
		t.Fatalf("N did not jump to unresolved: %q", m.status)
	}
}
