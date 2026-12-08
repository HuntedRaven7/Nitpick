package ui

import (
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/HuntedRaven7/nitpick/internal/agent"
	"github.com/HuntedRaven7/nitpick/internal/diffx"
	"github.com/HuntedRaven7/nitpick/internal/gitx"
	"github.com/HuntedRaven7/nitpick/internal/review"
)

// confirmModel walks the real path up to the confirmation: s, session loaded,
// selected. It stops before any dispatch command is produced.
func confirmModel(t *testing.T) *model {
	t.Helper()
	fakeAgentsOnPath(t, "claude")
	root := t.TempDir()
	var saved review.Review
	saved.Add(review.NewComment("a.txt", 2, "confirm-marker-body"))
	m := New(root, filepath.Join(root, "review.json"), saved, false, gitx.WorkingTree, "")
	m = send(m, diffLoadedMsg{diff: diffx.Parse(uiSampleDiff)})
	m.width, m.height = 100, 40
	m.resize()
	m = press(m, 's')
	m = send(m, sessionsLoadedMsg{sessions: []agent.Session{
		{ID: "claude-1", Title: "Fix parser", AgentID: "claude"},
	}})
	selectSessionRow(t, m, "Fix parser")
	next, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter, Text: "\r"})
	m = next.(*model)
	if m.screen != screenConfirmSend || cmd != nil {
		t.Fatalf("screen = %v, cmd = %v, want confirmation with no dispatch", m.screen, cmd)
	}
	return m
}

func TestConfirmShowsPromptAndTargetBeforeDispatch(t *testing.T) {
	m := confirmModel(t)
	view := m.render()
	for _, want := range []string{
		"Send these comments?",
		"Agent: claude",
		"Session: claude-1",
		"Prompt to send:",
		"confirm-marker-body",
		"a.txt:2",
		"y/enter send · esc cancel",
	} {
		if !strings.Contains(view, want) {
			t.Errorf("confirm view missing %q:\n%s", want, view)
		}
	}
	if m.result.harness != "" || m.result.session != "" || m.result.prompt != "" {
		t.Errorf("delivery recorded before confirmation: %#v", m.result)
	}
	if !strings.Contains(m.pending.prompt, "confirm-marker-body") {
		t.Errorf("pending prompt missing the comment: %q", m.pending.prompt)
	}
}

func TestConfirmShowsFullPrompt(t *testing.T) {
	fakeAgentsOnPath(t, "claude")
	root := t.TempDir()
	body := "first marker line\n"
	for i := 0; i < 40; i++ {
		body += "filler line\n"
	}
	body += "LAST MARKER LINE"
	var saved review.Review
	saved.Add(review.NewComment("a.txt", 2, body))
	m := New(root, filepath.Join(root, "review.json"), saved, false, gitx.WorkingTree, "")
	m = send(m, diffLoadedMsg{diff: diffx.Parse(uiSampleDiff)})
	m.width, m.height = 100, 20
	m.resize()
	m = press(m, 's')
	m = send(m, sessionsLoadedMsg{sessions: []agent.Session{
		{ID: "claude-1", Title: "Fix parser", AgentID: "claude"},
	}})
	selectSessionRow(t, m, "Fix parser")
	next, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter, Text: "\r"})
	m = next.(*model)

	if !strings.Contains(m.render(), "LAST MARKER LINE") {
		t.Error("confirm view clipped the end of the prompt")
	}
}

func TestConfirmCancelDoesNotDispatch(t *testing.T) {
	for _, tc := range []struct {
		name string
		msg  tea.KeyPressMsg
	}{
		{"escape", tea.KeyPressMsg{Code: tea.KeyEscape}},
		{"n", tea.KeyPressMsg{Code: 'n', Text: "n"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := confirmModel(t)
			next, cmd := m.Update(tc.msg)
			m = next.(*model)
			if cmd != nil {
				t.Fatalf("cancel returned a delivery command: %v", cmd)
			}
			if m.screen != screenReview || m.status != "send cancelled" {
				t.Fatalf("screen = %v, status = %q, want review / send cancelled", m.screen, m.status)
			}
			if m.pending != (pendingSend{}) {
				t.Errorf("pending delivery not cleared: %#v", m.pending)
			}
			if m.result != (sendResultMsg{}) {
				t.Errorf("delivery recorded after cancel: %#v", m.result)
			}
		})
	}
}

func TestConfirmKeyDispatchesOnce(t *testing.T) {
	for _, tc := range []struct {
		name string
		msg  tea.KeyPressMsg
	}{
		{"y", tea.KeyPressMsg{Code: 'y', Text: "y"}},
		{"enter", tea.KeyPressMsg{Code: tea.KeyEnter, Text: "\r"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := confirmModel(t)
			next, cmd := m.Update(tc.msg)
			m = next.(*model)
			if cmd == nil {
				t.Fatal("confirmation returned no delivery command")
			}
			if m.screen != screenSending {
				t.Fatalf("screen = %v, want screenSending", m.screen)
			}
			if m.result.harness != "claude" || !strings.Contains(m.result.session, "claude-1") {
				t.Errorf("result = %#v, want claude / claude-1", m.result)
			}
			if m.pending != (pendingSend{}) {
				t.Errorf("pending delivery not cleared after send: %#v", m.pending)
			}
		})
	}
}

func TestManualSessionIDWarningDoesNotBlockSend(t *testing.T) {
	fakeAgentsOnPath(t, "claude")
	root := t.TempDir()
	var saved review.Review
	saved.Add(review.NewComment("a.txt", 2, "manual warning"))
	m := New(root, filepath.Join(root, "review.json"), saved, false, gitx.WorkingTree, "")
	m = send(m, diffLoadedMsg{diff: diffx.Parse(uiSampleDiff)})
	m = press(m, 's')
	m.width, m.height = 100, 30
	m.resize()
	m = send(m, sessionsLoadedMsg{sessions: []agent.Session{{ID: "claude-1", Title: "Fix parser", AgentID: "claude"}}})
	m = press(m, 'i')
	for _, r := range "manual-42" {
		m = press(m, r)
	}
	m = send(m, tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.screen != screenConfirmSend {
		t.Fatalf("screen = %v, want confirmation", m.screen)
	}
	view := m.render()
	if !strings.Contains(view, "not among discovered") || !strings.Contains(view, "manual-42") {
		t.Fatalf("confirm view missing manual-session warning:\n%s", view)
	}

	m, cmd := sendWithCmd(m, tea.KeyPressMsg{Code: 'y', Text: "y"})
	if cmd == nil || m.screen != screenSending {
		t.Fatalf("warning blocked delivery: cmd = %v, screen = %v", cmd, m.screen)
	}
}
