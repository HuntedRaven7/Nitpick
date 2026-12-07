package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"

	"github.com/HuntedRaven7/nitpick/internal/agent"
	"github.com/HuntedRaven7/nitpick/internal/diffx"
	"github.com/HuntedRaven7/nitpick/internal/gitx"
	"github.com/HuntedRaven7/nitpick/internal/review"
)

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.resize()
		return m, nil

	case diffLoadedMsg:
		m.loading = false
		if msg.err != nil {
			m.loadErr = msg.err
			m.status = msg.err.Error()
			return m, nil
		}
		m.diff = msg.diff
		m.loadErr = nil
		m.fileIdx = 0
		m.fileOffset = 0
		m.lineIdx = m.firstInterestingLine()
		m.fileView = false
		m.fileLines = nil
		m.fileLineIdx = 0
		m.screen = screenReview
		m.setDiffContent()
		m.status = fmt.Sprintf("reviewing %d changed file(s)", len(m.diff.Files))
		return m, nil

	case fileActionDoneMsg:
		m.loading = false
		m.screen = screenReview
		if msg.err != nil {
			m.status = fmt.Sprintf("%s failed: %v", msg.action.Label(), msg.err)
			return m, nil
		}
		m.status = fmt.Sprintf("%s %s", msg.action.Verb(), msg.path)
		m.loading = true
		return m, loadDiffCmd(m.repoRoot, m.source, m.refBuf)

	case sessionsLoadedMsg:
		if msg.err != nil {
			m.status = msg.err.Error()
			m.screen = screenHarness
			return m, nil
		}
		m.sessions = msg.sessions
		m.buildSessionItems()
		m.screen = screenSession
		m.status = fmt.Sprintf("%d session(s) for this repository", len(msg.sessions))
		if len(msg.sessions) == 0 {
			m.status = "no sessions found — press i to enter a session ID"
		}
		return m, nil

	case sendResultMsg:
		m.result = msg
		m.screen = screenDone
		if msg.err != nil {
			m.status = "delivery failed"
		} else {
			m.status = "comments sent"
		}
		return m, nil

	case tea.KeyPressMsg:
		// Keystroke keeps modifiers (String() drops them in v2).
		key := msg.Keystroke()
		// A PTY can deliver LF as ctrl+j; treat it as Enter everywhere.
		if key == "ctrl+j" {
			key = "enter"
		}

		if m.loading {
			if key == "q" || key == "ctrl+c" {
				return m, tea.Quit
			}
			return m, nil
		}

		if m.editing {
			switch key {
			case "enter", "ctrl+s":
				m.submitEditor()
				return m, nil
			case "esc":
				m.editing = false
				m.editor.Blur()
				m.status = "comment cancelled"
				return m, nil
			}
			var cmd tea.Cmd
			m.editor, cmd = m.editor.Update(msg)
			return m, cmd
		}

		if key == "ctrl+c" {
			return m, tea.Quit
		}
		if key == "q" && m.screen != screenSending && m.screen != screenRef && m.screen != screenSessionID {
			return m, tea.Quit
		}

		switch m.screen {
		case screenSource:
			return m.updateSource(msg, key)
		case screenRef:
			return m.updateRef(key)
		case screenReview:
			return m.updateReview(msg, key)
		case screenFileAction:
			return m.updateFileAction(msg, key)
		case screenConfirmDiscard:
			return m.updateConfirmDiscard(key)
		case screenHarness:
			return m.updateHarness(msg, key)
		case screenSession:
			return m.updateSession(msg, key)
		case screenSessionID:
			return m.updateSessionID(key)
		case screenDone:
			if key == "esc" || key == "enter" {
				m.screen = screenReview
				return m, nil
			}
		}
		return m, nil
	}
	return m, nil
}

