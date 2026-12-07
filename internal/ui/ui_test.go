package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/HuntedRaven7/nitpick/internal/diffx"
	"github.com/HuntedRaven7/nitpick/internal/gitx"
	"github.com/HuntedRaven7/nitpick/internal/review"
)

const uiSampleDiff = `diff --git a/a.txt b/a.txt
--- a/a.txt
+++ b/a.txt
@@ -1 +1,2 @@
 hello
+world
`

const fileViewDiff = `diff --git a/a.txt b/a.txt
--- a/a.txt
+++ b/a.txt
@@ -1,2 +1,3 @@
 one
+two
 three
`

func send(m *model, msg tea.Msg) *model {
	next, _ := m.Update(msg)
	return next.(*model)
}

func press(m *model, key rune) *model {
	k := tea.KeyPressMsg{Code: key, Text: string(key)}
	return send(m, k)
}

func TestCommentFlow(t *testing.T) {
	root := t.TempDir()
	m := New(root, filepath.Join(root, "review.json"), review.Review{}, true, gitx.WorkingTree, "")
	m = send(m, diffLoadedMsg{diff: diffx.Parse(uiSampleDiff)})
	if m.screen != screenReview {
		t.Fatalf("screen = %v", m.screen)
	}

	m = press(m, 'c')
	if !m.editing {
		t.Fatal("editor did not open")
	}
	for _, r := range "why?" {
		m = press(m, r)
	}
	m = send(m, tea.KeyPressMsg{Code: tea.KeyEnter})
	if len(m.review.Comments) != 1 {
		t.Fatalf("comments = %+v; value=%q", m.review.Comments, m.editor.Value())
	}
	if m.review.Comments[0].Body != "why?" {
		t.Errorf("body = %q", m.review.Comments[0].Body)
	}
}

func TestSendDryRunShowsPrompt(t *testing.T) {
	root := t.TempDir()
	var saved review.Review
	saved.Add(review.NewComment("a.txt", 2, "why?"))
	m := New(root, filepath.Join(root, "review.json"), saved, true, gitx.WorkingTree, "")
	m = send(m, diffLoadedMsg{diff: diffx.Parse(uiSampleDiff)})
	m = press(m, 's')
	if m.screen != screenDone {
		t.Fatalf("screen = %v, status = %q", m.screen, m.status)
	}
	if m.result.prompt == "" {
		t.Error("empty prompt")
	}
}

