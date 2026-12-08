package ui

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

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
	if m.screen != screenConfirmSend || cmd != nil {
		t.Fatalf("screen = %v, cmd = %v, want confirm screen and no dispatch", m.screen, cmd)
	}
	if !strings.Contains(m.pending.sessionID, "claude-1") {
		t.Errorf("pending session = %q, want claude-1", m.pending.sessionID)
	}
	next, cmd = m.Update(tea.KeyPressMsg{Code: 'y', Text: "y"})
	m = next.(*model)
	if m.screen != screenSending || cmd == nil {
		t.Fatalf("screen = %v, cmd = %v, want sending after confirmation", m.screen, cmd)
	}
	if m.result.harness != "claude" || !strings.Contains(m.result.session, "claude-1") {
		t.Errorf("sent to %q / %q, want claude / claude-1", m.result.harness, m.result.session)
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
	if m.screen != screenConfirmSend || cmd != nil {
		t.Fatalf("screen = %v, status = %q, cmd = %v, want confirm screen", m.screen, m.status, cmd)
	}
	if m.pending.sessionID != "manual-42" {
		t.Errorf("pending session = %q, want manual-42", m.pending.sessionID)
	}
	next, cmd = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter, Text: "\r"})
	m = next.(*model)
	if m.screen != screenSending {
		t.Fatalf("screen = %v, status = %q", m.screen, m.status)
	}
	if cmd == nil {
		t.Fatal("no send command returned after confirmation")
	}
	if m.result.harness != "codex" || !strings.Contains(m.result.session, "manual-42") {
		t.Errorf("sent to %q / %q, want codex / manual-42", m.result.harness, m.result.session)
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
			fields := strings.Fields(c.title)
			if len(fields) > 1 {
				// The unified picker prefixes each row with its agent icon.
				titles = append(titles, strings.TrimPrefix(c.title, fields[0]+" "))
			} else {
				titles = append(titles, c.title)
			}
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

	m = typeFilter(m, "longident")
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
	want := make([]string, 0, len(agent.Detected())+2)
	for range agent.Detected() {
		want = append(want, "＋ New session")
	}
	want = append(want, "fix auth bug", "add docs")
	if got := visibleSessionTitles(m); !reflect.DeepEqual(got, want) {
		t.Fatalf("visible = %v, want %v", got, want)
	}

	m = send(m, tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.screen != screenReview {
		t.Errorf("screen = %v, want review after second escape", m.screen)
	}
}

func TestSessionFilterBackspaceAndQuitKey(t *testing.T) {
	m := sessionPicker(t,
		agent.Session{ID: "ses_aaa", Title: "fix auth bug", UpdatedAt: time.Now()},
	)

	m = typeFilter(m, "authq")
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

func TestSessionFilterStartsWithSlashAndManualIDNeedsEmptyFilter(t *testing.T) {
	m := sessionPicker(t,
		agent.Session{ID: "ses_aaa", Title: "fix auth bug"},
		agent.Session{ID: "ses_bbb", Title: "add docs"},
	)

	m = send(m, tea.KeyPressMsg{Code: '/', Text: "/"})
	if m.sessionFilter != "" || m.screen != screenSession {
		t.Fatalf("slash: filter = %q, screen = %v", m.sessionFilter, m.screen)
	}
	m = press(m, 'i')
	if m.screen != screenSession || m.sessionFilter != "i" {
		t.Fatalf("i with filter active: screen = %v, filter = %q", m.screen, m.sessionFilter)
	}
	m = press(m, 's')
	if m.sessionFilter != "is" {
		t.Fatalf("active filter did not accept a bound key: %q", m.sessionFilter)
	}

	m = send(m, tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.sessionFilter != "" {
		t.Fatalf("filter not cleared: %q", m.sessionFilter)
	}
	m = press(m, 'i')
	if m.screen != screenSessionID {
		t.Fatalf("i with empty filter: screen = %v, want session ID input", m.screen)
	}
}

func TestSessionFooterDescribesFilterAndManualID(t *testing.T) {
	m := sessionPicker(t)
	hints := m.footerHints()
	for _, want := range []string{"/", "type to filter", "i manual ID"} {
		if !strings.Contains(hints, want) {
			t.Fatalf("session footer missing %q: %s", want, hints)
		}
	}
}

func TestSessionDisplaysStripControlCharacters(t *testing.T) {
	evil := "ses_\x1b]52;c;payload\x07"
	m := sessionPicker(t, agent.Session{ID: evil, Title: "fix \x1b[31mauth"})
	m.buildSessionItems()
	for _, item := range m.sessionList.Items() {
		c := item.(choice)
		for _, field := range []string{c.title, c.desc} {
			if strings.ContainsAny(field, "\x1b\x07") {
				t.Fatalf("session row kept a control character: %q", field)
			}
		}
	}
	if got := sessionTitle(evil); strings.ContainsAny(got, "\x1b\x07") {
		t.Fatalf("manual session label kept a control character: %q", got)
	}
}
