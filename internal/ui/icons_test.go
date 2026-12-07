package ui

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/HuntedRaven7/nitpick/internal/agent"
	"github.com/HuntedRaven7/nitpick/internal/diffx"
	"github.com/HuntedRaven7/nitpick/internal/gitx"
	"github.com/HuntedRaven7/nitpick/internal/review"
)

func TestAsciiIconsInHeaderAndSessionPicker(t *testing.T) {
	fakeAgentsOnPath(t, "claude")
	t.Setenv("NITPICK_ICONS", "ascii")
	root := t.TempDir()
	var saved review.Review
	saved.Add(review.NewComment("a.txt", 2, "why?"))
	m := New(root, filepath.Join(root, "review.json"), saved, false, gitx.WorkingTree, "")

	header := ansi.Strip(m.headerView())
	if !strings.Contains(header, "[CL] "+agent.Claude{}.Name()) {
		t.Errorf("header = %q, want ASCII badge", header)
	}

	m = send(m, diffLoadedMsg{diff: diffx.Parse(uiSampleDiff)})
	m = press(m, 's')
	assertIconRow(t, m, agent.Claude{})
	assertAsciiSessionRows(t, m)

	m = send(m, sessionsLoadedMsg{sessions: []agent.Session{
		{ID: "claude-1", Title: "Fix parser", AgentID: "claude"},
	}})
	assertIconRow(t, m, agent.Claude{})
	assertAsciiSessionRows(t, m)
}

func assertAsciiSessionRows(t *testing.T, m *model) {
	t.Helper()
	rows := m.sessionList.Items()
	if len(rows) == 0 {
		t.Fatal("no session rows")
	}
	for _, item := range rows {
		c, ok := item.(choice)
		if !ok {
			continue
		}
		title := c.title
		if len(title) < 4 || title[0] != '[' || title[3] != ']' {
			t.Errorf("row title = %q, want a leading ASCII badge", title)
			continue
		}
		for _, r := range title[1:3] {
			if r < 'A' || r > 'Z' {
				t.Errorf("row title = %q, want an uppercase ASCII badge", title)
			}
		}
	}
}
