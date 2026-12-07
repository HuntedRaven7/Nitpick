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

func templateEditor(t *testing.T) *model {
	t.Helper()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("one\ntwo\nthree\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	m := New(root, filepath.Join(root, "review.json"), review.Review{}, true, gitx.WorkingTree, "")
	m = send(m, tea.WindowSizeMsg{Width: 120, Height: 40})
	m = send(m, diffLoadedMsg{diff: diffx.Parse(fileViewDiff)})
	m = send(m, tea.KeyPressMsg{Code: tea.KeyEnter})
	m = press(m, 'c')
	if !m.editing {
		t.Fatal("editor did not open")
	}
	return m
}

func ctrlT() tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: 't', Mod: tea.ModCtrl}
}

func TestTemplatePickerInsertsIntoComment(t *testing.T) {
	m := templateEditor(t)
	for _, r := range "first " {
		m = press(m, r)
	}

	tmpls := review.Templates()
	m = send(m, ctrlT())
	if !m.templateOpen || m.templateIdx != 0 {
		t.Fatalf("picker = %v, index = %d", m.templateOpen, m.templateIdx)
	}
	if view := m.render(); !strings.Contains(view, tmpls[0].Label) {
		t.Error("picker does not list templates")
	}

	m = press(m, 'j')
	if m.templateIdx != 1 {
		t.Fatalf("templateIdx = %d, want 1", m.templateIdx)
	}
	m = send(m, tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.templateOpen || !m.editing {
		t.Fatalf("esc from picker: open = %v, editing = %v", m.templateOpen, m.editing)
	}
	if got := m.editor.Value(); got != "first " {
		t.Errorf("editor after esc = %q, want unchanged", got)
	}

	m = send(m, ctrlT())
	for i := 1; i < len(tmpls); i++ {
		m = press(m, 'j')
	}
	m = send(m, tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.templateOpen || !m.editing {
		t.Fatalf("insert: open = %v, editing = %v", m.templateOpen, m.editing)
	}
	want := "first " + tmpls[len(tmpls)-1].Body
	if got := m.editor.Value(); got != want {
		t.Errorf("editor = %q, want %q", got, want)
	}

	m = send(m, tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.editing || len(m.review.Comments) != 1 {
		t.Fatalf("submit: editing = %v, comments = %+v", m.editing, m.review.Comments)
	}
	if got := m.review.Comments[0].Body; got != want {
		t.Errorf("comment body = %q, want %q", got, want)
	}
}

func TestTemplatePickerResetsOnCancel(t *testing.T) {
	m := templateEditor(t)
	m = send(m, ctrlT())
	m = press(m, 'j')
	m = send(m, tea.KeyPressMsg{Code: tea.KeyEscape}) // close picker
	m = send(m, tea.KeyPressMsg{Code: tea.KeyEscape}) // cancel comment
	if m.editing || m.templateOpen {
		t.Fatalf("after cancel: editing = %v, picker = %v", m.editing, m.templateOpen)
	}
	m = press(m, 'c')
	if m.templateOpen || m.templateIdx != 0 || m.editor.Value() != "" {
		t.Fatalf("reopened editor: picker = %v, idx = %d, value = %q", m.templateOpen, m.templateIdx, m.editor.Value())
	}
}