func TestFileViewCommentFlow(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("one\ntwo\nthree\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	m := New(root, filepath.Join(root, "review.json"), review.Review{}, true, gitx.WorkingTree, "")
	m = send(m, tea.WindowSizeMsg{Width: 120, Height: 40})
	m = send(m, diffLoadedMsg{diff: diffx.Parse(fileViewDiff)})

	m = send(m, tea.KeyPressMsg{Code: tea.KeyEnter})
	if !m.fileView || len(m.fileLines) != 3 {
		t.Fatalf("file view = %v, lines = %v", m.fileView, m.fileLines)
	}
	m = press(m, 'j')
	m = press(m, 'j')
	if m.fileLineIdx != 2 {
		t.Fatalf("fileLineIdx = %d, want 2", m.fileLineIdx)
	}
	m = press(m, 'c')
	if !m.editing {
		t.Fatal("editor did not open in file view")
	}
	for _, r := range "why line 3?" {
		m = press(m, r)
	}
	m = send(m, tea.KeyPressMsg{Code: tea.KeyEnter})
	if len(m.review.Comments) != 1 {
		t.Fatalf("comments = %+v", m.review.Comments)
	}
	c := m.review.Comments[0]
	if c.File != "a.txt" || c.Line != 3 || c.LineContent != "three" {
		t.Errorf("comment = %+v", c)
	}
	m = send(m, tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.fileView {
		t.Error("esc did not return to diff")
	}
	prompt := review.Format(m.review, m.diff, m.repoName)
	if !strings.Contains(prompt, "three") {
		t.Errorf("prompt missing source line context:\n%s", prompt)
	}
}

func TestFileViewSwitchesFiles(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"a.txt", "b.txt"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("first\nsecond\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	diff := diffx.Parse(`diff --git a/a.txt b/a.txt
--- a/a.txt
+++ b/a.txt
@@ -1 +1 @@
 first
diff --git a/b.txt b/b.txt
--- a/b.txt
+++ b/b.txt
@@ -1 +1 @@
 first
`)
	m := New(root, filepath.Join(root, "review.json"), review.Review{}, false, gitx.WorkingTree, "")
	m = send(m, tea.WindowSizeMsg{Width: 120, Height: 40})
	m = send(m, diffLoadedMsg{diff: diff})
	m = send(m, tea.KeyPressMsg{Code: tea.KeyEnter})
	m = press(m, 'n')
	if !m.fileView || m.diff.Files[m.fileIdx].Path != "b.txt" {
		t.Fatalf("file view = %v, path = %s", m.fileView, m.diff.Files[m.fileIdx].Path)
	}
	if !strings.Contains(m.vp.GetContent(), "second") {
		t.Errorf("pane did not repaint for new file: %q", m.vp.GetContent())
	}
}

func TestVimScrollKeys(t *testing.T) {
	var b strings.Builder
	b.WriteString("diff --git a/long.txt b/long.txt\n--- a/long.txt\n+++ b/long.txt\n@@ -1,60 +1,60 @@\n")
	for i := 1; i <= 60; i++ {
		fmt.Fprintf(&b, "+line %d\n", i)
	}
	m := New(t.TempDir(), "/tmp/review.json", review.Review{}, false, gitx.WorkingTree, "")
	m.width, m.height = 120, 30
	m.resize()
	m = send(m, diffLoadedMsg{diff: diffx.Parse(b.String())})
	total := len(m.currentLines())

	m = press(m, 'g')
	if m.lineIdx != 0 {
		t.Errorf("g: lineIdx = %d, want 0", m.lineIdx)
	}
	m = press(m, 'G')
	if m.lineIdx != total-1 {
		t.Errorf("G: lineIdx = %d, want %d", m.lineIdx, total-1)
	}
	m = press(m, 'g')
	m = send(m, tea.KeyPressMsg{Code: 'd', Mod: tea.ModCtrl})
	if m.lineIdx <= 0 || m.lineIdx >= total-1 {
		t.Errorf("ctrl+d: lineIdx = %d", m.lineIdx)
	}
	m = send(m, tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
	if m.lineIdx != 0 {
		t.Errorf("ctrl+u: lineIdx = %d, want 0", m.lineIdx)
	}
}

func TestReplyAndResolveFlow(t *testing.T) {
	root := t.TempDir()
	m := New(root, filepath.Join(root, "review.json"), review.Review{}, true, gitx.WorkingTree, "")
	m = send(m, diffLoadedMsg{diff: diffx.Parse(uiSampleDiff)})

	typeInto := func(text string) {
		for _, r := range text {
			m = press(m, r)
		}
		m = send(m, tea.KeyPressMsg{Code: tea.KeyEnter})
	}

	m = press(m, 'c')
	typeInto("please fix")
	m = press(m, 'r')
	if !m.editing || m.replyID == "" || m.editor.Value() != "" {
		t.Fatalf("reply editor not open: editing=%v replyID=%q value=%q", m.editing, m.replyID, m.editor.Value())
	}
	typeInto("on it")
	replies := m.review.Comments[0].Replies
	if len(replies) != 1 || replies[0].Body != "on it" {
		t.Fatalf("replies = %+v", replies)
	}
	if view := ansi.Strip(m.commentsView()); !strings.Contains(view, "↳ on it") {
		t.Errorf("reply missing from comments pane: %q", view)
	}

	m = press(m, 'k')
	m = press(m, 'c')
	typeInto("done item")
	m = press(m, 'v')
	if !m.review.Comments[1].Resolved {
		t.Fatal("thread not resolved")
	}
	if view := ansi.Strip(m.commentsView()); !strings.Contains(view, "✓ resolved") {
		t.Errorf("resolved state not visible: %q", view)
	}

	m = press(m, 'j')
	m = press(m, 's')
	if m.screen != screenDone {
		t.Fatalf("screen = %v, status = %q", m.screen, m.status)
	}
	prompt := m.result.prompt
	if !strings.Contains(prompt, "please fix") || !strings.Contains(prompt, "Reply: on it") {
		t.Errorf("prompt missing unresolved thread:\n%s", prompt)
	}
	if strings.Contains(prompt, "done item") {
		t.Errorf("resolved thread delivered to agent:\n%s", prompt)
	}

	// Return from the done screen before reopening the resolved thread.
	m = send(m, tea.KeyPressMsg{Code: tea.KeyEnter})
	m = press(m, 'k')
	m = press(m, 'v')
	if m.review.Comments[1].Resolved {
		t.Fatal("thread not reopened")
	}
}
