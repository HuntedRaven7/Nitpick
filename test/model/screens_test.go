// Package model verifies the abstract screen state machine that
// internal/ui/update.go implements. It does not drive the terminal; it checks
// reachability and escape properties of the transition table itself.
package model

import "testing"

type screen int

const (
	worktree screen = iota
	source
	ref
	review
	fileView
	session
	sessionID
	confirmSend
	sending
	done
	fileAction
	confirmDiscard
	draft
	draftName
	help
	quit
	invalid
)

var names = map[screen]string{
	worktree: "worktree", source: "source", ref: "ref", review: "review",
	fileView: "fileView", session: "session", sessionID: "sessionID",
	confirmSend: "confirmSend", sending: "sending", done: "done",
	fileAction: "fileAction", confirmDiscard: "confirmDiscard",
	draft: "draft", draftName: "draftName", help: "help", quit: "quit", invalid: "invalid",
}

// step mirrors the screen cases in internal/ui/update.go: Update's global
// keys, updateReview, updateSource, updateSession, and the confirmation paths.
func step(s screen, key string) screen {
	if s == help && key != "ctrl+c" {
		return review // the overlay closes on any key
	}
	switch key {
	case "ctrl+c":
		return quit
	case "q":
		switch s {
		case ref, sessionID, draftName:
			return s
		default:
			return quit
		}
	case "esc":
		switch s {
		case ref:
			return source
		case fileView:
			return review
		case session:
			return review
		case sessionID:
			return session
		case confirmSend, fileAction, confirmDiscard, draft, draftName, help, done:
			return review
		default:
			return s
		}
	case "enter":
		switch s {
		case worktree:
			return source
		case source:
			return ref
		case ref:
			return review
		case review:
			return fileView
		case session:
			return confirmSend
		case confirmSend:
			return sending
		case fileAction:
			return review
		case draft:
			return review
		case draftName:
			return review
		case done:
			return review
		default:
			return s
		}
	case "s":
		if s == review || s == fileView {
			return session
		}
	case "c", "e", "d", "j", "k", "N", "p", "v", "w", "P":
		if s == review || s == fileView {
			return s
		}
	case "D":
		if s == review || s == fileView {
			return draft
		}
	case "a":
		if s == review || s == fileView {
			return fileAction
		}
	case "i":
		if s == session {
			return sessionID
		}
	case "n":
		if s == draft {
			return draftName
		}
	case "V":
		if s == review || s == fileView {
			return confirmDiscard
		}
	case "streamDone":
		if s == sending {
			return done
		}
	case "y":
		switch s {
		case confirmSend, confirmDiscard:
			return sending
		}
	case "?":
		if s == help {
			return review // any key closes the help overlay
		}
		if s != sessionID && s != draftName && s != ref {
			return help
		}
	}
	return s
}

var events = []string{"esc", "enter", "s", "c", "D", "a", "y", "?", "j", "q", "i", "n", "V", "streamDone"}

func reachable(roots ...screen) map[screen]bool {
	seen := map[screen]bool{}
	queue := append([]screen{}, roots...)
	for len(queue) > 0 {
		s := queue[0]
		queue = queue[1:]
		if seen[s] || s == invalid {
			continue
		}
		seen[s] = true
		for _, e := range events {
			next := step(s, e)
			if next == invalid {
				continue
			}
			if !seen[next] {
				queue = append(queue, next)
			}
		}
	}
	return seen
}

func TestAllScreensReachable(t *testing.T) {
	seen := reachable(worktree, source)
	for s := worktree; s < quit; s++ {
		if !seen[s] {
			t.Errorf("screen %s is unreachable", names[s])
		}
	}
}

func TestEveryScreenEscapesToReview(t *testing.T) {
	for s := worktree; s < invalid; s++ {
		cur := s
		for i := 0; i < 8 && cur != review && cur != quit; i++ {
			switch cur {
			case source, worktree, ref:
				cur = step(cur, "enter")
			case sending:
				cur = step(cur, "streamDone")
			default:
				cur = step(cur, "esc")
			}
		}
		if cur != review && cur != quit {
			t.Errorf("screen %s cannot reach review with esc/enter", names[s])
		}
	}
}

func TestTransitionsNeverEnterUnknownState(t *testing.T) {
	for s := worktree; s <= quit; s++ {
		for _, e := range events {
			if step(s, e) > invalid {
				t.Errorf("%s + %s left the model", names[s], e)
			}
		}
	}
}