func (m *model) updateSource(msg tea.KeyPressMsg, key string) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	m.sourceList, cmd = m.sourceList.Update(msg)
	if key == "enter" {
		item, ok := m.sourceList.SelectedItem().(choice)
		if !ok {
			return m, cmd
		}
		m.source = gitx.Source(item.id)
		if m.source == gitx.Ref {
			m.screen = screenRef
			m.status = "Type a ref, then Enter. Blank means main."
			return m, nil
		}
		m.status = "loading diff…"
		m.loading = true
		return m, loadDiffCmd(m.repoRoot, m.source, m.refBuf)
	}
	return m, cmd
}

func (m *model) updateRef(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "enter":
		if strings.TrimSpace(m.refBuf) == "" {
			m.refBuf = "main"
		}
		m.status = "loading diff…"
		m.loading = true
		return m, loadDiffCmd(m.repoRoot, gitx.Ref, m.refBuf)
	case "esc":
		m.screen = screenSource
		return m, nil
	case "backspace":
		r := []rune(m.refBuf)
		if len(r) > 0 {
			m.refBuf = string(r[:len(r)-1])
		}
		return m, nil
	}
	if text := keyText(key); text != "" {
		m.refBuf += text
	}
	return m, nil
}

// keyText extracts a printable character from a key press without letting
// special keys leak into the ref buffer.
func keyText(key string) string {
	if len(key) == 1 && key[0] >= ' ' && key[0] <= '~' {
		return key
	}
	return ""
}

func (m *model) updateReview(msg tea.KeyPressMsg, key string) (tea.Model, tea.Cmd) {
	switch key {
	case "j", "down":
		m.moveLine(1)
		return m, nil
	case "k", "up":
		m.moveLine(-1)
		return m, nil
	case "g":
		if m.fileView {
			m.fileLineIdx = 0
		} else {
			m.lineIdx = 0
		}
		m.refreshView()
		return m, nil
	case "G", "shift+g":
		if m.fileView {
			if len(m.fileLines) > 0 {
				m.fileLineIdx = len(m.fileLines) - 1
			}
		} else if lines := m.currentLines(); len(lines) > 0 {
			m.lineIdx = len(lines) - 1
		}
		m.refreshView()
		return m, nil
	case "enter":
		if !m.fileView {
			m.openFileView()
		}
		return m, nil
	case "esc":
		if m.fileView {
			m.closeFileView()
		}
		return m, nil
	case "ctrl+d":
		m.moveLine(max(1, m.vp.VisibleLineCount()/2))
		return m, nil
	case "ctrl+u":
		m.moveLine(-max(1, m.vp.VisibleLineCount()/2))
		return m, nil
	case "ctrl+f":
		m.moveLine(m.vp.VisibleLineCount())
		return m, nil
	case "ctrl+b":
		m.moveLine(-m.vp.VisibleLineCount())
		return m, nil
	case "n", "right":
		m.changeFile(1)
		return m, nil
	case "p", "left":
		m.changeFile(-1)
		return m, nil
	case "pgdown":
		m.moveLine(m.vp.VisibleLineCount())
		return m, nil
	case "pgup":
		m.moveLine(-m.vp.VisibleLineCount())
		return m, nil
	case "c":
		cmd := m.openEditor(true)
		return m, cmd
	case "e":
		cmd := m.openEditor(false)
		return m, cmd
	case "d":
		m.deleteAtCursor()
		return m, nil
	case "a":
		return m.openActionMenu()
	case "s":
		m.beginSend()
		return m, nil
	}
	var cmd tea.Cmd
	m.vp, cmd = m.vp.Update(msg)
	return m, cmd
}

func (m *model) openActionMenu() (tea.Model, tea.Cmd) {
	f, ok := m.currentFile()
	if !ok {
		m.status = "no file selected"
		return m, nil
	}
	m.pendingPath = f.Path
	m.actionList.Title = "Action for " + f.Path
	m.actionList.Select(0)
	m.screen = screenFileAction
	m.status = "choose an action for " + f.Path
	return m, nil
}

