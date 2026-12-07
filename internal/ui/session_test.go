package ui

import (
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/HuntedRaven7/nitpick/internal/agent"
	"github.com/HuntedRaven7/nitpick/internal/gitx"
	"github.com/HuntedRaven7/nitpick/internal/review"
)

func TestManualSessionID(t *testing.T) {
	root := t.TempDir()
	var saved review.Review
	saved.Add(review.NewComment("a.txt", 2, "why?"))
	m := New(root, filepath.Join(root, "review.json"), saved, true, gitx.WorkingTree, "")
	m.screen = screenSession
	m.loading = false
	m.chosen = agent.Opencode{}

	m = press(m, 'i')
	if m.screen != screenSessionID {
		t.Fatalf("screen = %v, want session ID input", m.screen)
	}
	for _, r := range "ses_manual" {
		m = press(m, r)
	}
	m = send(m, tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.screen != screenDone {
		t.Fatalf("screen = %v, status = %q", m.screen, m.status)
	}
	if !strings.Contains(m.result.session, "ses_manual") {
		t.Errorf("session = %q", m.result.session)
	}
	if !strings.Contains(m.result.prompt, "why?") {
		t.Errorf("prompt = %q", m.result.prompt)
	}
}

func TestManualSessionIDEscape(t *testing.T) {
	root := t.TempDir()
	m := New(root, filepath.Join(root, "review.json"), review.Review{}, false, gitx.WorkingTree, "")
	m.screen = screenSession
	m.loading = false
	m.chosen = agent.Opencode{}
	m = press(m, 'i')
	m = send(m, tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.screen != screenSession {
		t.Errorf("screen = %v, want session picker", m.screen)
	}
}
