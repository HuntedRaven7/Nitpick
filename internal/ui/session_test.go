package ui

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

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

func sessionPicker(t *testing.T, sessions ...agent.Session) *model {
	t.Helper()
	root := t.TempDir()
	m := New(root, filepath.Join(root, "review.json"), review.Review{}, true, gitx.WorkingTree, "")
	m.screen = screenSession
	m.loading = false
	m.chosen = agent.Opencode{}
	m.sessions = sessions
	m.buildSessionItems()
	return m
}

func visibleSessionTitles(m *model) []string {
	var titles []string
	for _, item := range m.sessionList.VisibleItems() {
		if c, ok := item.(choice); ok {
			titles = append(titles, c.title)
		}
	}
	return titles
}

func typeFilter(m *model, text string) *model {
	for _, r := range text {
		m = send(m, tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	return m
}

func TestSessionFilterByTitle(t *testing.T) {
	m := sessionPicker(t,
		agent.Session{ID: "ses_aaa", Title: "fix auth bug", UpdatedAt: time.Now()},
		agent.Session{ID: "ses_bbb", Title: "add docs", UpdatedAt: time.Now()},
	)

	m = typeFilter(m, "FIX")
	if got := visibleSessionTitles(m); !reflect.DeepEqual(got, []string{"fix auth bug"}) {
		t.Fatalf("visible = %v, want only the matching title", got)
	}
	m = send(m, tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.screen != screenDone {
		t.Fatalf("screen = %v, status = %q", m.screen, m.status)
	}
	if !strings.Contains(m.result.session, "ses_aaa") || strings.Contains(m.result.session, "ses_bbb") {
		t.Errorf("sent to %q, want the highlighted match", m.result.session)
	}
}

func TestSessionFilterByID(t *testing.T) {
	m := sessionPicker(t,
		agent.Session{ID: "ses_longidentifier123", Title: "unrelated title", UpdatedAt: time.Now()},
		agent.Session{ID: "ses_other", Title: "another", UpdatedAt: time.Now()},
	)

	m = typeFilter(m, "identifier")
	if got := visibleSessionTitles(m); !reflect.DeepEqual(got, []string{"unrelated title"}) {
		t.Fatalf("visible = %v, want the session whose full ID matches", got)
	}
}

func TestSessionFilterEscapeClears(t *testing.T) {
	m := sessionPicker(t,
		agent.Session{ID: "ses_aaa", Title: "fix auth bug", UpdatedAt: time.Now()},
		agent.Session{ID: "ses_bbb", Title: "add docs", UpdatedAt: time.Now()},
	)

	m = typeFilter(m, "zzz")
	if got := visibleSessionTitles(m); len(got) != 0 {
		t.Fatalf("visible = %v, want no matches", got)
	}

	m = send(m, tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.screen != screenSession {
		t.Fatalf("screen = %v, want session picker after clearing filter", m.screen)
	}
	if got := visibleSessionTitles(m); !reflect.DeepEqual(got, []string{"＋ New session", "fix auth bug", "add docs"}) {
		t.Fatalf("visible = %v, want all sessions restored", got)
	}

	m = send(m, tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.screen != screenHarness {
		t.Errorf("screen = %v, want harness after second escape", m.screen)
	}
}

func TestSessionFilterBackspaceAndQuitKey(t *testing.T) {
	m := sessionPicker(t,
		agent.Session{ID: "ses_aaa", Title: "fix auth bug", UpdatedAt: time.Now()},
	)

	m = typeFilter(m, "fixq")
	if got := visibleSessionTitles(m); len(got) != 0 {
		t.Fatalf("visible = %v, want no matches", got)
	}
	m = send(m, tea.KeyPressMsg{Code: tea.KeyBackspace})
	if got := visibleSessionTitles(m); !reflect.DeepEqual(got, []string{"fix auth bug"}) {
		t.Fatalf("visible = %v, want the match restored after backspace", got)
	}

	next, cmd := m.Update(tea.KeyPressMsg{Code: 'q', Text: "q"})
	m = next.(*model)
	if cmd != nil {
		t.Fatal("q while filtering returned a quit command")
	}
	if got := visibleSessionTitles(m); len(got) != 0 {
		t.Errorf("visible = %v, want q appended to the active filter", got)
	}
}
