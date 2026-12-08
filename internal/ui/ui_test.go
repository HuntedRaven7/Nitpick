package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/HuntedRaven7/nitpick/internal/agent"
	"github.com/HuntedRaven7/nitpick/internal/diffx"
	"github.com/HuntedRaven7/nitpick/internal/gitx"
	"github.com/HuntedRaven7/nitpick/internal/review"
)

const uiSampleDiff = `diff --git a/a.txt b/a.txt
--- a/a.txt
+++ b/a.txt
@@ -1 +1,2 @@
 hello
+world
`

const fileViewDiff = `diff --git a/a.txt b/a.txt
--- a/a.txt
+++ b/a.txt
@@ -1,2 +1,3 @@
 one
+two
 three
`

func send(m *model, msg tea.Msg) *model {
	next, _ := m.Update(msg)
	return next.(*model)
}

func press(m *model, key rune) *model {
	k := tea.KeyPressMsg{Code: key, Text: string(key)}
	return send(m, k)
}

func sendWithCmd(m *model, msg tea.Msg) (*model, tea.Cmd) {
	next, cmd := m.Update(msg)
	return next.(*model), cmd
}

// pickAndConfirm selects the highlighted session, then presses the send
// confirmation key. The two presses are kept distinct on purpose: dispatch
// must not happen at selection.
func pickAndConfirm(t *testing.T, m *model) (*model, tea.Cmd) {
	t.Helper()
	m, cmd := sendWithCmd(m, tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.screen != screenConfirmSend || cmd != nil {
		t.Fatalf("after selection: screen = %v, cmd = %v, want confirm screen and no dispatch", m.screen, cmd)
	}
	return sendWithCmd(m, tea.KeyPressMsg{Code: 'y', Text: "y"})
}

func streamingModel(t *testing.T, script string) *model {
	t.Helper()
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "opencode"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	root := t.TempDir()
	m := New(root, filepath.Join(root, "review.json"), review.Review{}, false, gitx.WorkingTree, "")
	m = send(m, diffLoadedMsg{diff: diffx.Parse(uiSampleDiff)})
	m.width, m.height = 100, 30
	m.resize()
	m.chosen = agent.Opencode{}
	m.sessionList.SetItems([]list.Item{choice{title: "ses_1", desc: "ses_1 · Jan 2", id: "ses_1"}})
	m.screen = screenSession
	return m
}

func TestDeliveryStreamsOutputThenSummarizes(t *testing.T) {
	m := streamingModel(t, "#!/bin/sh\nprintf 'working line\\n'\nprintf 'finished line\\n'\n")

	m, cmd := pickAndConfirm(t, m)
	if m.screen != screenSending {
		t.Fatalf("screen = %v, want screenSending", m.screen)
	}
	if cmd == nil {
		t.Fatal("no delivery command returned")
	}
	started, ok := cmd().(sendStartedMsg)
	if !ok || started.err != nil {
		t.Fatalf("start = %#v, err = %v", started, started.err)
	}

	m, cmd = sendWithCmd(m, started)
	for _, want := range []string{"working line", "finished line"} {
		msg := cmd()
		line, ok := msg.(streamLineMsg)
		if !ok {
			t.Fatalf("message = %T, want streamLineMsg", msg)
		}
		m, cmd = sendWithCmd(m, line)
		if !strings.Contains(m.render(), want) {
			t.Errorf("streamed view is missing %q: %s", want, m.render())
		}
	}

	msg := cmd()
	if _, ok := msg.(streamDoneMsg); !ok {
		t.Fatalf("message = %T, want streamDoneMsg", msg)
	}
	m, _ = sendWithCmd(m, msg)
	if m.screen != screenDone || m.result.err != nil {
		t.Fatalf("screen = %v, err = %v", m.screen, m.result.err)
	}
	if m.status != "comments sent" || !strings.Contains(m.render(), "finished line") {
		t.Fatalf("summary = %q, view = %s", m.status, m.render())
	}

	m = press(m, tea.KeyEnter)
	if m.screen != screenReview || m.status != "comments sent" {
		t.Fatalf("after return: screen = %v, status = %q", m.screen, m.status)
	}
}

func TestDeliveryStreamsFailureThenSummarizes(t *testing.T) {
	m := streamingModel(t, "#!/bin/sh\nprintf 'agent failed\\n' >&2\nexit 1\n")

	m, cmd := pickAndConfirm(t, m)
	started := cmd().(sendStartedMsg)
	m, cmd = sendWithCmd(m, started)
	for {
		msg := cmd()
		if _, ok := msg.(streamLineMsg); ok {
			m, cmd = sendWithCmd(m, msg)
			continue
		}
		if _, ok := msg.(streamDoneMsg); !ok {
			t.Fatalf("message = %T, want streamDoneMsg", msg)
		}
		m, _ = sendWithCmd(m, msg)
		break
	}
	if m.screen != screenDone || m.result.err == nil {
		t.Fatalf("screen = %v, err = %v", m.screen, m.result.err)
	}
	if m.status != "delivery failed" || !strings.Contains(m.render(), "Delivery failed") {
		t.Fatalf("summary = %q, view = %s", m.status, m.render())
	}

	m = press(m, tea.KeyEnter)
	if m.screen != screenReview || m.status != "delivery failed" {
		t.Fatalf("after return: screen = %v, status = %q", m.screen, m.status)
	}
}

func TestCommentFlow(t *testing.T) {
	root := t.TempDir()
	m := New(root, filepath.Join(root, "review.json"), review.Review{}, true, gitx.WorkingTree, "")
	m = send(m, diffLoadedMsg{diff: diffx.Parse(uiSampleDiff)})
	if m.screen != screenReview {
		t.Fatalf("screen = %v", m.screen)
	}

	m = press(m, 'c')
	if !m.editing {
		t.Fatal("editor did not open")
	}
	for _, r := range "why?" {
		m = press(m, r)
	}
	m = send(m, tea.KeyPressMsg{Code: tea.KeyEnter})
	if len(m.review.Comments) != 1 {
		t.Fatalf("comments = %+v; value=%q", m.review.Comments, m.editor.Value())
	}
	if m.review.Comments[0].Body != "why?" {
		t.Errorf("body = %q", m.review.Comments[0].Body)
	}
}

func TestSendDryRunShowsPrompt(t *testing.T) {
	root := t.TempDir()
	var saved review.Review
	saved.Add(review.NewComment("a.txt", 2, "why?"))
	m := New(root, filepath.Join(root, "review.json"), saved, true, gitx.WorkingTree, "")
	m = send(m, diffLoadedMsg{diff: diffx.Parse(uiSampleDiff)})
	m = press(m, 's')
	if m.screen != screenDone {
		t.Fatalf("screen = %v, status = %q", m.screen, m.status)
	}
	if m.result.prompt == "" {
		t.Error("empty prompt")
	}
}

func TestFileViewCommentFlow(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("one\ntwo\nthree\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	m := New(root, filepath.Join(root, "review.json"), review.Review{}, true, gitx.WorkingTree, "")
	m = send(m, tea.WindowSizeMsg{Width: 120, Height: 40})
	m = send(m, diffLoadedMsg{diff: diffx.Parse(fileViewDiff)})

	m = send(m, tea.KeyPressMsg{Code: tea.KeyEnter})
	if !m.fileView || len(m.fileLines) != 3 {
		t.Fatalf("file view = %v, lines = %v", m.fileView, m.fileLines)
	}
	m = press(m, 'j')
	m = press(m, 'j')
	if m.fileLineIdx != 2 {
		t.Fatalf("fileLineIdx = %d, want 2", m.fileLineIdx)
	}
	m = press(m, 'c')
	if !m.editing {
		t.Fatal("editor did not open in file view")
	}
	for _, r := range "why line 3?" {
		m = press(m, r)
	}
	m = send(m, tea.KeyPressMsg{Code: tea.KeyEnter})
	if len(m.review.Comments) != 1 {
		t.Fatalf("comments = %+v", m.review.Comments)
	}
	c := m.review.Comments[0]
	if c.File != "a.txt" || c.Line != 3 || c.LineContent != "three" {
		t.Errorf("comment = %+v", c)
	}
	m = send(m, tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.fileView {
		t.Error("esc did not return to diff")
	}
	prompt := review.Format(m.review, m.diff, m.repoName)
	if !strings.Contains(prompt, "three") {
		t.Errorf("prompt missing source line context:\n%s", prompt)
	}
}

func TestFileViewSwitchesFiles(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"a.txt", "b.txt"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("first\nsecond\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	diff := diffx.Parse(`diff --git a/a.txt b/a.txt
--- a/a.txt
+++ b/a.txt
@@ -1 +1 @@
 first
diff --git a/b.txt b/b.txt
--- a/b.txt
+++ b/b.txt
@@ -1 +1 @@
 first
`)
	m := New(root, filepath.Join(root, "review.json"), review.Review{}, false, gitx.WorkingTree, "")
	m = send(m, tea.WindowSizeMsg{Width: 120, Height: 40})
	m = send(m, diffLoadedMsg{diff: diff})
	m = send(m, tea.KeyPressMsg{Code: tea.KeyEnter})
	m = press(m, 'n')
	if !m.fileView || m.diff.Files[m.fileIdx].Path != "b.txt" {
		t.Fatalf("file view = %v, path = %s", m.fileView, m.diff.Files[m.fileIdx].Path)
	}
	if !strings.Contains(m.vp.GetContent(), "second") {
		t.Errorf("pane did not repaint for new file: %q", m.vp.GetContent())
	}
}

func TestVimScrollKeys(t *testing.T) {
	var b strings.Builder
	b.WriteString("diff --git a/long.txt b/long.txt\n--- a/long.txt\n+++ b/long.txt\n@@ -1,60 +1,60 @@\n")
	for i := 1; i <= 60; i++ {
		fmt.Fprintf(&b, "+line %d\n", i)
	}
	m := New(t.TempDir(), "/tmp/review.json", review.Review{}, false, gitx.WorkingTree, "")
	m.width, m.height = 120, 30
	m.resize()
	m = send(m, diffLoadedMsg{diff: diffx.Parse(b.String())})
	total := len(m.currentLines())

	m = press(m, 'g')
	if m.lineIdx != 0 {
		t.Errorf("g: lineIdx = %d, want 0", m.lineIdx)
	}
	m = press(m, 'G')
	if m.lineIdx != total-1 {
		t.Errorf("G: lineIdx = %d, want %d", m.lineIdx, total-1)
	}
	m = press(m, 'g')
	m = send(m, tea.KeyPressMsg{Code: 'd', Mod: tea.ModCtrl})
	if m.lineIdx <= 0 || m.lineIdx >= total-1 {
		t.Errorf("ctrl+d: lineIdx = %d", m.lineIdx)
	}
	m = send(m, tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
	if m.lineIdx != 0 {
		t.Errorf("ctrl+u: lineIdx = %d, want 0", m.lineIdx)
	}
}

func TestResolveAllRequiresConfirmation(t *testing.T) {
	root := t.TempDir()
	draftPath := filepath.Join(root, "review.json")
	saved := review.Review{}
	saved.Add(review.NewComment("a.txt", 2, "first thread"))
	saved.Add(review.NewComment("a.txt", 3, "second thread"))
	m := New(root, draftPath, saved, true, gitx.WorkingTree, "")
	m = send(m, diffLoadedMsg{diff: diffx.Parse(uiSampleDiff)})

	// V asks first; declining leaves every thread open.
	m = press(m, 'V')
	if m.screen != screenConfirmResolveAll {
		t.Fatalf("screen = %v, want resolve-all confirmation", m.screen)
	}
	m = press(m, 'n')
	if m.screen != screenReview {
		t.Fatalf("screen = %v, want review after cancel", m.screen)
	}
	if got := len(review.Unresolved(m.review)); got != 2 {
		t.Fatalf("unresolved after cancel = %d, want 2", got)
	}

	// Confirming resolves everything, keeps the threads visible, and persists.
	m = press(m, 'V')
	m = press(m, 'y')
	if m.screen != screenReview {
		t.Fatalf("screen = %v, want review after confirm", m.screen)
	}
	if got := len(review.Unresolved(m.review)); got != 0 {
		t.Fatalf("unresolved after confirm = %d, want 0", got)
	}
	if view := ansi.Strip(m.commentsView()); !strings.Contains(view, "✓ resolved") ||
		!strings.Contains(view, "first thread") || !strings.Contains(view, "second thread") {
		t.Errorf("resolved threads not visible: %q", view)
	}
	loaded, err := review.Load(draftPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := len(review.Unresolved(loaded)); got != 0 {
		t.Fatalf("saved draft has %d unresolved threads, want 0", got)
	}

	// The same formatting beginSend uses leaves resolved threads out.
	prompt := review.Format(m.review, m.diff, m.repoName)
	for _, body := range []string{"first thread", "second thread"} {
		if strings.Contains(prompt, body) {
			t.Errorf("resolved thread %q delivered to agent:\n%s", body, prompt)
		}
	}
}

func TestResolveAllWithNoThreadsDoesNotConfirm(t *testing.T) {
	m := New(t.TempDir(), filepath.Join(t.TempDir(), "review.json"), review.Review{}, true, gitx.WorkingTree, "")
	m = send(m, diffLoadedMsg{diff: diffx.Parse(uiSampleDiff)})
	m = press(m, 'V')
	if m.screen != screenReview {
		t.Fatalf("screen = %v, want review with no threads", m.screen)
	}
}

func TestReplyAndResolveFlow(t *testing.T) {
	root := t.TempDir()
	m := New(root, filepath.Join(root, "review.json"), review.Review{}, true, gitx.WorkingTree, "")
	m = send(m, diffLoadedMsg{diff: diffx.Parse(uiSampleDiff)})

	typeInto := func(text string) {
		for _, r := range text {
			m = press(m, r)
		}
		m = send(m, tea.KeyPressMsg{Code: tea.KeyEnter})
	}

	m = press(m, 'c')
	typeInto("please fix")
	m = press(m, 'r')
	if !m.editing || m.replyID == "" || m.editor.Value() != "" {
		t.Fatalf("reply editor not open: editing=%v replyID=%q value=%q", m.editing, m.replyID, m.editor.Value())
	}
	typeInto("on it")
	replies := m.review.Comments[0].Replies
	if len(replies) != 1 || replies[0].Body != "on it" {
		t.Fatalf("replies = %+v", replies)
	}
	if view := ansi.Strip(m.commentsView()); !strings.Contains(view, "↳ on it") {
		t.Errorf("reply missing from comments pane: %q", view)
	}

	m = press(m, 'k')
	m = press(m, 'c')
	typeInto("done item")
	m = press(m, 'v')
	if !m.review.Comments[1].Resolved {
		t.Fatal("thread not resolved")
	}
	if view := ansi.Strip(m.commentsView()); !strings.Contains(view, "✓ resolved") {
		t.Errorf("resolved state not visible: %q", view)
	}

	m = press(m, 'j')
	m = press(m, 's')
	if m.screen != screenDone {
		t.Fatalf("screen = %v, status = %q", m.screen, m.status)
	}
	prompt := m.result.prompt
	if !strings.Contains(prompt, "please fix") || !strings.Contains(prompt, "Reply: on it") {
		t.Errorf("prompt missing unresolved thread:\n%s", prompt)
	}
	if strings.Contains(prompt, "done item") {
		t.Errorf("resolved thread delivered to agent:\n%s", prompt)
	}

	// Return from the done screen before reopening the resolved thread.
	m = send(m, tea.KeyPressMsg{Code: tea.KeyEnter})
	m = press(m, 'k')
	m = press(m, 'v')
	if m.review.Comments[1].Resolved {
		t.Fatal("thread not reopened")
	}
}

func pressShift(m *model, upper rune) *model {
	lower := []rune(strings.ToLower(string(upper)))[0]
	return send(m, tea.KeyPressMsg{Code: lower, Mod: tea.ModShift, Text: string(upper)})
}

func TestShiftedPrintableKeysReachTextInputs(t *testing.T) {
	m := helpTestModel(t)
	m.screen, m.source = screenRef, gitx.PR
	m = pressShift(m, 'X')
	if m.refBuf != "X" {
		t.Fatalf("PR ref = %q, want X", m.refBuf)
	}

	m = helpTestModel(t)
	m.screen = screenSessionID
	m = pressShift(m, 'Q')
	if m.sessionIDBuf != "Q" {
		t.Fatalf("session ID = %q, want Q", m.sessionIDBuf)
	}

	m = helpTestModel(t)
	m.screen = screenDraftName
	m = pressShift(m, 'Z')
	if m.draftNameBuf != "Z" {
		t.Fatalf("draft name = %q, want Z", m.draftNameBuf)
	}

	m = helpTestModel(t)
	m = press(m, '/')
	m = pressShift(m, 'Y')
	if m.searchBuf != "/Y" {
		t.Fatalf("search = %q, want /Y", m.searchBuf)
	}

	m = sessionPicker(t, agent.Session{ID: "ses_1", Title: "fix auth bug"})
	m = pressShift(m, 'F')
	if m.sessionFilter != "F" {
		t.Fatalf("session filter = %q, want F", m.sessionFilter)
	}

	m = helpTestModel(t)
	m = pressShift(m, 'Y')
	if m.fileFilter != "Y" {
		t.Fatalf("file filter = %q, want Y", m.fileFilter)
	}
}

func TestBlankPRSelectorStaysBlank(t *testing.T) {
	m := helpTestModel(t)
	m.screen, m.source = screenRef, gitx.PR
	m = send(m, tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.refBuf != "" {
		t.Fatalf("PR selector = %q, want blank for the current branch", m.refBuf)
	}

	m = helpTestModel(t)
	m.screen, m.source = screenRef, gitx.Ref
	m = send(m, tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.refBuf != "main" {
		t.Fatalf("ref selector = %q, want main", m.refBuf)
	}
}

func TestFileViewFooterDoesNotAdvertiseOpenFile(t *testing.T) {
	m := helpTestModel(t)
	m.fileView = true
	if strings.Contains(m.footerHints(), "enter open file") {
		t.Fatalf("file-view footer advertises enter open file: %s", m.footerHints())
	}

	m.fileView = false
	if !strings.Contains(m.footerHints(), "enter open file") {
		t.Fatalf("diff footer lost enter open file: %s", m.footerHints())
	}
}

func TestToggleResolveReportsNewState(t *testing.T) {
	m := helpTestModel(t)
	m.review.Add(review.NewComment("a.txt", 2, "toggle me"))
	m.lineIdx = 1

	m = press(m, 'v')
	if !m.review.Comments[0].Resolved || m.status != "thread resolved" {
		t.Fatalf("resolved = %v, status = %q", m.review.Comments[0].Resolved, m.status)
	}
	m = press(m, 'v')
	if m.review.Comments[0].Resolved || m.status != "thread reopened" {
		t.Fatalf("resolved = %v, status = %q after toggle back", m.review.Comments[0].Resolved, m.status)
	}
}

func TestBeginSendWithoutUnresolvedThreads(t *testing.T) {
	m := helpTestModel(t)
	m = press(m, 's')
	if m.screen != screenReview || m.loading {
		t.Fatalf("screen = %v, loading = %v; send started with no threads", m.screen, m.loading)
	}
	if !strings.Contains(m.status, "no unresolved comments to send") {
		t.Fatalf("status = %q", m.status)
	}
}

func TestSessionLoadEmptyAndFailed(t *testing.T) {
	m := helpTestModel(t)
	m = press(m, 's')
	m = send(m, sessionsLoadedMsg{})
	if m.screen != screenSession || !strings.Contains(m.status, "no sessions found") {
		t.Fatalf("empty load: screen = %v, status = %q", m.screen, m.status)
	}

	m = send(m, sessionsLoadedMsg{err: fmt.Errorf("session discovery failed")})
	if m.screen != screenReview || m.status != "session discovery failed" {
		t.Fatalf("failed load: screen = %v, status = %q", m.screen, m.status)
	}
}

func TestDeletedAndBinaryFileViews(t *testing.T) {
	m := New(t.TempDir(), filepath.Join(t.TempDir(), "review.json"), review.Review{}, false, gitx.WorkingTree, "")
	m = send(m, diffLoadedMsg{diff: diffx.Parse(uiSampleDiff)})
	m = send(m, tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.fileView || !strings.Contains(m.status, "cannot open a.txt") {
		t.Fatalf("deleted file: fileView = %v, status = %q", m.fileView, m.status)
	}

	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "logo.png"), []byte{0, 1, 255}, 0o600); err != nil {
		t.Fatal(err)
	}
	m = New(root, filepath.Join(root, "review.json"), review.Review{}, false, gitx.WorkingTree, "")
	m = send(m, diffLoadedMsg{diff: diffx.Parse("diff --git a/logo.png b/logo.png\nBinary files a/logo.png and b/logo.png differ\n")})
	if !m.diff.Files[0].Binary {
		t.Fatal("test diff was not parsed as binary")
	}
	m = send(m, tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.fileView || !strings.Contains(m.status, "binary") {
		t.Fatalf("binary file: fileView = %v, status = %q", m.fileView, m.status)
	}
}

func TestCleanWorktreeKeysReportNoTargets(t *testing.T) {
	m := New(t.TempDir(), filepath.Join(t.TempDir(), "review.json"), review.Review{}, false, gitx.WorkingTree, "")
	m = send(m, diffLoadedMsg{diff: diffx.Parse("")})

	m = press(m, 's')
	if !strings.Contains(m.status, "no unresolved comments to send") {
		t.Fatalf("s status = %q", m.status)
	}
	m = pressShift(m, 'X')
	if !strings.Contains(m.status, "no unresolved comments to export") {
		t.Fatalf("X status = %q", m.status)
	}
	m = press(m, 'a')
	if m.status != "no file selected" || m.screen != screenReview {
		t.Fatalf("a status = %q, screen = %v", m.status, m.screen)
	}
}

func TestCancelInFlightDeliveryKeepsThreadsUnresolved(t *testing.T) {
	m := streamingModel(t, "#!/bin/sh\nprintf 'working line\\n'\nexec sleep 20\n")
	m.review.Add(review.NewComment("a.txt", 2, "still open"))
	m, cmd := pickAndConfirm(t, m)
	started, ok := cmd().(sendStartedMsg)
	if !ok || started.err != nil {
		t.Fatalf("start = %#v", started)
	}
	m, cmd = sendWithCmd(m, started)
	line, ok := cmd().(streamLineMsg)
	if !ok {
		t.Fatal("slow agent did not stream a line")
	}
	m, _ = sendWithCmd(m, line)

	m, _ = sendWithCmd(m, tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.screen != screenReview || m.status != "send cancelled" || m.stream != nil {
		t.Fatalf("after esc: screen = %v, status = %q, stream = %v", m.screen, m.status, m.stream)
	}
	m, _ = sendWithCmd(m, streamDoneMsg{seq: started.seq})
	if m.screen != screenReview || m.status != "send cancelled" {
		t.Fatalf("late stream done changed the screen: %v / %q", m.screen, m.status)
	}
	if len(review.Unresolved(m.review)) != 1 {
		t.Fatalf("cancelled delivery resolved threads: %+v", m.review.Comments)
	}
}

func TestStaleDeliveryMessagesDoNotAffectNewDelivery(t *testing.T) {
	m := streamingModel(t, "#!/bin/sh\nprintf 'first line\\n'\n")

	m, cmd := pickAndConfirm(t, m)
	msg := cmd()
	stale, ok := msg.(sendStartedMsg)
	if !ok || stale.err != nil {
		t.Fatalf("first start = %#v", msg)
	}
	m, cmd = sendWithCmd(m, stale)
	msg = cmd()
	if _, ok := msg.(streamLineMsg); !ok {
		t.Fatalf("first stream = %#v", msg)
	}

	m, _ = sendWithCmd(m, tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.screen != screenReview || m.status != "send cancelled" {
		t.Fatalf("after esc: screen = %v, status = %q", m.screen, m.status)
	}
	m.screen = screenSession

	m, cmd = pickAndConfirm(t, m)
	msg = cmd()
	current, ok := msg.(sendStartedMsg)
	if !ok || current.err != nil {
		t.Fatalf("second start = %#v", msg)
	}
	m, cmd = sendWithCmd(m, current)

	m, _ = sendWithCmd(m, stale)
	m, _ = sendWithCmd(m, streamDoneMsg{seq: stale.seq})
	if m.screen != screenSending || m.status != "streaming from opencode…" {
		t.Fatalf("stale message took over second delivery: screen = %v, status = %q", m.screen, m.status)
	}

	msg = cmd()
	if line, ok := msg.(streamLineMsg); !ok || line.line != "first line\n" {
		t.Fatalf("second stream = %#v", msg)
	}
	m, cmd = sendWithCmd(m, msg)
	msg = cmd()
	if done, ok := msg.(streamDoneMsg); !ok || done.err != nil {
		t.Fatalf("second done = %#v", msg)
	}
	m, _ = sendWithCmd(m, msg)
	if m.screen != screenDone || m.status != "comments sent" {
		t.Fatalf("second delivery did not finish cleanly: screen = %v, status = %q", m.screen, m.status)
	}
}

func TestStaleStreamLineCannotResolveNewDeliveryThread(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "second-run")
	script := fmt.Sprintf("#!/bin/sh\nif [ -e %q ]; then printf 'second line only\\n'; else : > %q; printf '[1] done\\n'; fi\n", marker, marker)
	m := streamingModel(t, script)
	m.review = doneMarkerReview()

	m, cmd := pickAndConfirm(t, m)
	started, ok := cmd().(sendStartedMsg)
	if !ok || started.err != nil {
		t.Fatalf("first start = %#v", started)
	}
	m, cmd = sendWithCmd(m, started)
	stale, ok := cmd().(streamLineMsg)
	if !ok || stale.line != "[1] done\n" {
		t.Fatalf("first stream = %#v", stale)
	}

	m, _ = sendWithCmd(m, tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.screen != screenReview || m.status != "send cancelled" {
		t.Fatalf("after esc: screen = %v, status = %q", m.screen, m.status)
	}
	m.screen = screenSession

	m, cmd = pickAndConfirm(t, m)
	started, ok = cmd().(sendStartedMsg)
	if !ok || started.err != nil {
		t.Fatalf("second start = %#v", started)
	}
	m, cmd = sendWithCmd(m, started)

	// A line from the cancelled delivery arrives while the second streams.
	m, _ = sendWithCmd(m, stale)
	msg := cmd()
	line, ok := msg.(streamLineMsg)
	if !ok || line.line != "second line only\n" {
		t.Fatalf("second stream = %#v", msg)
	}
	m, cmd = sendWithCmd(m, line)
	msg = cmd()
	done, ok := msg.(streamDoneMsg)
	if !ok || done.err != nil {
		t.Fatalf("second done = %#v", msg)
	}
	m, _ = sendWithCmd(m, done)

	if m.streamOutput != "second line only\n" {
		t.Errorf("second delivery output = %q, want only its own line", m.streamOutput)
	}
	if m.screen != screenDone || len(m.pendingResolve) != 0 {
		t.Fatalf("stale line offered a resolution: screen = %v, pending = %+v", m.screen, m.pendingResolve)
	}
	m = press(m, 'y')
	if got := len(review.Unresolved(m.review)); got != 2 {
		t.Errorf("unresolved threads = %d after y, want 2", got)
	}
	if _, err := os.Stat(m.draftPath); !os.IsNotExist(err) {
		t.Errorf("stale resolution wrote a draft: %v", err)
	}
}
