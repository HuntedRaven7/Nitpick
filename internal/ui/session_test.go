package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/HuntedRaven7/nitpick/internal/agent"
	"github.com/HuntedRaven7/nitpick/internal/diffx"
	"github.com/HuntedRaven7/nitpick/internal/gitx"
	"github.com/HuntedRaven7/nitpick/internal/review"
)

func fakeAgentsOnPath(t *testing.T, names ...string) {
	t.Helper()
	bin := t.TempDir()
	for _, name := range names {
		if err := os.WriteFile(filepath.Join(bin, name), nil, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin)
}

func selectSessionRow(t *testing.T, m *model, title string) {
	t.Helper()
	for i, item := range m.sessionList.Items() {
		if strings.Contains(item.(choice).title, title) {
			m.sessionList.Select(i)
			return
		}
	}
	t.Fatalf("no session row containing %q", title)
}

func TestUnifiedSessionPicker(t *testing.T) {
	fakeAgentsOnPath(t, "claude", "codex")
	root := t.TempDir()
	var saved review.Review
	saved.Add(review.NewComment("a.txt", 2, "why?"))
	m := New(root, filepath.Join(root, "review.json"), saved, false, gitx.WorkingTree, "")
	m = send(m, diffLoadedMsg{diff: diffx.Parse(uiSampleDiff)})

	m = press(m, 's')
	if m.screen != screenSession {
		t.Fatalf("screen after s = %v, want the session list", m.screen)
	}
	assertIconRow(t, m, agent.Claude{})
	assertIconRow(t, m, agent.Codex{})

	m = send(m, sessionsLoadedMsg{sessions: []agent.Session{
		{ID: "claude-1", Title: "Fix parser", AgentID: "claude"},
		{ID: "codex-9", Title: "Add tests", AgentID: "codex"},
	}})
	if m.screen != screenSession {
		t.Fatalf("screen after load = %v, want the session list", m.screen)
	}
	selectSessionRow(t, m, "Fix parser")
	next, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter, Text: "\r"})
	m = next.(*model)
	if m.chosen == nil || m.chosen.ID() != "claude" {
		t.Fatalf("chosen = %v, want claude", m.chosen)
	}
	if cmd == nil {
		t.Fatal("selecting a session produced no send command")
	}
	result, ok := cmd().(sendResultMsg)
	if !ok {
		t.Fatalf("send command returned %T", cmd())
	}
	if result.harness != "claude" || !strings.Contains(result.session, "claude-1") {
		t.Errorf("sent to %q / %q, want claude / claude-1", result.harness, result.session)
	}
}

func assertIconRow(t *testing.T, m *model, h agent.Harness) {
	t.Helper()
	for _, item := range m.sessionList.Items() {
		if strings.Contains(item.(choice).title, h.Icon()) {
			return
		}
	}
	t.Errorf("no row with %s icon in the session list", h.Name())
}

func TestManualSessionIDUsesHighlightedAgent(t *testing.T) {
	fakeAgentsOnPath(t, "claude", "codex")
	root := t.TempDir()
	var saved review.Review
	saved.Add(review.NewComment("a.txt", 2, "why?"))
	m := New(root, filepath.Join(root, "review.json"), saved, false, gitx.WorkingTree, "")
	m = send(m, diffLoadedMsg{diff: diffx.Parse(uiSampleDiff)})

	m = press(m, 's')
	m = send(m, sessionsLoadedMsg{sessions: []agent.Session{
		{ID: "codex-9", Title: "Add tests", AgentID: "codex"},
	}})
	selectSessionRow(t, m, "Add tests")

	m = press(m, 'i')
	if m.screen != screenSessionID {
		t.Fatalf("screen after i = %v, want session ID input", m.screen)
	}
	if m.chosen == nil || m.chosen.ID() != "codex" {
		t.Fatalf("chosen = %v, want codex from the highlighted row", m.chosen)
	}
	for _, r := range "manual-42" {
		m = press(m, r)
	}
	next, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter, Text: "\r"})
	m = next.(*model)
	if m.screen != screenSending {
		t.Fatalf("screen = %v, status = %q", m.screen, m.status)
	}
	result, ok := cmd().(sendResultMsg)
	if !ok {
		t.Fatalf("send command returned %T", cmd())
	}
	if result.harness != "codex" || !strings.Contains(result.session, "manual-42") {
		t.Errorf("sent to %q / %q, want codex / manual-42", result.harness, result.session)
	}
}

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
