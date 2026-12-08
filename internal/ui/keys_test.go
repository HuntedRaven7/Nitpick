package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/HuntedRaven7/nitpick/internal/agent"
	"github.com/HuntedRaven7/nitpick/internal/config"
)

func keyTestModel(t *testing.T, overrides map[string]string) *model {
	t.Helper()
	m := helpTestModel(t)
	if err := m.SetKeys(overrides); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestConfiguredKeyRunsReviewCommand(t *testing.T) {
	m := keyTestModel(t, map[string]string{config.ActionAddComment: "x"})
	m = press(m, 'x')
	if !m.editing {
		t.Fatal("configured key did not open the comment editor")
	}

	m = keyTestModel(t, map[string]string{config.ActionAddComment: "x"})
	m = press(m, 'c')
	if m.editing || m.fileFilter != "c" {
		t.Fatalf("freed key: editing = %v, filter = %q", m.editing, m.fileFilter)
	}
}

func TestUnsetActionsKeepDefaults(t *testing.T) {
	m := keyTestModel(t, map[string]string{config.ActionSend: "x"})
	m = press(m, 'c')
	if !m.editing {
		t.Fatal("default comment key stopped working after an unrelated override")
	}
}

func TestConfiguredQuitKey(t *testing.T) {
	m := keyTestModel(t, map[string]string{config.ActionQuit: "Q"})
	_, cmd := sendWithCmd(m, tea.KeyPressMsg{Code: 'Q', Text: "Q"})
	if cmd == nil {
		t.Fatal("configured quit key did not quit")
	}
}

func TestConfiguredKeysInFooterAndHelp(t *testing.T) {
	m := keyTestModel(t, map[string]string{
		config.ActionSend: "x",
		config.ActionQuit: "Q",
	})
	hints := m.footerHints()
	help := press(m, '?').View().Content
	for _, want := range []string{"x send", "Q quit"} {
		if !strings.Contains(hints, want) {
			t.Fatalf("footer hints missing %q: %s", want, hints)
		}
		if !strings.Contains(help, want) {
			t.Fatalf("help overlay missing %q", want)
		}
	}
}

func TestNewerKeysInFooterAndHelp(t *testing.T) {
	m := helpTestModel(t)
	hints := m.footerHints()
	help := press(m, '?').View().Content
	for _, want := range []string{"t watch", "E editor", "X export", "C copy", "S side-by-side"} {
		if !strings.Contains(hints, want) {
			t.Fatalf("footer hints missing %q: %s", want, hints)
		}
		if !strings.Contains(help, want) {
			t.Fatalf("help overlay missing %q: %s", want, help)
		}
	}
}

func TestSetKeysReportsConflictWithoutApplying(t *testing.T) {
	m := helpTestModel(t)
	err := m.SetKeys(map[string]string{config.ActionSend: "x", config.ActionDrafts: "x"})
	if err == nil {
		t.Fatal("conflicting bindings were accepted")
	}
	if m.keys.Key(config.ActionSend) != "s" {
		t.Fatalf("conflicting bindings changed send to %q", m.keys.Key(config.ActionSend))
	}
}

func TestConfiguredMoveKeyDrivesPickerLists(t *testing.T) {
	m := keyTestModel(t, map[string]string{config.ActionMoveDown: "x"})
	m.screen = screenSource
	m = send(m, tea.KeyPressMsg{Code: 'x', Text: "x"})
	if m.sourceList.Index() != 1 {
		t.Fatalf("source picker index = %d, want 1 after the configured move key", m.sourceList.Index())
	}

	m = keyTestModel(t, map[string]string{config.ActionMoveDown: "x"})
	m.sessions = []agent.Session{{ID: "ses_1", Title: "first"}, {ID: "ses_2", Title: "second"}}
	m.buildSessionItems()
	m.screen = screenSession
	m = send(m, tea.KeyPressMsg{Code: 'x', Text: "x"})
	if m.sessionList.Index() != 1 {
		t.Fatalf("session picker index = %d, want 1 after the configured move key", m.sessionList.Index())
	}
	if m.sessionFilter != "" {
		t.Fatalf("configured move key started a filter: %q", m.sessionFilter)
	}
}