func (m *model) updateFileAction(msg tea.KeyPressMsg, key string) (tea.Model, tea.Cmd) {
	if key == "esc" {
		m.screen = screenReview
		return m, nil
	}
	var cmd tea.Cmd
	m.actionList, cmd = m.actionList.Update(msg)
	if key != "enter" {
		return m, cmd
	}
	item, ok := m.actionList.SelectedItem().(choice)
	if !ok {
		return m, cmd
	}
	action := gitx.FileAction(item.id)
	if action == gitx.DiscardFile {
		m.screen = screenConfirmDiscard
		m.status = fmt.Sprintf("discard %s? this cannot be undone", m.pendingPath)
		return m, nil
	}
	m.loading = true
	m.status = fmt.Sprintf("%s %s…", action.Verb(), m.pendingPath)
	return m, fileActionCmd(m.repoRoot, action, m.pendingPath)
}

// updateConfirmDiscard requires an explicit y. Enter, esc and n all cancel.
func (m *model) updateConfirmDiscard(key string) (tea.Model, tea.Cmd) {
	if key == "y" {
		m.loading = true
		m.status = fmt.Sprintf("discarding %s…", m.pendingPath)
		return m, fileActionCmd(m.repoRoot, gitx.DiscardFile, m.pendingPath)
	}
	if key == "esc" || key == "n" || key == "enter" {
		m.screen = screenReview
		m.status = "discard cancelled"
	}
	return m, nil
}

func (m *model) updateHarness(msg tea.KeyPressMsg, key string) (tea.Model, tea.Cmd) {
	if key == "esc" {
		m.screen = screenReview
		return m, nil
	}
	var cmd tea.Cmd
	m.harnessList, cmd = m.harnessList.Update(msg)
	if key == "enter" {
		item, ok := m.harnessList.SelectedItem().(choice)
		if !ok || item.id == "" {
			m.status = "no harness installed"
			return m, cmd
		}
		h, found := agent.ByID(item.id)
		if !found {
			m.status = "unknown harness " + item.id
			return m, cmd
		}
		m.chosen = h
		m.status = "loading sessions…"
		return m, loadSessionsCmd(h, m.repoRoot)
	}
	return m, cmd
}

func (m *model) updateSession(msg tea.KeyPressMsg, key string) (tea.Model, tea.Cmd) {
	if key == "esc" {
		m.screen = screenHarness
		return m, nil
	}
	if key == "i" {
		m.sessionIDBuf = ""
		m.screen = screenSessionID
		m.status = "type a session ID, then Enter"
		return m, nil
	}
	var cmd tea.Cmd
	m.sessionList, cmd = m.sessionList.Update(msg)
	if key == "enter" {
		item, ok := m.sessionList.SelectedItem().(choice)
		if !ok || m.chosen == nil {
			return m, cmd
		}
		prompt := review.Format(m.review, m.diff, m.repoName)
		if m.dryRun {
			m.result = sendResultMsg{harness: m.chosen.Name(), session: item.desc, prompt: prompt}
			m.screen = screenDone
			m.status = "dry run — nothing was sent"
			return m, nil
		}
		m.screen = screenSending
		m.status = "sending to " + m.chosen.Name() + "…"
		return m, sendCmd(m.chosen, m.repoRoot, item.id, prompt)
	}
	return m, cmd
}

func (m *model) updateSessionID(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "enter":
		id := strings.TrimSpace(m.sessionIDBuf)
		if id == "" {
			m.status = "no session ID entered"
			return m, nil
		}
		prompt := review.Format(m.review, m.diff, m.repoName)
		if m.dryRun {
			m.result = sendResultMsg{harness: m.chosen.Name(), session: sessionTitle(id), prompt: prompt}
			m.screen = screenDone
			m.status = "dry run — nothing was sent"
			return m, nil
		}
		m.screen = screenSending
		m.status = "sending to " + m.chosen.Name() + "…"
		return m, sendCmd(m.chosen, m.repoRoot, id, prompt)
	case "esc":
		m.screen = screenSession
		return m, nil
	case "backspace":
		r := []rune(m.sessionIDBuf)
		if len(r) > 0 {
			m.sessionIDBuf = string(r[:len(r)-1])
		}
		return m, nil
	}
	if text := keyText(key); text != "" {
		m.sessionIDBuf += text
	}
	return m, nil
}

