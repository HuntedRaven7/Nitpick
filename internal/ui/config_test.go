package ui

import (
	"os"
	"slices"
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

func sessionChoiceIDs(m *model) []string {
	var ids []string
	for _, item := range m.sessionList.Items() {
		if c, ok := item.(choice); ok && c.id != "" {
			ids = append(ids, c.id)
		}
	}
	return ids
}

func TestFavoritesLeadPicker(t *testing.T) {
	m := New(t.TempDir(), "/tmp/review.json", review.Review{}, true, gitx.WorkingTree, "")
	m.SetFavorites([]string{"claude/fav-2", "opencode/fav-1"})
	m = send(m, sessionsLoadedMsg{sessions: []agent.Session{
		{ID: "plain", Title: "plain", AgentID: "opencode"},
		{ID: "fav-1", Title: "fav one", AgentID: "opencode"},
		{ID: "fav-2", Title: "fav two", AgentID: "claude"},
	}})
	want := []string{"fav-2", "fav-1", "plain"}
	if got := sessionChoiceIDs(m); !slices.Equal(got, want) {
		t.Fatalf("picker order = %v, want %v", got, want)
	}
}

func TestRememberLastUsedPreselects(t *testing.T) {
	root := t.TempDir()
	if err := review.SaveLastUsed(root, "claude", "two"); err != nil {
		t.Fatal(err)
	}
	m := New(root, "/tmp/review.json", review.Review{}, true, gitx.WorkingTree, "")
	m.SetRememberLastUsed(true)
	m = send(m, sessionsLoadedMsg{sessions: []agent.Session{
		{ID: "one", Title: "one", AgentID: "opencode"},
		{ID: "two", Title: "two", AgentID: "claude"},
	}})
	item, ok := m.sessionList.SelectedItem().(choice)
	if !ok || item.agentID != "claude" || item.id != "two" {
		t.Fatalf("selected = %+v", m.sessionList.SelectedItem())
	}
}

func TestRememberLastUsedDisabledDoesNotPreselect(t *testing.T) {
	root := t.TempDir()
	if err := review.SaveLastUsed(root, "claude", "two"); err != nil {
		t.Fatal(err)
	}
	m := New(root, "/tmp/review.json", review.Review{}, true, gitx.WorkingTree, "")
	m = send(m, sessionsLoadedMsg{sessions: []agent.Session{
		{ID: "one", Title: "one", AgentID: "opencode"},
		{ID: "two", Title: "two", AgentID: "claude"},
	}})
	if item, ok := m.sessionList.SelectedItem().(choice); ok && item.id == "two" {
		t.Fatal("disabled opt-in still preselected the saved session")
	}
}

func TestRememberLastUsedStoresSelectedSession(t *testing.T) {
	root := t.TempDir()
	m := New(root, "/tmp/review.json", review.Review{}, true, gitx.WorkingTree, "")
	m.SetRememberLastUsed(true)
	m = send(m, sessionsLoadedMsg{sessions: []agent.Session{
		{ID: "one", Title: "one", AgentID: "opencode"},
		{ID: "two", Title: "two", AgentID: "claude"},
	}})
	m.loading = false
	found := false
	for i, item := range m.sessionList.Items() {
		if c, ok := item.(choice); ok && c.id == "two" {
			m.sessionList.Select(i)
			found = true
			break
		}
	}
	if !found {
		t.Fatal("target session missing from picker")
	}
	m = send(m, tea.KeyPressMsg{Code: tea.KeyEnter, Text: "\r"})
	last, err := review.LoadLastUsed(root)
	if err != nil || last.AgentID != "claude" || last.SessionID != "two" {
		t.Fatalf("last used = %+v, %v", last, err)
	}
}

func TestRememberLastUsedDisabledDoesNotStore(t *testing.T) {
	root := t.TempDir()
	m := New(root, "/tmp/review.json", review.Review{}, true, gitx.WorkingTree, "")
	m = send(m, sessionsLoadedMsg{sessions: []agent.Session{
		{ID: "one", Title: "one", AgentID: "opencode"},
	}})
	m.loading = false
	m = send(m, tea.KeyPressMsg{Code: tea.KeyEnter, Text: "\r"})
	if _, err := os.Stat(review.LastUsedPath(root)); !os.IsNotExist(err) {
		t.Fatalf("disabled opt-in wrote local state: %v", err)
	}
}
