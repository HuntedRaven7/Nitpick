package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/HuntedRaven7/nitpick/internal/agent"
	"github.com/HuntedRaven7/nitpick/internal/diffx"
	"github.com/HuntedRaven7/nitpick/internal/gitx"
	"github.com/HuntedRaven7/nitpick/internal/review"
)

func TestConfiguredTemplatesDrivePicker(t *testing.T) {
	m := New(t.TempDir(), "/tmp/review.json", review.Review{}, true, gitx.WorkingTree, "")
	m = send(m, tea.WindowSizeMsg{Width: 120, Height: 40})
	m.loading = false
	m = send(m, diffLoadedMsg{diff: diffx.Parse(uiSampleDiff)})
	m.SetTemplates([]review.Template{{Label: "ask why", Body: "Why did you do this?"}})
	m = press(m, 'c')
	m = send(m, tea.KeyPressMsg{Code: 't', Mod: tea.ModCtrl})
	view := ansi.Strip(m.render())
	if !strings.Contains(view, "ask why") {
		t.Fatalf("configured template missing from picker:\n%s", view)
	}
}

func TestDefaultAgentPreselected(t *testing.T) {
	m := New(t.TempDir(), "/tmp/review.json", review.Review{}, true, gitx.WorkingTree, "")
	m.SetDefaultAgent("claude")
	m = send(m, sessionsLoadedMsg{sessions: []agent.Session{
		{ID: "one", Title: "one", AgentID: "opencode"},
		{ID: "two", Title: "two", AgentID: "claude"},
	}})
	item, ok := m.sessionList.SelectedItem().(choice)
	if !ok || item.agentID != "claude" {
		t.Fatalf("selected = %+v", m.sessionList.SelectedItem())
	}
}