func (m *model) currentFile() (diffx.FileDiff, bool) {
	if len(m.diff.Files) == 0 || m.fileIdx >= len(m.diff.Files) {
		return diffx.FileDiff{}, false
	}
	return m.diff.Files[m.fileIdx], true
}

func (m *model) currentLines() []diffx.DiffLine {
	f, ok := m.currentFile()
	if !ok || len(f.Hunks) == 0 {
		return nil
	}
	var lines []diffx.DiffLine
	for _, h := range f.Hunks {
		lines = append(lines, h.Lines...)
	}
	return lines
}

func (m *model) firstInterestingLine() int {
	for i, l := range m.currentLines() {
		if l.Kind == diffx.Added {
			return i
		}
	}
	return 0
}

func (m *model) moveLine(delta int) {
	if m.fileView {
		if len(m.fileLines) == 0 {
			return
		}
		m.fileLineIdx += delta
		if m.fileLineIdx < 0 {
			m.fileLineIdx = 0
		}
		if m.fileLineIdx >= len(m.fileLines) {
			m.fileLineIdx = len(m.fileLines) - 1
		}
		m.refreshView()
		return
	}
	lines := m.currentLines()
	if len(lines) == 0 {
		return
	}
	m.lineIdx += delta
	if m.lineIdx < 0 {
		m.lineIdx = 0
	}
	if m.lineIdx >= len(lines) {
		m.lineIdx = len(lines) - 1
	}
	m.refreshView()
}

func (m *model) changeFile(delta int) {
	files := len(m.diff.Files)
	if files == 0 {
		return
	}
	m.fileIdx = (m.fileIdx + delta + files) % files
	m.clampFileOffset()
	if m.fileView {
		if m.loadFileLines() {
			m.setFileContent()
		}
		return
	}
	m.lineIdx = m.firstInterestingLine()
	m.setDiffContent()
}

func (m *model) openFileView() {
	if !m.loadFileLines() {
		return
	}
	m.fileLineIdx = 0
	m.fileView = true
	m.setFileContent()
	m.status = fmt.Sprintf("viewing %s (%d lines)", m.diff.Files[m.fileIdx].Path, len(m.fileLines))
}

func (m *model) closeFileView() {
	m.fileView = false
	m.fileLineIdx = 0
	m.setDiffContent()
	m.status = "back to diff"
}

// loadFileLines reads the selected file from disk. Deleted files have no
// contents, so the view stays on the diff in that case.
func (m *model) loadFileLines() bool {
	f, ok := m.currentFile()
	if !ok {
		m.status = "no file to open"
		return false
	}
	data, err := os.ReadFile(filepath.Join(m.repoRoot, f.Path))
	if err != nil {
		m.status = fmt.Sprintf("cannot open %s: %v", f.Path, err)
		return false
	}
	content := strings.ReplaceAll(string(data), "\r\n", "\n")
	content = strings.TrimSuffix(content, "\n")
	m.fileLines = strings.Split(content, "\n")
	if m.fileLineIdx >= len(m.fileLines) {
		m.fileLineIdx = max(0, len(m.fileLines)-1)
	}
	return true
}

func (m *model) clampFileOffset() {
	visible := max(1, m.innerHeight()-2)
	if m.fileOffset > len(m.diff.Files)-visible {
		m.fileOffset = max(0, len(m.diff.Files)-visible)
	}
	if m.fileIdx < m.fileOffset {
		m.fileOffset = m.fileIdx
	}
	if m.fileIdx >= m.fileOffset+visible {
		m.fileOffset = m.fileIdx - visible + 1
	}
}

