package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/HuntedRaven7/nitpick/internal/diffx"
	"github.com/HuntedRaven7/nitpick/internal/gitx"
	"github.com/HuntedRaven7/nitpick/internal/review"
)

const unresolvedJumpDiff = `diff --git a/a.txt b/a.txt
--- a/a.txt
+++ b/a.txt
@@ -1 +1,3 @@
 one
+two
+three
diff --git a/b.txt b/b.txt
--- a/b.txt
+++ b/b.txt
@@ -1 +1,2 @@
 alpha
+beta
`

func unresolvedJumpModel(t *testing.T, root string, r review.Review) *model {
	t.Helper()
	m := New(root, filepath.Join(root, "review.json"), r, false, gitx.WorkingTree, "")
	m = send(m, tea.WindowSizeMsg{Width: 120, Height: 40})
	m = send(m, diffLoadedMsg{diff: diffx.Parse(unresolvedJumpDiff)})
	return m
}

func cursorLine(m *model) int {
	if m.fileView {
		return m.fileLineIdx + 1
	}
	return m.currentLines()[m.lineIdx].NewNo
}

func TestJumpToNextUnresolvedAcrossFiles(t *testing.T) {
	r := review.Review{}
	first := review.NewComment("a.txt", 2, "first")
	fixed := review.NewComment("a.txt", 3, "already fixed")
	second := review.NewComment("b.txt", 2, "second")
	r.Add(first)
	r.Add(fixed)
	r.Add(second)
	r.SetResolved(fixed.ID, true)

	m := unresolvedJumpModel(t, t.TempDir(), r)

	m = press(m, 'g') // a.txt:1, before any thread
	m = press(m, 'N')
	if path := m.diff.Files[m.fileIdx].Path; path != "a.txt" || cursorLine(m) != 2 {
		t.Fatalf("first jump landed on %s:%d, want a.txt:2", path, cursorLine(m))
	}
	m = press(m, 'N') // from a.txt:2, skips the resolved a.txt:3
	if path := m.diff.Files[m.fileIdx].Path; path != "b.txt" || cursorLine(m) != 2 {
		t.Fatalf("second jump landed on %s:%d, want b.txt:2", path, cursorLine(m))
	}
	if !strings.Contains(m.status, "2/2") {
		t.Fatalf("status %q should show position among unresolved threads", m.status)
	}

	m = press(m, 'N')
	if path := m.diff.Files[m.fileIdx].Path; path != "a.txt" || cursorLine(m) != 2 {
		t.Fatalf("wrapped jump landed on %s:%d, want a.txt:2", path, cursorLine(m))
	}
	if !strings.Contains(m.status, "wrapped") {
		t.Fatalf("status %q should report the wrap", m.status)
	}
}

func TestJumpToNextUnresolvedAllResolved(t *testing.T) {
	r := review.Review{}
	c := review.NewComment("a.txt", 2, "done")
	r.Add(c)
	r.SetResolved(c.ID, true)

	m := unresolvedJumpModel(t, t.TempDir(), r)
	before := cursorLine(m)

	m = press(m, 'N')
	if m.status != "all threads resolved" {
		t.Fatalf("status = %q, want %q", m.status, "all threads resolved")
	}
	if cursorLine(m) != before {
		t.Fatalf("cursor moved to line %d when no threads were unresolved", cursorLine(m))
	}
}

func TestJumpToNextUnresolvedOutsideDiffOpensFile(t *testing.T) {
	root := t.TempDir()
	content := "one\ntwo\nthree\nfour\nfive\nsix\n"
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	r := review.Review{}
	r.Add(review.NewComment("a.txt", 5, "outside the diff"))

	m := unresolvedJumpModel(t, root, r)

	m = press(m, 'N')
	if !m.fileView {
		t.Fatal("jump to a line outside the diff should open the file view")
	}
	if cursorLine(m) != 5 {
		t.Fatalf("cursor on line %d, want 5", cursorLine(m))
	}
}
