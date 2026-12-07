package ui

import (
	"reflect"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/HuntedRaven7/nitpick/internal/diffx"
	"github.com/HuntedRaven7/nitpick/internal/gitx"
	"github.com/HuntedRaven7/nitpick/internal/review"
)

func assertWordChanges(t *testing.T, got, want []bool) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("word changes = %v, want %v", got, want)
	}
}

func TestWordHighlightsPairedLines(t *testing.T) {
	lines := []diffx.DiffLine{
		{Kind: diffx.Context, OldNo: 1, NewNo: 1, Content: "keep me"},
		{Kind: diffx.Deleted, OldNo: 2, Content: "old foo bar baz"},
		{Kind: diffx.Added, NewNo: 2, Content: "new foo bar qux"},
		{Kind: diffx.Context, OldNo: 3, NewNo: 3, Content: "tail"},
	}
	got := wordHighlights(lines)
	if len(got) != len(lines) {
		t.Fatalf("got %d highlight rows, want %d", len(got), len(lines))
	}
	assertWordChanges(t, got[0], nil)
	assertWordChanges(t, got[1], []bool{true, false, false, true})
	assertWordChanges(t, got[2], []bool{true, false, false, true})
	assertWordChanges(t, got[3], nil)
}

func TestWordHighlightsUnpairedLines(t *testing.T) {
	lines := []diffx.DiffLine{
		{Kind: diffx.Context, OldNo: 1, NewNo: 1, Content: "keep me"},
		{Kind: diffx.Added, NewNo: 2, Content: "brand new text"},
	}
	got := wordHighlights(lines)
	assertWordChanges(t, got[1], []bool{true, true, true})
}

func TestRenderDiffLineHighlightsChangedWords(t *testing.T) {
	l := diffx.DiffLine{Kind: diffx.Added, NewNo: 2, Content: "new value here"}
	line := renderDiffLine(l, false, "", 120)
	word := renderDiffLine(l, false, "", 120, []bool{true, false, false})
	if ansi.Strip(line) != ansi.Strip(word) {
		t.Fatalf("word rendering changed the text: %q vs %q", ansi.Strip(line), ansi.Strip(word))
	}
	if line == word {
		t.Fatal("word rendering produced the same output as line rendering")
	}
	if !strings.Contains(word, ";4m") {
		t.Fatalf("changed words are not underlined: %q", word)
	}
}

const wordDiffToggleDiff = `diff --git a/a.txt b/a.txt
--- a/a.txt
+++ b/a.txt
@@ -1,2 +1,2 @@
 context line
-old value here
+new value here
`

func TestWordDiffTogglePreservesSelectionAndAnchors(t *testing.T) {
	m := New(t.TempDir(), "/tmp/review.json", review.Review{}, false, gitx.WorkingTree, "")
	m = send(m, tea.WindowSizeMsg{Width: 120, Height: 40})
	m = send(m, diffLoadedMsg{diff: diffx.Parse(wordDiffToggleDiff)})

	lines := m.currentLines()
	if len(lines) != 3 {
		t.Fatalf("got %d lines, want 3", len(lines))
	}
	const selected = 0
	const commented = 2
	m.lineIdx = selected
	lineNo := lines[commented].NewNo
	m.review.Add(review.NewComment("a.txt", lineNo, "nit"))
	m.refreshView()

	marker := ansi.Strip(threadMarker(m.review.At("a.txt", lineNo)))
	if marker == "" {
		t.Fatal("expected a comment marker on the commented line")
	}
	lineMode := m.vp.GetContent()
	if !strings.Contains(ansi.Strip(lineMode), marker) {
		t.Fatalf("comment marker missing from line mode: %q", ansi.Strip(lineMode))
	}

	m = press(m, 'w')
	if !m.wordDiff {
		t.Fatal("w did not enable word diff")
	}
	wordMode := m.vp.GetContent()
	if m.lineIdx != selected {
		t.Fatalf("selection moved to %d, want %d", m.lineIdx, selected)
	}
	if m.currentLines()[m.lineIdx].NewNo != lines[selected].NewNo {
		t.Fatal("selected line anchor changed")
	}
	if wordMode == lineMode {
		t.Fatal("word diff rendering did not change the view")
	}
	if ansi.Strip(wordMode) != ansi.Strip(lineMode) {
		t.Fatalf("word diff changed the text:\n%q\nvs\n%q", ansi.Strip(wordMode), ansi.Strip(lineMode))
	}
	if !strings.Contains(ansi.Strip(wordMode), marker) {
		t.Fatal("comment anchor lost in word mode")
	}
	if !strings.Contains(wordMode, ";4m") {
		t.Fatal("word mode did not underline the changed words")
	}

	// Adding a comment from a word-rendered line uses the same anchor.
	m.lineIdx = commented
	m.openEditor(true)
	if m.editFile != "a.txt" || m.editLine != lineNo {
		t.Fatalf("word-mode comment anchored to %s:%d, want a.txt:%d", m.editFile, m.editLine, lineNo)
	}
	m = send(m, tea.KeyPressMsg{Code: tea.KeyEscape})
	m.lineIdx = selected
	m.refreshView()

	m = press(m, 'w')
	if m.wordDiff {
		t.Fatal("w did not disable word diff")
	}
	if m.vp.GetContent() != lineMode {
		t.Fatal("toggling back did not restore the line-based view")
	}
}
