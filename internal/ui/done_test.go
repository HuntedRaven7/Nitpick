package ui

import (
	"os"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/HuntedRaven7/nitpick/internal/review"
)

func doneMarkerReview() review.Review {
	r := review.Review{}
	r.Add(review.Comment{ID: "a", File: "a.txt", Line: 2, Body: "check the guard"})
	r.Add(review.Comment{ID: "b", File: "b.txt", Line: 5, Body: "handle the error"})
	return r
}

// deliverDoneMarkers streams a fake agent's output to completion and returns
// the model as it transitions out of the sending screen.
func deliverDoneMarkers(t *testing.T, script string, saved review.Review) *model {
	t.Helper()
	m := streamingModel(t, script)
	m.review = saved

	var cmd tea.Cmd
	m, cmd = sendWithCmd(m, tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.screen != screenSending || cmd == nil {
		t.Fatalf("screen = %v, cmd = %v, want a started delivery", m.screen, cmd)
	}
	started, ok := cmd().(sendStartedMsg)
	if !ok || started.err != nil {
		t.Fatalf("start = %#v, err = %v", started, started.err)
	}
	m, cmd = sendWithCmd(m, started)
	for {
		msg := cmd()
		if line, ok := msg.(streamLineMsg); ok {
			m, cmd = sendWithCmd(m, line)
			continue
		}
		if done, ok := msg.(streamDoneMsg); ok {
			m, _ = sendWithCmd(m, done)
			return m
		}
		t.Fatalf("unexpected message %T", msg)
	}
}

func TestDoneMarkersOfferResolutionThenResolve(t *testing.T) {
	script := "#!/bin/sh\nprintf '[1] done\\n[2] fixed\\n'\n"
	m := deliverDoneMarkers(t, script, doneMarkerReview())

	if m.screen != screenResolve {
		t.Fatalf("screen = %v, want screenResolve", m.screen)
	}
	if len(m.pendingResolve) != 2 {
		t.Fatalf("pendingResolve = %d threads, want 2", len(m.pendingResolve))
	}
	view := ansi.Strip(m.render())
	if !strings.Contains(view, "Agent marked 2 thread(s) done") {
		t.Fatalf("resolve view missing offer: %s", view)
	}
	if got := len(review.Unresolved(m.review)); got != 2 {
		t.Fatalf("threads resolved silently before confirmation: %d left", got)
	}

	m = send(m, tea.KeyPressMsg{Code: 'y'})
	if m.screen != screenDone || len(review.Unresolved(m.review)) != 0 {
		t.Fatalf("after confirm: screen = %v, unresolved = %d", m.screen, len(review.Unresolved(m.review)))
	}
	saved, err := review.Load(m.draftPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(review.Unresolved(saved)) != 0 {
		t.Fatalf("saved draft kept unresolved threads: %+v", saved)
	}
}

func TestDoneMarkersOfferCanBeDeclined(t *testing.T) {
	script := "#!/bin/sh\nprintf 'Done: [1]\\n[2] declined\\n'\n"
	m := deliverDoneMarkers(t, script, doneMarkerReview())

	if m.screen != screenResolve || len(m.pendingResolve) != 1 {
		t.Fatalf("screen = %v, pending = %d, want screenResolve and 1", m.screen, len(m.pendingResolve))
	}
	m = send(m, tea.KeyPressMsg{Code: 'n'})
	if m.screen != screenDone {
		t.Fatalf("screen = %v, want screenDone", m.screen)
	}
	if got := len(review.Unresolved(m.review)); got != 2 {
		t.Fatalf("unresolved threads = %d, want 2", got)
	}
	if _, err := os.Stat(m.draftPath); !os.IsNotExist(err) {
		t.Fatalf("declined offer wrote a draft: %v", err)
	}
}

func TestDoneMarkersSkipAlreadyResolvedThreads(t *testing.T) {
	script := "#!/bin/sh\nprintf '[1] done\\n[2] done\\n'\n"
	saved := doneMarkerReview()
	saved.SetResolved("a", true)
	m := deliverDoneMarkers(t, script, saved)

	if m.screen != screenResolve || len(m.pendingResolve) != 1 || m.pendingResolve[0].ID != "b" {
		t.Fatalf("screen = %v, pending = %+v, want only thread b", m.screen, m.pendingResolve)
	}
}

func TestNoDoneMarkersKeepsExistingSummary(t *testing.T) {
	script := "#!/bin/sh\nprintf 'working on [1] and [2]\\n'\n"
	m := deliverDoneMarkers(t, script, doneMarkerReview())

	if m.screen != screenDone || m.status != "comments sent" {
		t.Fatalf("screen = %v, status = %q, want plain summary", m.screen, m.status)
	}
	if got := len(review.Unresolved(m.review)); got != 2 {
		t.Fatalf("unresolved threads = %d, want 2", got)
	}
}
