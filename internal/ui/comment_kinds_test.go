package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/HuntedRaven7/nitpick/internal/config"
	"github.com/HuntedRaven7/nitpick/internal/diffx"
	"github.com/HuntedRaven7/nitpick/internal/gitx"
	"github.com/HuntedRaven7/nitpick/internal/review"
)

func kindsModel(t *testing.T) *model {
	t.Helper()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("one\ntwo\nthree\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	m := New(root, filepath.Join(root, "review.json"), review.Review{}, true, gitx.WorkingTree, "")
	m = send(m, tea.WindowSizeMsg{Width: 120, Height: 40})
	m = send(m, diffLoadedMsg{diff: diffx.Parse(fileViewDiff)})
	return send(m, tea.KeyPressMsg{Code: tea.KeyEnter})
}

func submitBody(m *model, body string) *model {
	for _, r := range body {
		m = press(m, r)
	}
	return send(m, tea.KeyPressMsg{Code: tea.KeyEnter})
}

func TestRangeSelectionAnchorsCommentToSpan(t *testing.T) {
	m := kindsModel(t)
	m = send(m, tea.KeyPressMsg{Code: 'R', Mod: tea.ModShift, Text: "R"})
	if m.rangeStart == 0 {
		t.Fatal("range key did not start a selection")
	}
	if !strings.Contains(m.vp.GetContent(), "range") {
		t.Fatal("range selection is not visible in the diff pane")
	}
	start := m.rangeStart
	m = press(m, 'j')
	end := m.currentLineNo()
	m = press(m, 'c')
	if !m.editing {
		t.Fatal("add-comment key did not open the editor for the range")
	}
	m = submitBody(m, "fix these lines")
	if len(m.review.Comments) != 1 {
		t.Fatalf("comments = %+v", m.review.Comments)
	}
	c := m.review.Comments[0]
	if c.Line != min(start, end) || c.EndLine != max(start, end) {
		t.Fatalf("range = %d-%d, want %d-%d", c.Line, c.EndLine, min(start, end), max(start, end))
	}
	if !strings.Contains(c.LineContent, "\n") || !strings.Contains(c.LineContent, "two") {
		t.Fatalf("captured range snippet = %q", c.LineContent)
	}
	if m.rangeStart != 0 {
		t.Fatal("range selection survived the comment")
	}
	if prompt := review.Format(m.review, m.diff, "repo"); !strings.Contains(prompt, c.Anchor()) {
		t.Fatalf("prompt missing range anchor:\n%s", prompt)
	}
}

func TestFileCommentHasNoLine(t *testing.T) {
	m := kindsModel(t)
	m = send(m, tea.KeyPressMsg{Code: 'F', Mod: tea.ModShift, Text: "F"})
	if !m.editing || !m.editFileLevel {
		t.Fatal("file-comment key did not open a file-level editor")
	}
	m = submitBody(m, "rename this file")
	if len(m.review.Comments) != 1 || m.review.Comments[0].Line != 0 {
		t.Fatalf("file-level comment = %+v", m.review.Comments)
	}
	if prompt := review.Format(m.review, m.diff, "repo"); !strings.Contains(prompt, "a.txt (file-level)") {
		t.Fatalf("prompt missing file-level anchor:\n%s", prompt)
	}
}

func TestSuggestionKeyInsertsFencedDiffBlock(t *testing.T) {
	m := templateEditor(t)
	m = send(m, tea.KeyPressMsg{Code: 'r', Mod: tea.ModCtrl})
	original := m.editContent
	block := "```diff\n-" + original + "\n+ \n```"
	if got := m.editor.Value(); strings.TrimSuffix(got, "\n") != block {
		t.Fatalf("suggestion block = %q", got)
	}
	m = send(m, tea.KeyPressMsg{Code: tea.KeyEnter})
	if len(m.review.Comments) != 1 {
		t.Fatalf("comments = %+v", m.review.Comments)
	}
	if body := m.review.Comments[0].Body; body != block {
		t.Fatalf("comment body = %q, want %q", body, block)
	}
	if prompt := review.Format(m.review, m.diff, "repo"); !strings.Contains(prompt, block) {
		t.Fatalf("prompt lost suggestion block:\n%s", prompt)
	}
}

func TestCommentTypeCyclesAndDefaultsToUntagged(t *testing.T) {
	types := []config.CommentType{{ID: "blocking", Label: "Blocking", Color: "9"}, {ID: "nit", Label: "Nit"}}
	m := templateEditor(t)
	m.SetCommentTypes(types)
	m = submitBody(m, "untagged")
	if got := m.review.Comments[0].Type; got != "" {
		t.Fatalf("untagged comment type = %q", got)
	}

	m = templateEditor(t)
	m.SetCommentTypes(types)
	m = send(m, tea.KeyPressMsg{Code: 'e', Mod: tea.ModCtrl})
	if m.editType != "blocking" {
		t.Fatalf("first type = %q", m.editType)
	}
	m = send(m, tea.KeyPressMsg{Code: 'e', Mod: tea.ModCtrl})
	if m.editType != "nit" {
		t.Fatalf("second type = %q", m.editType)
	}
	m = send(m, tea.KeyPressMsg{Code: 'e', Mod: tea.ModCtrl})
	if m.editType != "" {
		t.Fatalf("cycle did not return to default: %q", m.editType)
	}
	m = send(m, tea.KeyPressMsg{Code: 'e', Mod: tea.ModCtrl})
	m = submitBody(m, "block this")
	if got := m.review.Comments[0].Type; got != "blocking" {
		t.Fatalf("tagged comment type = %q", got)
	}
	if prompt := review.Format(m.review, m.diff, "repo"); !strings.Contains(prompt, "[blocking]") {
		t.Fatalf("prompt missing tag:\n%s", prompt)
	}
}

func TestCommentKindKeysAreBound(t *testing.T) {
	keys := config.DefaultKeyMap()
	for action, want := range map[string]string{
		config.ActionRangeComment: "shift+r",
		config.ActionFileComment:  "shift+f",
		config.ActionSuggestion:   "ctrl+r",
		config.ActionCommentType:  "ctrl+e",
	} {
		if got := keys[action]; got != want {
			t.Errorf("%s key = %q, want %q", action, got, want)
		}
	}
}
