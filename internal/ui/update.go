package ui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"

	"charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"

	"github.com/HuntedRaven7/nitpick/internal/agent"
	"github.com/HuntedRaven7/nitpick/internal/config"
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

	case tea.MouseClickMsg:
		return m.handleMouseClick(msg)

	case diffLoadedMsg:
		m.loading = false
		if msg.watch && (!m.watch || msg.seq != m.watchSeq) {
			return m, nil
		}
		var next tea.Cmd
		if msg.watch && m.watch {
			next = m.watchTickCmd(msg.seq)
		}
		if msg.err != nil {
			m.loadErr = msg.err
			m.status = msg.err.Error()
			return m, next
		}
		if msg.watch && msg.raw == m.diffRaw {
			return m, next // same diff: keep cursor, offsets and status untouched
		}
		var anchor diffAnchor
		if msg.watch {
			anchor = m.diffAnchor()
		}
		m.diff = msg.diff
		m.diffRaw = msg.raw
		m.loadErr = nil
		if msg.watch {
			m.restoreDiffAnchor(anchor)
			m.refreshView()
		} else {
			m.resetFilePosition()
			m.fileOffset = 0
			m.commentOffset = 0
			m.fileView = false
			m.fileLines = nil
			m.fileLineIdx = 0
			m.screen = screenReview
			m.setDiffContent()
		}
		m.status = fmt.Sprintf("reviewing %d changed file(s)", len(m.diff.Files))
		return m, next

	case watchTickMsg:
		if !m.watch || msg.seq != m.watchSeq {
			return m, nil
		}
		return m, loadWatchDiffCmd(m.repoRoot, m.source, m.refBuf, msg.seq)

	case editorFinishedMsg:
		if msg.err != nil {
			m.status = fmt.Sprintf("editor failed: %v", msg.err)
		}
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
			m.screen = screenReview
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

	case sendStartedMsg:
		if m.screen != screenSending || m.sendCancel == nil || msg.seq != m.sendSeq {
			return m, nil
		}
		if msg.err != nil {
			m.sendCancel = nil
			m.result.err = msg.err
			m.screen = screenDone
			m.status = "delivery failed"
			return m, nil
		}
		m.stream = msg.stream
		return m, readLineCmd(m.stream, msg.seq)

	case streamLineMsg:
		if m.stream == nil || m.screen != screenSending || msg.seq != m.sendSeq {
			return m, nil
		}
		m.streamOutput += msg.line
		m.status = "streaming from " + m.result.harness + "…"
		return m, readLineCmd(m.stream, m.sendSeq)

	case streamDoneMsg:
		if m.stream == nil || m.screen != screenSending || msg.seq != m.sendSeq {
			return m, nil
		}
		m.stream = nil
		m.sendCancel = nil
		m.result.err = msg.err
		m.screen = screenDone
		if msg.err != nil {
			m.status = "delivery failed"
			return m, nil
		}
		m.status = "comments sent"
		ids := review.DoneThreadIDs(m.streamOutput, m.sendThreads)
		if len(ids) > 0 {
			marked := make(map[string]bool, len(ids))
			for _, id := range ids {
				marked[id] = true
			}
			m.pendingResolve = nil
			for _, c := range m.sendThreads {
				if marked[c.ID] {
					m.pendingResolve = append(m.pendingResolve, c)
				}
			}
			m.screen = screenResolve
			m.status = fmt.Sprintf("agent marked %d thread(s) done — resolve?", len(m.pendingResolve))
		}
		return m, nil

	case tea.MouseWheelMsg:
		// The wheel pages the comments pane during review; editing and the
		// other screens keep their own input handling.
		if m.screen != screenReview || m.loading || m.editing {
			return m, nil
		}
		switch msg.Button {
		case tea.MouseWheelUp:
			m.commentOffset--
		case tea.MouseWheelDown:
			m.commentOffset++
		default:
			return m, nil
		}
		m.clampCommentOffset()
		return m, nil

	case publishResultMsg:
		m.loading = false
		if msg.err != nil {
			m.publishErr = msg.err
			m.status = msg.err.Error()
			return m, nil
		}
		m.publishErr = nil
		label := strings.TrimSpace(msg.selector)
		if label == "" {
			label = "current branch"
		}
		m.status = fmt.Sprintf("published %d comment(s) to PR %s", msg.count, label)
		return m, nil

	case tea.KeyPressMsg:
		// Keystroke keeps modifiers (String() drops them in v2).
		key := msg.Keystroke()
		// A PTY can deliver LF as ctrl+j; treat it as Enter everywhere.
		if key == "ctrl+j" {
			key = "enter"
		}

		if m.loading {
			if m.keys.IsKey(config.ActionQuit, key) || key == "ctrl+c" {
				return m, tea.Quit
			}
			return m, nil
		}

		if m.editing {
			if m.templateOpen {
				templates := m.templates
				switch {
				case m.keys.IsKey(config.ActionMoveDown, key):
					m.templateIdx = min(m.templateIdx+1, len(templates)-1)
				case m.keys.IsKey(config.ActionMoveUp, key):
					m.templateIdx = max(m.templateIdx-1, 0)
				case key == "enter":
					if m.templateIdx >= 0 && m.templateIdx < len(templates) {
						m.editor.InsertString(templates[m.templateIdx].Body)
					}
					m.templateOpen = false
				case key == "esc":
					m.templateOpen = false
				}
				return m, nil
			}
			switch {
			case m.keys.IsKey(config.ActionTemplates, key):
				m.templateOpen = true
				m.templateIdx = 0
				return m, nil
			case m.keys.IsKey(config.ActionSuggestion, key):
				m.editor.InsertString(m.suggestionBlock())
				return m, nil
			case m.keys.IsKey(config.ActionCommentType, key):
				m.cycleCommentType()
				return m, nil
			case key == "enter" || m.keys.IsKey(config.ActionSubmit, key):
				m.submitEditor()
				return m, nil
			case key == "esc":
				m.editing = false
				m.templateOpen = false
				m.editEnd, m.editType, m.editFileLevel = 0, "", false
				m.editor.Blur()
				m.status = "comment cancelled"
				return m, nil
			}
			var cmd tea.Cmd
			m.editor, cmd = m.editor.Update(msg)
			return m, cmd
		}

		if m.showHelp {
			m.showHelp = false
			return m, nil
		}
		if m.keys.IsKey(config.ActionHelp, key) || msg.Text == m.keys.Key(config.ActionHelp) {
			m.showHelp = true
			return m, nil
		}

		if key == "ctrl+c" {
			return m, tea.Quit
		}
		if m.keys.IsKey(config.ActionQuit, key) && m.screen != screenSending && m.screen != screenRef && m.screen != screenSessionID &&
			!(m.screen == screenSession && m.sessionFilter != "") &&
			!(m.screen == screenReview && m.fileFilter != "") && m.screen != screenSearch {
			return m, tea.Quit
		}

		switch m.screen {
		case screenWorktree:
			return m.updateWorktree(msg, key)
		case screenSource:
			return m.updateSource(msg, key)
		case screenRef:
			return m.updateRef(key)
		case screenReview:
			return m.updateReview(msg, key)
		case screenSearch:
			return m.updateSearch(msg, key)
		case screenSession:
			return m.updateSession(msg, key)
		case screenDraft:
			return m.updateDraft(msg, key)
		case screenDraftName:
			return m.updateDraftName(key)
		case screenFileAction:
			return m.updateFileAction(msg, key)
		case screenConfirmDiscard:
			return m.updateConfirmDiscard(key)
		case screenConfirmResolveAll:
			return m.updateConfirmResolveAll(key)
		case screenConfirmSend:
			return m.updateConfirmSend(key)
		case screenConfirmPublish:
			return m.updateConfirmPublish(key)
		case screenSessionID:
			return m.updateSessionID(key)
		case screenResolve:
			return m.updateResolve(key)
		case screenSending:
			if key == "esc" {
				if m.sendCancel != nil {
					m.sendCancel()
					m.sendCancel = nil
					m.sendSeq++
				}
				if m.stream != nil {
					_ = m.stream.Close()
					m.stream = nil
				}
				m.pendingResolve, m.sendThreads = nil, nil
				m.screen = screenReview
				m.status = "send cancelled"
				return m, nil
			}
		case screenDone:
			if key == "esc" || key == "enter" {
				m.screen = screenReview
				m.publishMode = false
				return m, nil
			}
		}
		return m, nil
	}
	return m, nil
}

