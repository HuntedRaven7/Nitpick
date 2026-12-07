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

func helpTestModel(t *testing.T) *model {
	t.Helper()
	root := t.TempDir()
	m := New(root, filepath.Join(root, "review.json"), review.Review{}, false, gitx.WorkingTree, "")
	m = send(m, diffLoadedMsg{diff: diffx.Parse(uiSampleDiff)})
	m.width, m.height = 100, 30
	m.resize()
	return m
}

func TestHelpOverlayOpenAndClose(t *testing.T) {
	m := helpTestModel(t)
	m = press(m, '?')
	if !m.showHelp {
		t.Fatal("? did not open help")
	}
	view := m.View().Content
	if !strings.Contains(view, "Keyboard help") || !strings.Contains(view, "any key or esc close") {
		t.Fatalf("help overlay missing title or close hint: %q", view)
	}

	next, cmd := sendWithCmd(m, tea.KeyPressMsg{Code: 'q', Text: "q"})
	if cmd != nil {
		t.Fatal("a key while help was open returned a command")
	}
	if next.showHelp || next.screen != screenReview {
		t.Fatalf("q should only close help, got showHelp=%v screen=%v", next.showHelp, next.screen)
	}

	m = press(m, '?')
	m = send(m, tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.showHelp {
		t.Fatal("esc did not close help")
	}
}

func TestHelpOverlayUsesFooterHints(t *testing.T) {
	for _, tc := range []struct {
		name     string
		screen   screen
		fileView bool
		want     string
	}{
		{name: "diff", screen: screenReview, want: "ctrl+d/u half page"},
		{name: "file", screen: screenReview, fileView: true, want: "esc back to diff"},
		{name: "session", screen: screenSession, want: "enter send"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := helpTestModel(t)
			m.screen = tc.screen
			m.fileView = tc.fileView
			hints := m.footerHints()
			m = press(m, '?')
			view := m.View().Content
			for _, hint := range strings.Split(hints, " · ") {
				if !strings.Contains(view, hint) {
					t.Errorf("help overlay missing footer hint %q", hint)
				}
			}
			if !strings.Contains(view, tc.want) {
				t.Errorf("help overlay missing %q", tc.want)
			}
		})
	}
}

func TestHelpKeyTypesWhileEditing(t *testing.T) {
	m := helpTestModel(t)
	m.editing = true
	m.editor.Focus()
	m = press(m, '?')
	if m.showHelp {
		t.Fatal("? opened help while editing")
	}
	if !strings.Contains(m.editor.Value(), "?") {
		t.Fatal("? was not typed into the comment editor")
	}
}
