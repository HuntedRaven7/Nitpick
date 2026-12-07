package ui

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/HuntedRaven7/nitpick/internal/gitx"
	"github.com/HuntedRaven7/nitpick/internal/review"
)

func watchRepo(t *testing.T) (string, *model) {
	t.Helper()
	root := t.TempDir()
	for _, args := range [][]string{
		{"init", "-q"},
		{"config", "user.email", "t@e.com"},
		{"config", "user.name", "T"},
	} {
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	writeActionFile(t, root, "a.txt", "a1\na2\na3\n")
	writeActionFile(t, root, "b.txt", "b1\nb2\nb3\n")
	gitAction(t, root, "add", "a.txt", "b.txt")
	gitAction(t, root, "commit", "-qm", "init")

	m := New(root, filepath.Join(root, "review.json"), review.Review{}, true, gitx.WorkingTree, "")
	m.width, m.height = 120, 40
	m.watchInterval = time.Millisecond
	return root, m
}

func toggleWatch(t *testing.T, m *model) tea.Cmd {
	t.Helper()
	next, cmd := sendWithCmd(m, tea.KeyPressMsg{Code: 't', Text: "t"})
	if next != m {
		t.Fatal("toggle returned a different model")
	}
	return cmd
}

// watchPoll runs one tick/load/apply cycle and returns the command that arms
// the next tick.
func watchPoll(t *testing.T, m *model, tick tea.Cmd) tea.Cmd {
	t.Helper()
	msg := tick()
	wm, ok := msg.(watchTickMsg)
	if !ok {
		t.Fatalf("tick produced %T, want watchTickMsg", msg)
	}
	_, load := sendWithCmd(m, wm)
	if load == nil {
		t.Fatal("watch tick produced no load command")
	}
	loaded := load()
	dm, ok := loaded.(diffLoadedMsg)
	if !ok {
		t.Fatalf("watch load produced %T, want diffLoadedMsg", loaded)
	}
	_, next := sendWithCmd(m, dm)
	return next
}

func watchCursorText(m *model) string {
	lines := m.currentLines()
	if m.lineIdx < 0 || m.lineIdx >= len(lines) {
		return ""
	}
	return lines[m.lineIdx].Content
}

func cursorFile(m *model) string {
	f, ok := m.currentFile()
	if !ok {
		return ""
	}
	return f.Path
}

func TestWatchToggleStartsAndStopsPolling(t *testing.T) {
	root, m := watchRepo(t)
	writeActionFile(t, root, "a.txt", "a1\nA2\na3\n")
	loadActionDiff(t, m)

	start := toggleWatch(t, m)
	if !m.watch || start == nil {
		t.Fatalf("toggle on: watch=%v cmd=%v", m.watch, start)
	}
	if m.fileFilter != "" {
		t.Fatalf("t started a file filter: %q", m.fileFilter)
	}
	if !strings.Contains(m.status, "watch on") {
		t.Fatalf("status = %q, want watch hint", m.status)
	}

	msg := start()
	wm, ok := msg.(watchTickMsg)
	if !ok || wm.seq != m.watchSeq {
		t.Fatalf("tick = %+v, want watchTickMsg{seq:%d}", msg, m.watchSeq)
	}
	_, load := sendWithCmd(m, wm)
	if load == nil {
		t.Fatal("watch tick produced no load command")
	}

	// Toggling off invalidates a load that was already in flight.
	if stop := toggleWatch(t, m); stop != nil {
		t.Fatal("toggle off returned a command")
	}
	if m.watch {
		t.Fatal("watch still on after toggle")
	}
	loaded := load().(diffLoadedMsg)
	_, next := sendWithCmd(m, loaded)
	if next != nil {
		t.Fatal("stale load armed another tick after watch was turned off")
	}
	if strings.Contains(m.status, "watch on") {
		t.Fatalf("status = %q, want watch off", m.status)
	}
}

func TestWatchReloadPreservesCursorAndFile(t *testing.T) {
	root, m := watchRepo(t)
	writeActionFile(t, root, "a.txt", "a1\nA2\na3\n")
	writeActionFile(t, root, "b.txt", "b1\nB2\nb3\n")
	loadActionDiff(t, m)

	m.changeFile(1)
	if got := cursorFile(m); got != "b.txt" {
		t.Fatalf("selected file = %q, want b.txt", got)
	}
	if got := watchCursorText(m); got != "B2" {
		t.Fatalf("cursor line = %q, want B2", got)
	}
	rawBefore := m.diffRaw

	next := toggleWatch(t, m)
	// Only a.txt changes; the selected line in b.txt still exists.
	writeActionFile(t, root, "a.txt", "a1\nA2\nA3\na4\n")
	next = watchPoll(t, m, next)

	if got := cursorFile(m); got != "b.txt" {
		t.Fatalf("selected file after reload = %q, want b.txt", got)
	}
	if got := watchCursorText(m); got != "B2" {
		t.Fatalf("cursor line after reload = %q, want B2", got)
	}
	if m.diffRaw == rawBefore {
		t.Fatal("diff fingerprint did not change")
	}
	if !strings.Contains(string(m.diffRaw), "+A3") {
		t.Fatalf("reloaded diff missing new line: %s", m.diffRaw)
	}
	if next == nil {
		t.Fatal("watch stopped after a reload")
	}
}

func TestWatchSkipsRefreshWhenDiffUnchanged(t *testing.T) {
	root, m := watchRepo(t)
	writeActionFile(t, root, "a.txt", "a1\nA2\na3\n")
	loadActionDiff(t, m)
	file, line, raw := cursorFile(m), watchCursorText(m), m.diffRaw

	next := toggleWatch(t, m)
	status := m.status
	for range 2 {
		next = watchPoll(t, m, next)
		if m.status != status {
			t.Fatalf("status changed on unchanged diff: %q -> %q", status, m.status)
		}
		if cursorFile(m) != file || watchCursorText(m) != line || m.diffRaw != raw {
			t.Fatal("unchanged diff moved the cursor or reset the diff")
		}
	}
	if next == nil {
		t.Fatal("watch stopped on unchanged diffs")
	}
}

func TestWatchFallsBackWhenSelectedFileDisappears(t *testing.T) {
	root, m := watchRepo(t)
	writeActionFile(t, root, "a.txt", "a1\nA2\na3\n")
	writeActionFile(t, root, "b.txt", "b1\nB2\nb3\n")
	loadActionDiff(t, m)
	m.changeFile(1)

	next := toggleWatch(t, m)
	// b.txt returns to HEAD, so the selected file is gone from the diff.
	writeActionFile(t, root, "b.txt", "b1\nb2\nb3\n")
	watchPoll(t, m, next)

	if got := cursorFile(m); got != "a.txt" {
		t.Fatalf("selected file = %q, want a.txt", got)
	}
	if got := watchCursorText(m); got != "A2" {
		t.Fatalf("cursor line = %q, want A2", got)
	}
}

func TestWatchStatusHint(t *testing.T) {
	_, m := watchRepo(t)
	loadActionDiff(t, m)
	if strings.Contains(m.View().Content, "WATCH ON") {
		t.Fatal("WATCH ON shown while watch is off")
	}
	if !strings.Contains(m.footerHints(), "t watch") {
		t.Fatal("footer does not mention the watch toggle")
	}
	toggleWatch(t, m)
	if !strings.Contains(m.View().Content, "WATCH ON") {
		t.Fatal("WATCH ON missing while watch is on")
	}
	toggleWatch(t, m)
	if strings.Contains(m.View().Content, "WATCH ON") {
		t.Fatal("WATCH ON shown after watch was turned off")
	}
}