func (m *model) ensureVisible() {
	idx := m.lineIdx
	if m.fileView {
		idx = m.fileLineIdx
	}
	m.vp.EnsureVisible(idx, 0, 0)
}

func (m *model) refreshView() {
	if m.fileView {
		m.setFileContent()
	} else {
		m.setDiffContent()
	}
}

func (m *model) openEditor(newComment bool) tea.Cmd {
	f, ok := m.currentFile()
	if !ok {
		m.status = "no file to comment on"
		return nil
	}
	var lineNo int
	var content string
	if m.fileView {
		if len(m.fileLines) == 0 || m.fileLineIdx >= len(m.fileLines) {
			m.status = "no line to comment on"
			return nil
		}
		lineNo = m.fileLineIdx + 1
		content = m.fileLines[m.fileLineIdx]
	} else {
		lines := m.currentLines()
		if len(lines) == 0 || m.lineIdx >= len(lines) {
			m.status = "no line to comment on"
			return nil
		}
		line := lines[m.lineIdx]
		if !line.Anchorable() {
			m.status = "deleted lines have no new-file position — choose a context or added line"
			return nil
		}
		lineNo = line.NewNo
	}
	m.editFile, m.editLine, m.editContent, m.editID = f.Path, lineNo, content, ""
	if !newComment {
		at := m.review.At(f.Path, lineNo)
		if len(at) == 0 {
			m.status = "no comment on this line"
			return nil
		}
		m.editID = at[0].ID
		if at[0].LineContent != "" {
			m.editContent = at[0].LineContent
		}
		m.editor.SetValue(at[0].Body)
	} else {
		m.editor.SetValue("")
	}
	m.editing = true
	m.editor.Focus()
	return nil
}

func (m *model) submitEditor() {
	body := strings.TrimSpace(m.editor.Value())
	m.editing = false
	m.editor.Blur()
	if body == "" {
		m.status = "empty comment discarded"
		return
	}
	if m.editID != "" {
		m.review.Remove(m.editID)
	}
	c := review.NewComment(m.editFile, m.editLine, body)
	c.LineContent = m.editContent
	if m.editID != "" {
		c.ID = m.editID
	}
	m.review.Add(c)
	m.saveDraft()
	m.refreshView()
	m.status = fmt.Sprintf("comment saved (%d total)", len(m.review.Comments))
}

func (m *model) deleteAtCursor() {
	f, ok := m.currentFile()
	if !ok {
		return
	}
	lineNo := 0
	if m.fileView {
		if m.fileLineIdx >= len(m.fileLines) {
			return
		}
		lineNo = m.fileLineIdx + 1
	} else {
		lines := m.currentLines()
		if m.lineIdx >= len(lines) {
			return
		}
		lineNo = lines[m.lineIdx].NewNo
	}
	at := m.review.At(f.Path, lineNo)
	if len(at) == 0 {
		m.status = "no comment on this line"
		return
	}
	m.review.Remove(at[0].ID)
	m.saveDraft()
	m.refreshView()
	m.status = "comment deleted"
}

func (m *model) beginSend() {
	if len(m.review.Comments) == 0 {
		m.status = "add a comment first (c)"
		return
	}
	prompt := review.Format(m.review, m.diff, m.repoName)
	if m.dryRun {
		m.result = sendResultMsg{harness: "dry run", session: "not sent", prompt: prompt}
		m.screen = screenDone
		m.status = "dry run — nothing was sent"
		return
	}
	m.screen = screenHarness
	m.status = "choose an agent"
}

func (m *model) buildSessionItems() {
	items := []list.Item{
		choice{title: "＋ New session", desc: "start a fresh conversation with these comments", id: ""},
	}
	for _, s := range m.sessions {
		id := s.ID
		if len(id) > 18 {
			id = id[:18] + "…"
		}
		items = append(items, choice{title: s.Title, desc: id + " · " + s.UpdatedAt.Format("Jan 2 15:04"), id: s.ID})
	}
	m.sessionList.SetItems(items)
}
