package ui

import (
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/HuntedRaven7/nitpick/internal/diffx"
	"github.com/HuntedRaven7/nitpick/internal/gitx"
	"github.com/HuntedRaven7/nitpick/internal/review"
)

const fileFilterDiff = `diff --git a/internal/ui/view.go b/internal/ui/view.go
--- a/internal/ui/view.go
+++ b/internal/ui/view.go
@@ -1 +1 @@
-old
+new
diff --git a/internal/gitx/worktree.go b/internal/gitx/worktree.go
--- a/internal/gitx/worktree.go
+++ b/internal/gitx/worktree.go
@@ -1 +1 @@
-old
+new
diff --git a/docs/readme.md b/docs/readme.md
--- a/docs/readme.md
+++ b/docs/readme.md
@@ -1 +1 @@
-old
+new
`

func reviewWithFiles(t *testing.T) *model {
	t.Helper()
	root := t.TempDir()
	m := New(root, filepath.Join(root, "review.json"), review.Review{}, false, gitx.WorkingTree, "")
	m = send(m, diffLoadedMsg{diff: diffx.Parse(fileFilterDiff)})
	m.width, m.height = 100, 30
	m.resize()
	return m
}

func typeFileFilter(m *model, text string) *model {
	for _, r := range text {
		m = press(m, r)
	}
	return m
}

func selectedPath(m *model) string {
	if m.fileIdx >= len(m.diff.Files) {
		return ""
	}
	return m.diff.Files[m.fileIdx].Path
}

func TestFileFilterByPath(t *testing.T) {
	m := reviewWithFiles(t)
	m = typeFileFilter(m, "internal")

	if m.fileFilter != "internal" {
		t.Fatalf("filter = %q, want internal", m.fileFilter)
	}
	if got := selectedPath(m); got != "internal/ui/view.go" {
		t.Fatalf("selected = %q, want first match internal/ui/view.go", got)
	}
	view := m.filesView()
	if !strings.Contains(view, "internal/ui/view.go") || !strings.Contains(view, "internal/gitx/worktree.go") {
		t.Fatalf("view missing matching files: %s", view)
	}
	if strings.Contains(view, "docs/readme.md") {
		t.Fatalf("view contains non-matching file: %s", view)
	}
}

func TestFileFilterEscapeRestoresList(t *testing.T) {
	m := reviewWithFiles(t)
	m = typeFileFilter(m, "/docs")

	if got := selectedPath(m); got != "docs/readme.md" {
		t.Fatalf("selected = %q, want docs/readme.md", got)
	}
	if view := m.filesView(); !strings.Contains(view, "docs/readme.md") || strings.Contains(view, "internal/ui/view.go") {
		t.Fatalf("filtered view wrong: %s", view)
	}

	m = send(m, tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.fileFilter != "" {
		t.Fatalf("filter after esc = %q, want empty", m.fileFilter)
	}
	view := m.filesView()
	for _, path := range []string{"internal/ui/view.go", "internal/gitx/worktree.go", "docs/readme.md"} {
		if !strings.Contains(view, path) {
			t.Fatalf("view after esc missing %q: %s", path, view)
		}
	}
}

func TestFileFilterBackspaceAndQuitKey(t *testing.T) {
	m := reviewWithFiles(t)
	m = typeFileFilter(m, "internal")

	m = send(m, tea.KeyPressMsg{Code: tea.KeyBackspace})
	if m.fileFilter != "interna" {
		t.Fatalf("filter after backspace = %q, want interna", m.fileFilter)
	}

	m, cmd := sendWithCmd(m, tea.KeyPressMsg{Code: 'q', Text: "q"})
	if cmd != nil {
		t.Fatal("q while filtering returned a quit command")
	}
	if m.fileFilter != "internaq" {
		t.Fatalf("filter = %q, want q appended to the active filter", m.fileFilter)
	}
}

func TestFileFilterArrowNavigation(t *testing.T) {
	m := reviewWithFiles(t)
	m = typeFileFilter(m, "internal")
	if got := selectedPath(m); got != "internal/ui/view.go" {
		t.Fatalf("selected = %q, want first match", got)
	}

	m = send(m, tea.KeyPressMsg{Code: tea.KeyRight})
	if got := selectedPath(m); got != "internal/gitx/worktree.go" {
		t.Fatalf("selected after right = %q, want second match", got)
	}

	m = send(m, tea.KeyPressMsg{Code: tea.KeyRight})
	if got := selectedPath(m); got != "internal/ui/view.go" {
		t.Fatalf("selected after wrap = %q, want first match", got)
	}
}

func TestFileFilterMouseClickSelectsVisibleFile(t *testing.T) {
	m := reviewWithFiles(t)
	m = typeFileFilter(m, "/docs")

	// The filtered list shows one file; its first row must select that file.
	m = send(m, reviewClick(m, clickFiles, 2))
	if got := selectedPath(m); got != "docs/readme.md" {
		t.Fatalf("click selected %q, want docs/readme.md", got)
	}
}

func TestFileFilterSurvivesDiffReload(t *testing.T) {
	m := reviewWithFiles(t)
	m = typeFileFilter(m, "/docs")
	m = send(m, diffLoadedMsg{diff: diffx.Parse(fileFilterDiff)})

	if m.fileFilter != "/docs" {
		t.Fatalf("filter after reload = %q, want /docs", m.fileFilter)
	}
	if got := selectedPath(m); got != "docs/readme.md" {
		t.Fatalf("selected after reload = %q, want docs/readme.md", got)
	}
}