func (m *model) updateWorktree(msg tea.KeyPressMsg, key string) (tea.Model, tea.Cmd) {
	if key == "enter" {
		item, ok := m.worktreeList.SelectedItem().(choice)
		if !ok || item.id == "" {
			return m, nil
		}
		root := item.id
		m.repoRoot = root
		m.repoName = filepath.Base(root)
		if m.initialRoot != "" && (m.draftPath == DefaultDraftPath(m.initialRoot) || review.IsNamedDraftPath(m.draftPath, m.initialRoot)) {
			if review.IsNamedDraftPath(m.draftPath, m.initialRoot) {
				if rel, err := filepath.Rel(m.initialRoot, m.draftPath); err == nil {
					m.draftPath = filepath.Join(root, rel)
				}
			} else {
				m.draftPath = DefaultDraftPath(root)
			}
			saved, err := review.Load(m.draftPath)
			if err != nil {
				m.status = err.Error()
			} else {
				m.review = saved
				m.reviewed = loadReviewed(m.draftPath)
				m.clearSearch()
			}
		}
		if m.source != "" {
			m.screen = screenReview
			m.loading = true
			m.status = "loading diff…"
			return m, loadDiffCmd(root, m.source, m.refBuf)
		}
		m.screen = screenSource
		return m, nil
	}
	var cmd tea.Cmd
	m.worktreeList, cmd = m.worktreeList.Update(msg)
	return m, cmd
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
		if m.source == gitx.Ref || m.source == gitx.PR {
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
		if m.source != gitx.PR && strings.TrimSpace(m.refBuf) == "" {
			m.refBuf = "main"
		}
		m.status = "loading diff…"
		m.loading = true
		return m, loadDiffCmd(m.repoRoot, m.source, m.refBuf)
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

var shiftedPunctuation = map[byte]string{
	'`': "~", '1': "!", '2': "@", '3': "#", '4': "$", '5': "%", '6': "^",
	'7': "&", '8': "*", '9': "(", '0': ")", '-': "_", '=': "+",
	'[': "{", ']': "}", '\\': "|", ';': ":", '\'': "\"", ',': "<", '.': ">", '/': "?",
}

// keyText extracts a printable character from a key press without letting
// special keys leak into text buffers. Bubble Tea reports shifted keys as
// shift+x; the shifted character is the text the reviewer typed.
func keyText(key string) string {
	if len(key) == 1 && key[0] >= ' ' && key[0] <= '~' {
		return key
	}
	if !strings.HasPrefix(key, "shift+") || len(key) != len("shift+")+1 {
		return ""
	}
	c := key[len("shift+"):][0]
	if c >= 'A' && c <= 'Z' {
		return string(c)
	}
	if c >= 'a' && c <= 'z' {
		return strings.ToUpper(string(c))
	}
	return shiftedPunctuation[c]
}

// reviewCommandKey reports whether text is bound to a command. Bound keys
// keep their command meaning until a file filter is active.
func (m *model) reviewCommandKey(text string) bool {
	return m.keys.Has(text)
}

func (m *model) updateReview(msg tea.KeyPressMsg, key string) (tea.Model, tea.Cmd) {
	// Search and the file-path filter are independent. Escape clears the most
	// recent one first, so a reviewer can drop a search without losing a filter.
	if key == "esc" && m.searchQuery != "" {
		m.clearSearch()
		m.status = "search cleared"
		return m, nil
	}
	if key == "/" {
		m.openSearch()
		return m, nil
	}
	// File path filtering follows the session picker: type to filter,
	// backspace trims, Escape clears. Once a filter is active, typed
	// characters extend it instead of firing review commands.
	if key == "esc" && m.fileFilter != "" {
		m.setFileFilter("")
		return m, nil
	}
	if key == "backspace" && m.fileFilter != "" {
		runes := []rune(m.fileFilter)
		m.setFileFilter(string(runes[:len(runes)-1]))
		return m, nil
	}
	// Once a filter is active, typed characters extend it instead of firing
	// review commands. An active search is the exception: n/N and the other
	// bound keys must keep their navigation meaning while both are in play.
	if text := keyText(key); text != "" && (m.fileFilter != "" || !m.reviewCommandKey(text)) &&
		(m.searchQuery == "" || !m.reviewCommandKey(text)) {
		m.setFileFilter(m.fileFilter + text)
		return m, nil
	}
	switch {
	case m.keys.IsKey(config.ActionMoveDown, key):
		m.moveLine(1)
		return m, nil
	case m.keys.IsKey(config.ActionMoveUp, key):
		m.moveLine(-1)
		return m, nil
	case m.keys.IsKey(config.ActionCommentDown, key):
		m.commentOffset++
		m.clampCommentOffset()
		return m, nil
	case m.keys.IsKey(config.ActionCommentUp, key):
		m.commentOffset--
		m.clampCommentOffset()
		return m, nil
	case m.keys.IsKey(config.ActionGoTop, key):
		if m.fileView {
			m.fileLineIdx = 0
		} else {
			m.lineIdx = 0
		}
		m.refreshView()
		return m, nil
	case m.keys.IsKey(config.ActionGoBottom, key):
		if m.fileView {
			if len(m.fileLines) > 0 {
				m.fileLineIdx = len(m.fileLines) - 1
			}
		} else if lines := m.currentLines(); len(lines) > 0 {
			m.lineIdx = len(lines) - 1
		}
		m.refreshView()
		return m, nil
	case key == "enter":
		if !m.fileView {
			m.openFileView()
		}
		return m, nil
	case key == "esc":
		if m.fileView {
			m.closeFileView()
		}
		return m, nil
	case m.keys.IsKey(config.ActionWordDiff, key):
		if !m.fileView {
			m.wordDiff = !m.wordDiff
			m.status = map[bool]string{true: "word-level diff", false: "line-based diff"}[m.wordDiff]
			m.refreshView()
		}
		return m, nil
	case m.keys.IsKey(config.ActionSideBySide, key):
		if !m.fileView {
			m.sideBySide = !m.sideBySide
			m.status = map[bool]string{true: "side-by-side diff", false: "unified diff"}[m.sideBySide]
			m.refreshView()
		}
		return m, nil
	case m.keys.IsKey(config.ActionWatch, key):
		m.watch = !m.watch
		m.watchSeq++
		if m.watch {
			m.status = "watch on · polling for changes"
			return m, m.watchTickCmd(m.watchSeq)
		}
		m.status = "watch off"
		return m, nil
	case m.keys.IsKey(config.ActionHalfPageDown, key):
		m.moveLine(max(1, m.vp.VisibleLineCount()/2))
		return m, nil
	case m.keys.IsKey(config.ActionHalfPageUp, key):
		m.moveLine(-max(1, m.vp.VisibleLineCount()/2))
		return m, nil
	case m.keys.IsKey(config.ActionPageDown, key):
		m.moveLine(m.vp.VisibleLineCount())
		return m, nil
	case m.keys.IsKey(config.ActionPageUp, key):
		m.moveLine(-m.vp.VisibleLineCount())
		return m, nil
	case m.keys.IsKey(config.ActionNextFile, key):
		if m.searchQuery != "" {
			m.moveSearch(1)
		} else {
			m.changeFile(1)
		}
		return m, nil
	case m.keys.IsKey(config.ActionPrevFile, key):
		m.changeFile(-1)
		return m, nil
	case m.keys.IsKey(config.ActionToggleReviewed, key):
		m.toggleReviewed()
		return m, nil
	case m.keys.IsKey(config.ActionInfoStrip, key):
		m.infoStrip = !m.infoStrip
		m.status = map[bool]string{true: "info strip on", false: "info strip off"}[m.infoStrip]
		return m, nil
	case m.keys.IsKey(config.ActionAddComment, key):
		cmd := m.openEditor(true)
		return m, cmd
	case m.keys.IsKey(config.ActionRangeComment, key):
		m.toggleRangeSelection()
		return m, nil
	case m.keys.IsKey(config.ActionFileComment, key):
		return m, m.openFileCommentEditor()
	case m.keys.IsKey(config.ActionEditComment, key):
		cmd := m.openEditor(false)
		return m, cmd
	case m.keys.IsKey(config.ActionEditor, key):
		cmd := m.openExternalEditor()
		return m, cmd
	case m.keys.IsKey(config.ActionReply, key):
		cmd := m.openReplyEditor()
		return m, cmd
	case m.keys.IsKey(config.ActionToggleResolve, key):
		m.toggleResolveAtCursor()
		return m, nil
	case m.keys.IsKey(config.ActionResolveAll, key):
		return m.openResolveAllConfirmation()
	case m.keys.IsKey(config.ActionNextUnresolved, key):
		if m.searchQuery != "" {
			m.moveSearch(-1)
		} else {
			m.jumpToNextUnresolved()
		}
		return m, nil
	case m.keys.IsKey(config.ActionDeleteComment, key):
		m.deleteAtCursor()
		return m, nil
	case m.keys.IsKey(config.ActionDrafts, key):
		return m.openDrafts()
	case m.keys.IsKey(config.ActionFileActions, key):
		return m.openActionMenu()
	case m.keys.IsKey(config.ActionSend, key):
		return m, m.beginSend()
	case m.keys.IsKey(config.ActionPublish, key):
		return m, m.beginPublish()
	case m.keys.IsKey(config.ActionExport, key):
		return m, m.beginExport()
	case m.keys.IsKey(config.ActionClipboard, key):
		return m, m.beginClipboardExport()
	}
	var cmd tea.Cmd
	m.vp, cmd = m.vp.Update(msg)
	return m, cmd
}

// sessionHarness reports the harness of the highlighted row. Manual session
// IDs keep the previously chosen harness when no row carries an agent.
func (m *model) sessionHarness() agent.Harness {
	item, ok := m.sessionList.SelectedItem().(choice)
	if ok && item.agentID != "" {
		if h, found := agent.ByID(item.agentID); found {
			return h
		}
	}
	return m.chosen
}

// openResolveAllConfirmation asks before resolving every unresolved thread.
func (m *model) openResolveAllConfirmation() (tea.Model, tea.Cmd) {
	if len(review.Unresolved(m.review)) == 0 {
		m.status = "no unresolved threads to resolve"
		return m, nil
	}
	m.screen = screenConfirmResolveAll
	return m, nil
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

// updateConfirmResolveAll requires an explicit y. Enter, esc and n all cancel.
func (m *model) updateConfirmResolveAll(key string) (tea.Model, tea.Cmd) {
	if key == "y" {
		n := m.review.ResolveAll()
		m.saveDraft()
		m.refreshView()
		m.screen = screenReview
		m.status = fmt.Sprintf("resolved %d thread(s)", n)
		return m, nil
	}
	if key == "esc" || key == "n" || key == "enter" {
		m.screen = screenReview
		m.status = "resolve all cancelled"
		return m, nil
	}
	return m, nil
}

// updateResolve applies the resolution offer built from streamed agent output.
// The offer is never applied without an explicit confirmation keypress.
func (m *model) updateResolve(key string) (tea.Model, tea.Cmd) {
	if key != "y" && key != "enter" && key != "n" && key != "esc" {
		return m, nil
	}
	count := 0
	if key == "y" || key == "enter" {
		for _, c := range m.pendingResolve {
			if m.review.SetResolved(c.ID, true) {
				count++
			}
		}
		m.saveDraft()
		m.refreshView()
	}
	m.pendingResolve = nil
	m.sendThreads = nil
	m.screen = screenDone
	if count > 0 {
		m.status = fmt.Sprintf("comments sent · %d thread(s) resolved", count)
	} else {
		m.status = "comments sent · threads left unresolved"
	}
	return m, nil
}

func (m *model) updateSession(msg tea.KeyPressMsg, key string) (tea.Model, tea.Cmd) {
	if key == "esc" {
		if m.sessionFilter != "" || m.sessionFilterOpen {
			m.sessionFilter = ""
			m.sessionFilterOpen = false
			m.buildSessionItems()
			return m, nil
		}
		m.screen = screenReview
		return m, nil
	}
	if key == "backspace" && m.sessionFilter != "" {
		runes := []rune(m.sessionFilter)
		m.sessionFilter = string(runes[:len(runes)-1])
		m.buildSessionItems()
		return m, nil
	}
	if key == "/" {
		m.sessionFilterOpen = true
		m.status = "type to filter sessions · esc clears"
		return m, nil
	}
	if key == "i" && m.sessionFilter == "" && !m.sessionFilterOpen {
		if h := m.sessionHarness(); h != nil {
			m.chosen = h
		}
		m.sessionIDBuf = ""
		m.screen = screenSessionID
		m.status = "type a session ID, then Enter"
		return m, nil
	}
	if text := keyText(key); text != "" {
		open := m.sessionFilterOpen || m.sessionFilter != "" ||
			(text != "j" && text != "k" && !m.keys.IsKey(config.ActionQuit, text) &&
				!m.keys.IsKey(config.ActionMoveDown, key) && !m.keys.IsKey(config.ActionMoveUp, key))
		if open {
			m.sessionFilter += text
			m.sessionFilterOpen = true
			m.buildSessionItems()
			return m, nil
		}
	}
	var cmd tea.Cmd
	m.sessionList, cmd = m.sessionList.Update(msg)
	if key == "enter" {
		item, ok := m.sessionList.SelectedItem().(choice)
		h := m.sessionHarness()
		if !ok || h == nil {
			m.status = "no agent available — install one or press i"
			return m, cmd
		}
		m.chosen = h
		m.rememberSession(h.ID(), item.id)
		prompt := review.Format(m.review, m.diff, m.repoName)
		if m.dryRun {
			m.result = sendResultMsg{harness: m.chosen.Name(), session: item.desc, prompt: prompt}
			m.screen = screenDone
			m.status = "dry run — nothing was sent"
			return m, nil
		}
		m.prepareSend(item.id, item.desc, prompt, false)
		return m, nil
	}
	return m, cmd
}

func (m *model) updateSessionID(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "enter":
		if m.chosen == nil {
			m.status = "no agent available — install one or press esc"
			return m, nil
		}
		id := strings.TrimSpace(m.sessionIDBuf)
		if id == "" {
			m.status = "no session ID entered"
			return m, nil
		}
		m.rememberSession(m.chosen.ID(), id)
		prompt := review.Format(m.review, m.diff, m.repoName)
		if m.dryRun {
			m.result = sendResultMsg{harness: m.chosen.Name(), session: sessionTitle(id), prompt: prompt}
			m.screen = screenDone
			m.status = "dry run — nothing was sent"
			return m, nil
		}
		m.prepareSend(id, sessionTitle(id), prompt, true)
		return m, nil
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

func (m *model) openDrafts() (tea.Model, tea.Cmd) {
	m.buildDraftItems()
	m.draftList.Select(0)
	m.screen = screenDraft
	m.status = "enter to reopen a draft · n to start a named draft"
	return m, nil
}

func (m *model) buildDraftItems() {
	drafts, err := review.Drafts(m.repoRoot)
	if err != nil {
		m.status = err.Error()
		return
	}
	m.drafts = drafts
	items := make([]list.Item, 0, len(drafts))
	for _, d := range drafts {
		name := d.Name
		if name == "" {
			name = "default"
		}
		items = append(items, choice{title: name, desc: d.Path, id: d.Name})
	}
	m.draftList.SetItems(items)
}

func (m *model) updateDraft(msg tea.KeyPressMsg, key string) (tea.Model, tea.Cmd) {
	if key == "esc" {
		m.screen = screenReview
		return m, nil
	}
	if key == "n" {
		m.draftNameBuf = ""
		m.screen = screenDraftName
		m.status = "type a draft name, then Enter"
		return m, nil
	}
	var cmd tea.Cmd
	m.draftList, cmd = m.draftList.Update(msg)
	if key == "enter" {
		item, ok := m.draftList.SelectedItem().(choice)
		if !ok {
			return m, cmd
		}
		if err := m.switchDraft(item.id); err != nil {
			m.status = err.Error()
			return m, nil
		}
		m.screen = screenReview
		m.status = "reopened draft " + draftLabel(item.id)
	}
	return m, cmd
}

func (m *model) updateDraftName(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "enter":
		name := strings.TrimSpace(m.draftNameBuf)
		if err := m.switchDraft(name); err != nil {
			m.status = err.Error()
			return m, nil
		}
		m.screen = screenReview
		m.status = "started draft " + draftLabel(name)
		return m, nil
	case "esc":
		m.screen = screenDraft
		return m, nil
	case "space":
		m.draftNameBuf += " "
		return m, nil
	case "backspace":
		r := []rune(m.draftNameBuf)
		if len(r) > 0 {
			m.draftNameBuf = string(r[:len(r)-1])
		}
		return m, nil
	}
	if text := keyText(key); text != "" {
		m.draftNameBuf += text
	}
	return m, nil
}

func (m *model) switchDraft(name string) error {
	path, err := review.DraftPath(m.repoRoot, name)
	if err != nil {
		return err
	}
	saved, err := review.Load(path)
	if err != nil {
		return err
	}
	m.draftPath = path
	m.review = saved
	m.reviewed = loadReviewed(path)
	m.clearSearch()
	return nil
}

func draftLabel(name string) string {
	if name == "" {
		return "default"
	}
	return name
}

func (m *model) currentFile() (diffx.FileDiff, bool) {
	if len(m.diff.Files) == 0 || m.fileIdx >= len(m.diff.Files) {
		return diffx.FileDiff{}, false
	}
	return m.diff.Files[m.fileIdx], true
}

func (m *model) currentLines() []diffx.DiffLine {
	return m.linesFor(m.fileIdx)
}

// resetFilePosition selects the first visible file and its first added line.
func (m *model) resetFilePosition() {
	m.fileIdx = 0
	if files := m.visibleFiles(); len(files) > 0 {
		m.fileIdx = files[0]
	}
	m.lineIdx = m.firstInterestingLine()
}

// diffAnchor identifies the reviewer's spot across a diff reload. Content is
// compared along with line numbers so a shifted line cannot steal the cursor.
type diffAnchor struct {
	path  string
	line  diffx.DiffLine
	valid bool
}

func (m *model) diffAnchor() diffAnchor {
	f, ok := m.currentFile()
	if !ok {
		return diffAnchor{}
	}
	lines := m.currentLines()
	if m.lineIdx < 0 || m.lineIdx >= len(lines) {
		return diffAnchor{}
	}
	return diffAnchor{path: f.Path, line: lines[m.lineIdx], valid: true}
}

// restoreDiffAnchor keeps the same file and cursor line when they still exist
// after a reload. Missing files fall back to the first visible file, and
// missing lines to the first added line.
func (m *model) restoreDiffAnchor(a diffAnchor) {
	if !a.valid {
		m.resetFilePosition()
		return
	}
	found := false
	for i := range m.diff.Files {
		if m.diff.Files[i].Path == a.path {
			m.fileIdx = i
			found = true
			break
		}
	}
	if !found {
		m.resetFilePosition()
		return
	}
	for i, l := range m.currentLines() {
		if l.OldNo == a.line.OldNo && l.NewNo == a.line.NewNo &&
			l.Kind == a.line.Kind && l.Content == a.line.Content {
			m.lineIdx = i
			return
		}
	}
	m.lineIdx = m.firstInterestingLine()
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

// visibleFiles returns indices into diff.Files whose path matches the active
// filter, in diff order. An empty filter matches every file.
func (m *model) visibleFiles() []int {
	query := strings.Trim(strings.ToLower(strings.TrimSpace(m.fileFilter)), "/")
	out := make([]int, 0, len(m.diff.Files))
	for i, f := range m.diff.Files {
		if query == "" || strings.Contains(strings.ToLower(f.Path), query) {
			out = append(out, i)
		}
	}
	return out
}

// filePosition finds idx in the visible list, defaulting to its first row.
func filePosition(files []int, idx int) int {
	for pos, i := range files {
		if i == idx {
			return pos
		}
	}
	return 0
}

// setFileFilter mirrors the session picker's type-to-filter behavior: rebuild
// the visible list and move the selection to its first match.
func (m *model) setFileFilter(filter string) {
	m.fileFilter = filter
	m.fileOffset = 0
	files := m.visibleFiles()
	m.fileView = false
	if len(files) > 0 {
		m.fileIdx = files[0]
		m.lineIdx = m.firstInterestingLine()
	}
	m.refreshView()
	if filter == "" {
		m.status = "file filter cleared"
	} else if len(files) == 0 {
		m.status = fmt.Sprintf("no files match %q", filter)
	} else {
		m.status = fmt.Sprintf("%d/%d files match %q", len(files), len(m.diff.Files), filter)
	}
}

func (m *model) changeFile(delta int) {
	files := m.visibleFiles()
	if len(files) == 0 {
		return
	}
	pos := (filePosition(files, m.fileIdx) + delta + len(files)) % len(files)
	m.fileIdx = files[pos]
	m.clampFileOffset()
	m.commentOffset = 0
	m.clearRange()
	if m.fileView {
		if m.loadFileLines() {
			m.setFileContent()
		}
		m.ensureCommentVisible()
		return
	}
	m.lineIdx = m.firstInterestingLine()
	m.setDiffContent()
	m.ensureCommentVisible()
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
	if f.Binary {
		m.status = f.Path + " is a binary file"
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
	files := m.visibleFiles()
	visible := max(1, m.innerHeight()-2)
	if len(files) == 0 {
		m.fileOffset = 0
		return
	}
	if m.fileOffset > len(files)-visible {
		m.fileOffset = max(0, len(files)-visible)
	}
	pos := filePosition(files, m.fileIdx)
	if pos < m.fileOffset {
		m.fileOffset = pos
	}
	if pos >= m.fileOffset+visible {
		m.fileOffset = pos - visible + 1
	}
}

func (m *model) ensureVisible() {
	idx := m.lineIdx
	if m.fileView {
		idx = m.fileLineIdx
	} else if m.sideBySide && m.lineIdx >= 0 && m.lineIdx < len(m.diffRowForLine) && m.diffRowForLine[m.lineIdx] >= 0 {
		idx = m.diffRowForLine[m.lineIdx]
	}
	m.vp.EnsureVisible(idx, 0, 0)
}

func (m *model) refreshView() {
	if m.fileView {
		m.setFileContent()
	} else {
		m.setDiffContent()
	}
	m.ensureCommentVisible()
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
	m.editEnd, m.editType, m.editFileLevel = 0, "", false
	if newComment && m.rangeStart > 0 && m.rangeFile == f.Path {
		m.editLine = min(m.rangeStart, lineNo)
		m.editEnd = max(m.rangeStart, lineNo)
		m.editContent = m.capturedSnippet(f.Path, m.editLine, m.editEnd, content)
		m.clearRange()
	}
	if !newComment {
		at := m.review.At(f.Path, m.editLine)
		if len(at) == 0 {
			m.status = "no comment on this line"
			return nil
		}
		m.editID = at[0].ID
		m.editEnd, m.editType = at[0].EndLine, at[0].Type
		m.editFileLevel = at[0].Line == 0
		if at[0].LineContent != "" {
			m.editContent = at[0].LineContent
		}
		m.editor.SetValue(at[0].Body)
	} else {
		m.editor.SetValue("")
	}
	m.editing = true
	m.templateOpen = false
	m.templateIdx = 0
	m.editor.Focus()
	return nil
}

// openFileCommentEditor starts a comment anchored to the whole current file.
func (m *model) openFileCommentEditor() tea.Cmd {
	f, ok := m.currentFile()
	if !ok {
		m.status = "no file to comment on"
		return nil
	}
	m.clearRange()
	m.editFile, m.editLine, m.editEnd = f.Path, 0, 0
	m.editContent, m.editID, m.editType = "", "", ""
	m.editFileLevel = true
	m.editor.SetValue("")
	m.editing = true
	m.templateOpen = false
	m.templateIdx = 0
	m.editor.Focus()
	m.status = "comment on " + f.Path
	return nil
}

// clearRange drops an in-progress visual range selection.
func (m *model) clearRange() {
	m.rangeFile, m.rangeStart = "", 0
}

// toggleRangeSelection marks the line under the cursor as one end of a range.
// Moving the cursor and pressing the add-comment key anchors the comment to the
// span between the two lines.
func (m *model) toggleRangeSelection() {
	if m.rangeStart > 0 {
		m.clearRange()
		m.refreshView()
		m.status = "range selection cleared"
		return
	}
	f, ok := m.currentFile()
	if !ok {
		m.status = "no file to select a range in"
		return
	}
	line := m.currentLineNo()
	if line == 0 {
		m.status = "move to a line before starting a range"
		return
	}
	m.rangeFile, m.rangeStart = f.Path, line
	m.status = fmt.Sprintf("range start %s:%d — move and press c to comment", f.Path, line)
	m.refreshView()
}

// cycleCommentType moves from untagged through the configured types and back.
func (m *model) cycleCommentType() {
	if len(m.commentTypes) == 0 {
		m.status = "no comment types configured"
		return
	}
	idx := -1
	for i, t := range m.commentTypes {
		if t.ID == m.editType {
			idx = i
			break
		}
	}
	idx++
	if idx == len(m.commentTypes) {
		m.editType = ""
		m.status = "comment type: default"
		return
	}
	m.editType = m.commentTypes[idx].ID
	m.status = "comment type: " + m.commentTypes[idx].Label
}

// capturedSnippet stores the range context in the draft so exports, which run
// without a diff, can show the same lines the reviewer saw.
func (m *model) capturedSnippet(file string, start, end int, fallback string) string {
	var out []string
	for _, l := range m.diff.SnippetRange(file, start, end, 0) {
		marker := " "
		switch l.Kind {
		case diffx.Added:
			marker = "+"
		case diffx.Deleted:
			marker = "-"
		}
		out = append(out, marker+l.Content)
	}
	if len(out) == 0 && m.fileView && start > 0 {
		for no := start; no <= end && no <= len(m.fileLines); no++ {
			out = append(out, " "+m.fileLines[no-1])
		}
	}
	if len(out) == 0 {
		return fallback
	}
	return strings.Join(out, "\n")
}

// suggestionBlock inserts a fenced diff block seeded with the lines the
// comment covers, so a reviewer can write the replacement in place.
func (m *model) suggestionBlock() string {
	var original []string
	if m.editLine > 0 && m.editEnd > m.editLine {
		for _, l := range m.diff.SnippetRange(m.editFile, m.editLine, m.editEnd, 0) {
			if l.NewNo >= m.editLine && l.NewNo <= m.editEnd {
				original = append(original, l.Content)
			}
		}
	}
	if len(original) == 0 && strings.TrimSpace(m.editContent) != "" {
		original = append(original, m.editContent)
	}
	var b strings.Builder
	b.WriteString("```diff\n")
	for _, line := range original {
		fmt.Fprintf(&b, "-%s\n", line)
	}
	b.WriteString("+ \n```\n")
	return b.String()
}

// currentLineNo is the new-file line at the cursor, or zero in file view
// without a selected line.
func (m *model) currentLineNo() int {
	if m.fileView {
		if m.fileLineIdx >= 0 && m.fileLineIdx < len(m.fileLines) {
			return m.fileLineIdx + 1
		}
		return 0
	}
	lines := m.currentLines()
	if m.lineIdx >= 0 && m.lineIdx < len(lines) && lines[m.lineIdx].Anchorable() {
		return lines[m.lineIdx].NewNo
	}
	return 0
}

// openReplyEditor reuses the editor overlay to append to a thread.
func (m *model) openReplyEditor() tea.Cmd {
	cmd := m.openEditor(false)
	if m.editID == "" {
		return cmd
	}
	m.replyID, m.editID = m.editID, ""
	m.editor.SetValue("")
	m.status = fmt.Sprintf("reply to comment on line %d", m.editLine)
	return cmd
}

func (m *model) submitEditor() {
	replyID := m.replyID
	m.replyID = ""
	body := strings.TrimSpace(m.editor.Value())
	m.editing = false
	m.templateOpen = false
	m.editor.Blur()
	if body == "" {
		m.status = "empty comment discarded"
		return
	}
	if replyID != "" {
		if !m.review.AddReply(replyID, body) {
			m.status = "reply discarded — thread no longer exists"
			return
		}
		m.saveDraft()
		m.refreshView()
		m.status = "reply saved"
		return
	}
	if m.editID != "" {
		m.review.Remove(m.editID)
	}
	c := review.NewComment(m.editFile, m.editLine, body)
	if m.editFileLevel {
		c.Line = 0
	}
	c.EndLine, c.Type = m.editEnd, strings.TrimSpace(m.editType)
	c.LineContent = m.editContent
	if m.editID != "" {
		for _, existing := range m.review.Comments {
			if existing.ID == m.editID {
				c.ID, c.Replies, c.Resolved = existing.ID, existing.Replies, existing.Resolved
				break
			}
		}
	}
	m.review.Add(c)
	m.saveDraft()
	m.refreshView()
	m.status = fmt.Sprintf("comment saved (%d total)", len(m.review.Comments))
	m.editEnd, m.editType, m.editFileLevel = 0, "", false
}

// commentAtCursor returns the first thread pinned to the line under the cursor.
func (m *model) commentAtCursor() (review.Comment, bool) {
	c, ok := m.selectedComment()
	if !ok {
		m.status = "no comment on this line"
	}
	return c, ok
}

// selectedComment finds the thread at the cursor without writing status. It
// is safe to call during navigation.
func (m *model) selectedComment() (review.Comment, bool) {
	f, ok := m.currentFile()
	if !ok {
		return review.Comment{}, false
	}
	lineNo := 0
	if m.fileView {
		if m.fileLineIdx >= len(m.fileLines) {
			return review.Comment{}, false
		}
		lineNo = m.fileLineIdx + 1
	} else {
		lines := m.currentLines()
		if m.lineIdx >= len(lines) {
			return review.Comment{}, false
		}
		lineNo = lines[m.lineIdx].NewNo
	}
	at := m.review.At(f.Path, lineNo)
	if len(at) == 0 {
		return review.Comment{}, false
	}
	return at[0], true
}

// clampCommentOffset keeps the pane from scrolling past its content and
// re-clamps after a resize changes the live pane height.
func (m *model) clampCommentOffset() {
	lines := strings.Split(strings.TrimSuffix(m.commentsView(), "\n"), "\n")
	maxOffset := max(0, len(lines)-m.innerHeight())
	m.commentOffset = min(max(m.commentOffset, 0), maxOffset)
}

// ensureCommentVisible pages the comments pane so the thread pinned to the
// cursor line stays in view while j/k move through a diff.
func (m *model) ensureCommentVisible() {
	c, ok := m.selectedComment()
	if !ok {
		return
	}
	starts := m.commentStarts()
	target, ok := starts[c.ID]
	if !ok {
		return
	}
	height := max(1, m.innerHeight())
	if target < m.commentOffset {
		m.commentOffset = target
	} else if target >= m.commentOffset+height {
		m.commentOffset = target - height + 1
	}
	m.clampCommentOffset()
}

func (m *model) toggleResolveAtCursor() {
	c, ok := m.commentAtCursor()
	if !ok {
		return
	}
	resolved := !c.Resolved
	m.review.SetResolved(c.ID, resolved)
	m.saveDraft()
	m.refreshView()
	m.status = map[bool]string{true: "thread resolved", false: "thread reopened"}[resolved]
}

// unresolvedPosition is an unresolved thread ordered by where it sits in the
// review, so jumping moves predictably through files and lines.
type unresolvedPosition struct {
	fileIdx int
	line    int
	comment review.Comment
}

// unresolvedPositions derives the navigable threads from review.Unresolved.
// Threads whose file is no longer in the diff are skipped: there is no line
// to move the cursor to.
func (m *model) unresolvedPositions() []unresolvedPosition {
	positions := make([]unresolvedPosition, 0)
	for _, c := range review.Unresolved(m.review) {
		fileIdx := m.fileIndex(c.File)
		if fileIdx < 0 {
			continue
		}
		positions = append(positions, unresolvedPosition{fileIdx: fileIdx, line: c.Line, comment: c})
	}
	sort.SliceStable(positions, func(i, j int) bool {
		if positions[i].fileIdx != positions[j].fileIdx {
			return positions[i].fileIdx < positions[j].fileIdx
		}
		return positions[i].line < positions[j].line
	})
	return positions
}

func (m *model) fileIndex(path string) int {
	for i, f := range m.diff.Files {
		if f.Path == path {
			return i
		}
	}
	return -1
}

func (m *model) cursorPosition() (int, int) {
	line := 0
	if m.fileView {
		line = m.fileLineIdx + 1
	} else if lines := m.currentLines(); m.lineIdx < len(lines) {
		line = lines[m.lineIdx].NewNo
	}
	return m.fileIdx, line
}

// jumpToNextUnresolved moves to the first unresolved thread after the cursor,
// wrapping to the first one at the end. Resolved state comes only from
// review.Unresolved, never from a second flag on the model.
func (m *model) jumpToNextUnresolved() {
	threads := review.Unresolved(m.review)
	if len(threads) == 0 {
		m.status = "all threads resolved"
		return
	}
	positions := m.unresolvedPositions()
	if len(positions) == 0 {
		m.status = "no unresolved threads in this diff"
		return
	}

	curFile, curLine := m.cursorPosition()
	next := len(positions)
	for i, p := range positions {
		if p.fileIdx > curFile || (p.fileIdx == curFile && p.line > curLine) {
			next = i
			break
		}
	}
	wrapped := next == len(positions)
	if wrapped {
		next = 0
	}

	p := positions[next]
	m.gotoThread(p.comment)
	status := fmt.Sprintf("unresolved thread %d/%d: %s:%d", next+1, len(positions), p.comment.File, p.comment.Line)
	if wrapped {
		status = "wrapped to " + status
	}
	m.status = status
}

// gotoThread puts the cursor on a thread's line in the active view. When the
// line is not part of the diff (comments can be left outside it in file view),
// it opens the full file at that line instead.
func (m *model) gotoThread(c review.Comment) {
	m.fileIdx = m.fileIndex(c.File)
	m.clampFileOffset()
	if !m.fileView {
		for i, l := range m.currentLines() {
			if l.NewNo == c.Line {
				m.lineIdx = i
				m.setDiffContent()
				return
			}
		}
	}
	m.fileLineIdx = max(0, c.Line-1)
	if !m.loadFileLines() {
		return
	}
	m.fileView = true
	m.setFileContent()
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

// prepareSend holds the delivery for review. No command is returned here: the
// agent is only contacted after the reviewer confirms.
func (m *model) prepareSend(sessionID, sessionLabel, prompt string, manual bool) {
	m.pending = pendingSend{sessionID: sessionID, sessionLabel: sessionLabel, prompt: prompt, manual: manual}
	m.sessionFilterOpen = false
	m.screen = screenConfirmSend
	m.status = "confirm before sending"
}

// updateConfirmSend requires one explicit key to dispatch; escape (or n)
// cancels without contacting the agent.
func (m *model) updateConfirmSend(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "y", "enter":
		p := m.pending
		m.pending = pendingSend{}
		return m, m.beginDelivery(p.sessionID, p.sessionLabel, p.prompt)
	case "esc", "n":
		m.pending = pendingSend{}
		m.screen = screenReview
		m.status = "send cancelled"
	}
	return m, nil
}

// updateConfirmPublish requires one explicit key before gh is called.
func (m *model) updateConfirmPublish(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "y", "enter":
		p := m.publishPending
		m.publishPending = pendingPublish{}
		m.screen = screenReview
		m.loading = true
		m.status = fmt.Sprintf("publishing %d comment(s) to PR %s…", len(p.comments), p.label)
		return m, publishCmd(m.repoRoot, p.selector, p.comments)
	case "esc", "n":
		m.publishPending = pendingPublish{}
		m.screen = screenReview
		m.status = "publish cancelled"
	}
	return m, nil
}

// beginDelivery records the summary before starting, so an early failure and
// the streamed view both have the same metadata.
func (m *model) beginDelivery(sessionID, sessionLabel, prompt string) tea.Cmd {
	// The prompt was just formatted from this review; keep its item order so
	// done markers in the output can be mapped back to thread IDs.
	m.sendThreads = review.Unresolved(m.review)
	m.result = sendResultMsg{harness: m.chosen.Name(), session: sessionLabel, prompt: prompt}
	m.streamOutput = ""
	m.screen = screenSending
	m.status = "streaming from " + m.chosen.Name() + "…"
	ctx, cancel := context.WithCancel(context.Background())
	m.sendCancel = cancel
	m.sendSeq++
	return startSendCmd(ctx, m.chosen, m.repoRoot, sessionID, prompt, m.sendSeq)
}

func (m *model) beginSend() tea.Cmd {
	if len(review.Unresolved(m.review)) == 0 {
		m.status = "no unresolved comments to send (c to add, v to reopen)"
		return nil
	}
	prompt := review.Format(m.review, m.diff, m.repoName)
	if m.dryRun {
		m.result = sendResultMsg{harness: "dry run", session: "not sent", prompt: prompt}
		m.screen = screenDone
		m.status = "dry run — nothing was sent"
		return nil
	}
	m.buildSessionItems()
	m.screen = screenSession
	m.status = "loading sessions…"
	return loadAllSessionsCmd(m.repoRoot)
}

// beginPublish posts unresolved threads to the current PR. The local draft is
// never changed: publishing only copies it to GitHub.
func (m *model) beginPublish() tea.Cmd {
	if m.source != gitx.PR {
		m.status = "publishing is only available for PR reviews"
		return nil
	}
	threads := review.Unresolved(m.review)
	if len(threads) == 0 {
		m.status = "no unresolved comments to publish (c to add, v to reopen)"
		return nil
	}
	comments := make([]gitx.InlineComment, 0, len(threads))
	for _, c := range threads {
		body := review.ThreadBody(c)
		if tag := c.Tag(); tag != "" {
			body = tag + " " + body
		}
		comments = append(comments, gitx.InlineComment{Path: c.File, Line: c.Line, EndLine: c.EndLine, Body: body})
	}
	selector := strings.TrimSpace(m.refBuf)
	label := selector
	if label == "" {
		label = "current branch"
	}
	if m.dryRun {
		plan, err := gitx.PublishPlan(m.repoRoot, selector, comments)
		if err != nil {
			m.publishErr = err
			m.status = err.Error()
			return nil
		}
		m.result = sendResultMsg{harness: "dry run", session: "PR " + label, prompt: plan.Input}
		m.publishMode = true
		m.screen = screenDone
		m.status = "dry run — nothing was published"
		return nil
	}
	m.publishErr = nil
	m.publishPending = pendingPublish{selector: selector, label: label, comments: comments}
	m.screen = screenConfirmPublish
	m.status = "confirm before publishing"
	return nil
}

// beginExport writes the unresolved threads to the deterministic export files.
// The local draft is never written, so exporting is safe at any point in a
// review.
func (m *model) beginExport() tea.Cmd {
	threads := review.Unresolved(m.review)
	if len(threads) == 0 {
		m.status = "no unresolved comments to export"
		return nil
	}
	mdPath, patchPath, err := review.Export(m.repoRoot, m.review)
	if err != nil {
		m.status = fmt.Sprintf("could not export review: %v", err)
		return nil
	}
	m.status = fmt.Sprintf("exported %d comment(s) to %s and %s", len(threads), filepath.Base(mdPath), filepath.Base(patchPath))
	return nil
}

// beginClipboardExport copies the same numbered markdown as the file export.
// When no platform clipboard tool works, it falls back to the export files so
// the review is never lost and the status says where it went.
func (m *model) beginClipboardExport() tea.Cmd {
	threads := review.Unresolved(m.review)
	if len(threads) == 0 {
		m.status = "no unresolved comments to export"
		return nil
	}
	tool, err := copyToClipboard(review.ExportMarkdown(m.review))
	if err == nil {
		m.status = fmt.Sprintf("copied %d comment(s) to clipboard via %s", len(threads), tool)
		return nil
	}
	mdPath, _, err := review.Export(m.repoRoot, m.review)
	if err != nil {
		m.status = fmt.Sprintf("could not copy or export review: %v", err)
		return nil
	}
	m.status = fmt.Sprintf("clipboard unavailable; exported %d comment(s) to %s", len(threads), filepath.Base(mdPath))
	return nil
}

func (m *model) buildSessionItems() {
	title := "Choose a session"
	query := strings.ToLower(strings.TrimSpace(m.sessionFilter))
	if query != "" {
		title += "  /" + m.sessionFilter
	}
	m.sessionList.Title = title

	var items []list.Item
	var favorites [][]list.Item
	if len(m.favorites) > 0 {
		favorites = make([][]list.Item, len(m.favorites))
	}
	var rest []list.Item
	preselect := -1
	appendItem := func(c choice) {
		if m.isLastUsed(c) {
			preselect = len(items)
		}
		items = append(items, c)
	}
	for _, s := range m.sessions {
		if query != "" && !strings.Contains(strings.ToLower(s.Title), query) && !strings.Contains(strings.ToLower(s.ID), query) {
			continue
		}
		if s.AgentID == "" {
			if m.chosen != nil {
				s.AgentID = m.chosen.ID()
			} else {
				s.AgentID = agent.All[0].ID()
			}
		}
		h, found := agent.ByID(s.AgentID)
		if !found {
			continue
		}
		id := s.ID
		if len(id) > 18 {
			id = id[:18] + "…"
		}
		c := choice{
			title:   fmt.Sprintf("%s %s", h.Icon(), displayText(s.Title)),
			desc:    displayText(id) + " · " + h.Name() + " · " + s.UpdatedAt.Format("Jan 2 15:04"),
			id:      s.ID,
			agentID: h.ID(),
		}
		if rank := favoriteRank(c, m.favorites); rank >= 0 {
			favorites[rank] = append(favorites[rank], c)
		} else {
			rest = append(rest, c)
		}
	}
	for _, group := range favorites {
		for _, item := range group {
			appendItem(item.(choice))
		}
	}
	if query == "" {
		for _, h := range agent.Detected() {
			appendItem(choice{
				title:   fmt.Sprintf("%s ＋ New session", h.Icon()),
				desc:    h.Name() + " · start a fresh conversation with these comments",
				agentID: h.ID(),
			})
		}
	}
	for _, item := range rest {
		appendItem(item.(choice))
	}
	m.sessionList.SetItems(items)
	if query == "" && preselect >= 0 {
		m.sessionList.Select(preselect)
	} else if m.defaultAgent != "" {
		for i, item := range items {
			if c, ok := item.(choice); ok && c.agentID == m.defaultAgent {
				m.sessionList.Select(i)
				break
			}
		}
	}
	if query != "" {
		m.sessionList.GoToStart()
	}
}

// displayText removes control characters before a session label reaches the
// terminal, so a hostile ID cannot emit escape sequences.
func displayText(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
}
