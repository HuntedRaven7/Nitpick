package ui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	lipgloss "charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/HuntedRaven7/nitpick/internal/agent"
	"github.com/HuntedRaven7/nitpick/internal/config"
	"github.com/HuntedRaven7/nitpick/internal/diffx"
	"github.com/HuntedRaven7/nitpick/internal/gitx"
	"github.com/HuntedRaven7/nitpick/internal/review"
)

var (
	titleStyle    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("205"))
	accentStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("110"))
	dimStyle      = lipgloss.NewStyle().Foreground(lipgloss.Color("241"))
	errorStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("203"))
	addedStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("42"))
	deletedStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("203"))
	selectedStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("15")).Background(lipgloss.Color("238")).Bold(true)
	commentStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("214"))
	rangeStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("214")).Background(lipgloss.Color("236"))
	paneStyle     = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).Padding(0, 1)
)

// View satisfies tea.Model. The rendering itself lives in render so the rest
// of the UI can stay in plain strings.
func (m *model) View() tea.View {
	v := tea.NewView(m.render())
	v.MouseMode = tea.MouseModeCellMotion
	return v
}

func (m *model) render() string {
	if m.width == 0 {
		return "Starting Nitpick…"
	}
	header := m.headerView()
	footer := m.footerView()

	var body string
	if m.loading {
		body = lipgloss.Place(m.width, max(4, m.height-4), lipgloss.Center, lipgloss.Center,
			accentStyle.Render("Loading diff…"))
	} else {
		switch m.screen {
		case screenWorktree:
			body = m.pickerView(m.worktreeList.View())
		case screenSource:
			body = m.pickerView(m.sourceList.View())
		case screenRef:
			body = m.refView()
		case screenReview:
			body = m.reviewView()
		case screenSearch:
			body = m.reviewView() + "\n" + m.searchView()
		case screenSession:
			body = m.pickerView(m.sessionList.View())
		case screenDraft:
			body = m.pickerView(m.draftList.View())
		case screenDraftName:
			body = m.draftNameView()
		case screenFileAction:
			body = m.pickerView(m.actionList.View())
		case screenConfirmDiscard:
			body = m.confirmDiscardView()
		case screenConfirmResolveAll:
			body = m.confirmResolveAllView()
		case screenConfirmSend:
			body = m.confirmSendView()
		case screenConfirmPublish:
			body = m.confirmPublishView()
		case screenSessionID:
			body = m.sessionIDView()
		case screenSending:
			body = m.sendingView()
		case screenResolve:
			body = m.resolveView()
		case screenDone:
			body = m.doneView()
		}
	}
	if m.editing {
		body = m.editorOverlay()
	}
	if m.showHelp {
		body = m.helpOverlay()
	}
	rows := []string{header, body}
	if m.infoStrip {
		rows = append(rows, m.infoStripView())
	}
	return lipgloss.JoinVertical(lipgloss.Left, append(rows, footer)...)
}

func (m model) headerView() string {
	label := m.sourceLabel()
	agents := ""
	for _, h := range agent.Detected() {
		agents += h.Icon() + " " + h.Name() + "  "
	}
	line := fmt.Sprintf(" %s  %s  %s", titleStyle.Render("nitpick"), accentStyle.Render(m.repoName), dimStyle.Render(label))
	if len(m.diff.Files) > 0 {
		stats := m.diff.Stats()
		files := fmt.Sprintf("%d file", stats.Files)
		if stats.Files != 1 {
			files += "s"
		}
		line += "  " + dimStyle.Render(files) +
			"  " + addedStyle.Render(fmt.Sprintf("+%d", stats.Additions)) +
			"  " + deletedStyle.Render(fmt.Sprintf("-%d", stats.Deletions)) +
			"  " + commentStyle.Render(fmt.Sprintf("%d unresolved", len(review.Unresolved(m.review))))
		marked := 0
		for _, f := range m.diff.Files {
			if m.reviewed[f.Path] {
				marked++
			}
		}
		line += "  " + commentStyle.Render(fmt.Sprintf("%d/%d reviewed", marked, len(m.diff.Files)))
	}
	if m.searchQuery != "" {
		line += "  " + accentStyle.Render("/"+m.searchQuery)
	}
	if m.fileView {
		if f, ok := m.currentFile(); ok {
			line += "  " + accentStyle.Render("FILE: "+f.Path)
		}
	}
	if m.wordDiff && !m.fileView {
		line += "  " + accentStyle.Render("WORD DIFF")
	}
	if m.sideBySide && !m.fileView {
		line += "  " + accentStyle.Render("SIDE BY SIDE")
	}
	if m.watch {
		line += "  " + accentStyle.Render("WATCH ON")
	}
	if agents != "" {
		line += "  " + dimStyle.Render(strings.TrimSpace(agents))
	}
	return lipgloss.NewStyle().Width(m.width).Render(line)
}

func (m model) sourceLabel() string {
	switch m.source {
	case gitx.WorkingTree:
		return "working tree vs HEAD"
	case gitx.Staged:
		return "staged vs HEAD"
	case gitx.Ref:
		return m.refBuf + " vs HEAD"
	case gitx.PR:
		return "PR " + m.refBuf
	default:
		return "choose a source"
	}
}

func (m model) key(action string) string { return m.keys.Display(action) }

// keyPair shortens the second key when it shares a modifier prefix with the
// first, so the default half-page hint reads "ctrl+d/u" rather than
// "ctrl+d/ctrl+u".
func (m model) keyPair(first, second string) string {
	a, b := m.key(first), m.key(second)
	if i := strings.LastIndex(a, "+"); i >= 0 && strings.HasPrefix(b, a[:i+1]) {
		b = b[i+1:]
	}
	return a + "/" + b
}

func (m model) footerHints() string {
	k, kp := m.key, m.keyPair
	hints := k(config.ActionMoveDown) + "/" + k(config.ActionMoveUp) + " move · enter select · " + k(config.ActionQuit) + " quit"
	switch m.screen {
	case screenWorktree:
		hints = k(config.ActionMoveDown) + "/" + k(config.ActionMoveUp) + " worktrees · enter review selected · " + k(config.ActionQuit) + " quit"
	case screenReview:
		publishHint := ""
		if m.source == gitx.PR {
			publishHint = " · " + k(config.ActionPublish) + " publish"
		}
		searchHint := "type to filter · / search"
		if m.searchQuery != "" {
			searchHint = k(config.ActionNextFile) + " next match · " + k(config.ActionNextUnresolved) + " prev match · esc clear search · type to filter"
		}
		if m.editing {
			if m.templateOpen {
				hints = k(config.ActionMoveDown) + "/" + k(config.ActionMoveUp) + " choose template · enter insert · esc back to editor"
			} else {
				hints = "type comment · " + k(config.ActionTemplates) + " templates · " + k(config.ActionSuggestion) + " suggestion · " + k(config.ActionCommentType) + " type · " + k(config.ActionSubmit) + " submit · esc cancel"
			}
		} else if m.fileView {
			hints = k(config.ActionMoveDown) + "/" + k(config.ActionMoveUp) + " file lines · " + k(config.ActionWatch) + " watch · " + k(config.ActionCommentDown) + "/" + k(config.ActionCommentUp) + " or wheel scroll comments · esc back to diff · " +
				k(config.ActionNextFile) + "/" + k(config.ActionPrevFile) + " files · " + searchHint + " · " +
				k(config.ActionNextUnresolved) + " next unresolved · " + k(config.ActionToggleReviewed) + " reviewed · " + k(config.ActionInfoStrip) + " info · " + k(config.ActionAddComment) + " comment · " + k(config.ActionRangeComment) + " range · " + k(config.ActionFileComment) + " file comment · " + k(config.ActionReply) + " reply · " +
				k(config.ActionToggleResolve) + " resolve · " + k(config.ActionResolveAll) + " resolve all · " + k(config.ActionEditComment) + " edit · " +
				k(config.ActionDeleteComment) + " delete · " + k(config.ActionFileActions) + " actions · " + k(config.ActionEditor) + " editor · " + k(config.ActionExport) + " export · " + k(config.ActionClipboard) + " copy · " + k(config.ActionDrafts) + " drafts · " +
				k(config.ActionSend) + " send" + publishHint + " · " + k(config.ActionQuit) + " quit"
		} else {
			hints = k(config.ActionMoveDown) + "/" + k(config.ActionMoveUp) + " diff lines · " + k(config.ActionWordDiff) + " word diff · " + k(config.ActionSideBySide) + " side-by-side · " + k(config.ActionWatch) + " watch · " +
				k(config.ActionCommentDown) + "/" + k(config.ActionCommentUp) + " or wheel scroll comments · enter open file · " +
				kp(config.ActionHalfPageDown, config.ActionHalfPageUp) + " half page · " + k(config.ActionGoTop) + "/" + k(config.ActionGoBottom) + " top/bottom · " +
				k(config.ActionNextFile) + "/" + k(config.ActionPrevFile) + " files · " + searchHint + " · " +
				k(config.ActionNextUnresolved) + " next unresolved · " + k(config.ActionToggleReviewed) + " reviewed · " + k(config.ActionInfoStrip) + " info · " + k(config.ActionAddComment) + " comment · " + k(config.ActionRangeComment) + " range · " + k(config.ActionFileComment) + " file comment · " + k(config.ActionReply) + " reply · " +
				k(config.ActionToggleResolve) + " resolve · " + k(config.ActionResolveAll) + " resolve all · " + k(config.ActionEditComment) + " edit · " +
				k(config.ActionDeleteComment) + " delete · " + k(config.ActionFileActions) + " actions · " + k(config.ActionEditor) + " editor · " + k(config.ActionExport) + " export · " + k(config.ActionClipboard) + " copy · " + k(config.ActionDrafts) + " drafts · " +
				k(config.ActionSend) + " send" + publishHint + " · " + k(config.ActionQuit) + " quit"
		}
	case screenFileAction:
		hints = k(config.ActionMoveDown) + "/" + k(config.ActionMoveUp) + " move · enter run action · esc back · " + k(config.ActionQuit) + " quit"
	case screenConfirmDiscard:
		hints = "y confirm discard · enter/esc/n cancel"
	case screenConfirmResolveAll:
		hints = "y confirm resolve all · enter/esc/n cancel"
	case screenConfirmSend:
		hints = "y/enter send · esc/n cancel"
	case screenConfirmPublish:
		hints = "y/enter publish · esc/n cancel"
	case screenSearch:
		hints = "type a diff query · enter apply · esc clear and restore cursor"
	case screenRef:
		if m.source == gitx.PR {
			hints = "PR number or URL · enter confirm · esc back"
		} else {
			hints = "type a ref · enter confirm · esc back"
		}
	case screenSession:
		hints = "type to filter by title/ID · / to start · " + k(config.ActionMoveDown) + "/" + k(config.ActionMoveUp) + " move · enter send · esc clear/back · i manual ID when empty · " + k(config.ActionQuit) + " quit"
	case screenSessionID:
		hints = "type a session ID · enter review prompt · esc back"
	case screenSending:
		hints = "please wait… · esc cancel"
	case screenResolve:
		hints = "y/enter resolve these threads · n/esc keep them unresolved · " + k(config.ActionQuit) + " quit"
	case screenDone:
		hints = "enter/esc back to review · " + k(config.ActionQuit) + " quit"
	}
	if m.editing {
		return "enter/" + k(config.ActionSubmit) + " submit · esc cancel"
	}
	return hints
}

func (m model) footerView() string {
	status := dimStyle.Render(m.status)
	if m.loadErr != nil || m.publishErr != nil || (m.screen == screenDone && m.result.err != nil) {
		status = errorStyle.Render(m.status)
	}
	return lipgloss.NewStyle().Width(m.width).Render(
		lipgloss.JoinVertical(lipgloss.Left, status, dimStyle.Render(m.footerHints())))
}

func (m model) pickerView(content string) string {
	box := paneStyle.Render(content)
	return lipgloss.Place(m.width, max(4, m.height-4), lipgloss.Center, lipgloss.Center, box)
}

func (m model) confirmDiscardView() string {
	box := paneStyle.Render(lipgloss.JoinVertical(lipgloss.Left,
		errorStyle.Render(fmt.Sprintf("Discard changes to %s?", m.pendingPath)),
		"",
		dimStyle.Render("This cannot be undone."),
		"",
		dimStyle.Render("y confirm · enter/esc/n cancel")))
	return lipgloss.Place(m.width, max(4, m.height-4), lipgloss.Center, lipgloss.Center, box)
}

func (m model) confirmResolveAllView() string {
	count := len(review.Unresolved(m.review))
	box := paneStyle.Render(lipgloss.JoinVertical(lipgloss.Left,
		titleStyle.Render(fmt.Sprintf("Resolve all %d unresolved thread(s)?", count)),
		"",
		dimStyle.Render("Resolved threads stay visible but are left out of the agent prompt."),
		"",
		dimStyle.Render("y confirm · enter/esc/n cancel")))
	return lipgloss.Place(m.width, max(4, m.height-4), lipgloss.Center, lipgloss.Center, box)
}

func (m model) resolveView() string {
	rows := []string{
		accentStyle.Render(fmt.Sprintf("Agent marked %d thread(s) done", len(m.pendingResolve))),
		"",
	}
	width := max(20, m.width-12)
	for _, c := range m.pendingResolve {
		body := ansi.Truncate(strings.ReplaceAll(strings.TrimSpace(c.Body), "\n", " "), width, "…")
		rows = append(rows, commentStyle.Render(fmt.Sprintf("%s:%d", c.File, c.Line))+" "+dimStyle.Render(body))
	}
	rows = append(rows, "", dimStyle.Render("Resolve these threads? y/enter yes · n/esc no"))
	box := paneStyle.Render(lipgloss.JoinVertical(lipgloss.Left, rows...))
	return lipgloss.Place(m.width, max(4, m.height-4), lipgloss.Center, lipgloss.Center, box)
}

// manualSessionUnknown reports a manually entered session ID that no
// discovery pass found. It is a warning, never a delivery guard.
func (m model) manualSessionUnknown() bool {
	if !m.pending.manual {
		return false
	}
	for _, s := range m.sessions {
		if s.ID == m.pending.sessionID {
			return false
		}
	}
	return true
}

func (m model) confirmSendView() string {
	agentName := "unknown"
	if m.chosen != nil {
		agentName = m.chosen.Name()
	}
	rows := []string{
		titleStyle.Render("Send these comments?"),
		"",
		dimStyle.Render(fmt.Sprintf("Agent: %s", agentName)),
		dimStyle.Render(fmt.Sprintf("Session: %s", m.pending.sessionLabel)),
	}
	if m.manualSessionUnknown() {
		rows = append(rows, errorStyle.Render("Warning: session ID not among discovered sessions"), "")
	}
	rows = append(rows, "", dimStyle.Render("Prompt to send:"), m.pending.prompt, "",
		dimStyle.Render("y/enter send · esc cancel"))
	box := paneStyle.Render(lipgloss.JoinVertical(lipgloss.Left, rows...))
	return lipgloss.Place(m.width, max(4, m.height-4), lipgloss.Center, lipgloss.Center, box)
}

func (m model) confirmPublishView() string {
	p := m.publishPending
	rows := []string{
		titleStyle.Render("Publish these comments?"),
		"",
		dimStyle.Render("PR: " + p.label),
		dimStyle.Render(fmt.Sprintf("%d unresolved thread(s)", len(p.comments))),
		"",
	}
	width := max(20, m.width-12)
	for _, c := range p.comments {
		body := ansi.Truncate(displayText(strings.ReplaceAll(strings.TrimSpace(c.Body), "\n", " ")), width, "…")
		rows = append(rows, dimStyle.Render(displayText(c.Path))+" "+dimStyle.Render(body))
	}
	rows = append(rows, "", dimStyle.Render("y/enter publish · esc/n cancel"))
	box := paneStyle.Render(lipgloss.JoinVertical(lipgloss.Left, rows...))
	return lipgloss.Place(m.width, max(4, m.height-4), lipgloss.Center, lipgloss.Center, box)
}

func (m model) draftNameView() string {
	box := paneStyle.Render(lipgloss.JoinVertical(lipgloss.Left,
		titleStyle.Render("New review draft"),
		"",
		accentStyle.Render(m.draftNameBuf)+dimStyle.Render("▍"),
		"",
		dimStyle.Render("Letters, digits, - and _ are kept; the rest become -."),
		dimStyle.Render("An existing name reopens that draft.")))
	return lipgloss.Place(m.width, max(4, m.height-4), lipgloss.Center, lipgloss.Center, box)
}

func (m model) refView() string {
	box := paneStyle.Render(lipgloss.JoinVertical(lipgloss.Left,
		titleStyle.Render(map[bool]string{true: "Pull request to review", false: "Ref to compare against HEAD"}[m.source == gitx.PR]),
		"",
		accentStyle.Render(m.refBuf)+dimStyle.Render("▍"),
		"",
		dimStyle.Render(map[bool]string{true: "Blank reviews the current branch PR.", false: "Usually main or develop."}[m.source == gitx.PR])))
	return lipgloss.Place(m.width, max(4, m.height-4), lipgloss.Center, lipgloss.Center, box)
}

func (m model) searchView() string {
	return lipgloss.NewStyle().Width(m.width).Render(
		lipgloss.JoinVertical(lipgloss.Left,
			titleStyle.Render("Search diff")+"  "+dimStyle.Render("enter apply · esc clear and restore cursor"),
			accentStyle.Render(m.searchBuf)+dimStyle.Render("▍")))
}

// infoStripView renders the same key hints as the footer and help overlay as a
// persistent, wrapped strip. It never keeps a second key table.
func (m model) infoStripView() string {
	var lines []string
	var current string
	for _, hint := range strings.Split(m.footerHints(), " · ") {
		hint = strings.TrimSpace(hint)
		if hint == "" {
			continue
		}
		if current == "" {
			current = hint
		} else if lipgloss.Width(current)+lipgloss.Width(hint)+3 <= m.width {
			current += " · " + hint
		} else {
			lines = append(lines, dimStyle.Render(current))
			current = hint
		}
	}
	if current != "" {
		lines = append(lines, dimStyle.Render(current))
	}
	return lipgloss.NewStyle().Width(m.width).Border(lipgloss.NormalBorder(), true, false, false, false).Render(
		lipgloss.JoinVertical(lipgloss.Left, lines...))
}

func (m model) sessionIDView() string {
	label := "Session ID"
	if m.chosen != nil {
		label += " for " + m.chosen.Name()
	}
	box := paneStyle.Render(lipgloss.JoinVertical(lipgloss.Left,
		titleStyle.Render(label),
		"",
		accentStyle.Render(m.sessionIDBuf)+dimStyle.Render("▍"),
		"",
		dimStyle.Render("Paste or type the ID of the session to resume.")))
	return lipgloss.Place(m.width, max(4, m.height-4), lipgloss.Center, lipgloss.Center, box)
}

func (m model) paneWidths() (side, center, comments, contentH int) {
	side = min(28, max(16, m.width/5))
	comments = min(34, max(20, m.width/4))
	center = m.width - side - comments - 6
	if center < 20 {
		center = 20
	}
	contentH = max(6, m.height-7)
	return side, center, comments, contentH
}

func (m model) reviewView() string {
	side, center, comments, _ := m.paneWidths()
	inner := m.innerHeight()
	files := paneStyle.Width(side).Render(fitHeight(m.filesView(), inner, side-4))
	diffPane := paneStyle.Render(fitHeight(m.vp.View(), inner, center))
	notes := paneStyle.Width(comments).Render(fitHeight(m.scrollComments(inner), inner, comments-4))
	return lipgloss.JoinHorizontal(lipgloss.Top, files, diffPane, notes)
}

// fitHeight pads each line to width and adds blank lines so pane borders keep
// their full width and height. Lip Gloss v2 pads short lines with zero-width
// blanks, which collapses a pane to thin bars at the top of the screen.
func fitHeight(s string, height, width int) string {
	if width < 1 {
		width = 1
	}
	lines := strings.Split(s, "\n")
	if len(lines) > height {
		lines = lines[:height]
	}
	for i, line := range lines {
		switch w := lipgloss.Width(line); {
		case w > width:
			// lipgloss v2 wraps overlong lines, which silently grows the pane
			// and leaves the other panes with borderless padding.
			lines[i] = ansi.Truncate(line, width, "…")
		case w < width:
			lines[i] = line + strings.Repeat(" ", width-w)
		}
	}
	for len(lines) < height {
		lines = append(lines, strings.Repeat(" ", width))
	}
	return strings.Join(lines, "\n")
}

func (m model) filesView() string {
	var b strings.Builder
	title := "FILES"
	if q := strings.TrimSpace(m.fileFilter); q != "" {
		title += "  /" + q
	}
	b.WriteString(titleStyle.Render(title) + "\n\n")
	if len(m.diff.Files) == 0 {
		b.WriteString(dimStyle.Render("No changed files."))
		return b.String()
	}
	files := m.visibleFiles()
	if len(files) == 0 {
		b.WriteString(dimStyle.Render("No files match."))
		return b.String()
	}
	visible := max(1, m.innerHeight()-2)
	start := m.fileOffset
	end := min(len(files), start+visible)
	if start > 0 {
		b.WriteString(dimStyle.Render("  …") + "\n")
	}
	for i := start; i < end; i++ {
		f := m.diff.Files[files[i]]
		name := f.Path
		if files[i] == m.fileIdx {
			name = selectedStyle.Render(name)
		} else {
			name = accentStyle.Render(name)
		}
		count := 0
		for _, c := range m.review.Comments {
			if c.File == f.Path {
				count++
			}
		}
		marker := "  "
		if count > 0 {
			marker = threadMarker(m.threadsAt(f.Path)) + " "
		}
		if m.reviewed[f.Path] {
			marker = addedStyle.Render("R") + " " + marker
		}
		fmt.Fprintf(&b, "%s%s\n", marker, name)
	}
	if end < len(files) {
		b.WriteString(dimStyle.Render("  …"))
	}
	return b.String()
}

// commentBlock is one comment as drawn in the comments pane. The view and the
// click handler share it so a click always lands on the block it points at.
type commentBlock struct {
	comment review.Comment
	lines   []string
}

// commentType resolves a stored tag id to its configured label and color.
func (m *model) commentType(id string) (string, lipgloss.Style, bool) {
	if strings.TrimSpace(id) == "" {
		return "", commentStyle, false
	}
	for _, t := range m.commentTypes {
		if t.ID == id {
			return t.Label, lipgloss.NewStyle().Foreground(lipgloss.Color(t.Color)), true
		}
	}
	return id, commentStyle, true
}

func (m *model) commentBlocks() []commentBlock {
	f, ok := m.currentFile()
	if !ok {
		return nil
	}
	var blocks []commentBlock
	for _, c := range m.review.Comments {
		if c.File != f.Path {
			continue
		}
		bodyStyle := commentStyle
		state := ""
		if c.Resolved {
			bodyStyle = dimStyle
			state = " ✓ resolved"
		}
		marker := threadMarker([]review.Comment{c})
		loc := fmt.Sprintf("L%d", c.Line)
		switch {
		case c.Line == 0:
			loc = "FILE"
		case c.EndLine > c.Line:
			loc = fmt.Sprintf("L%d-%d", c.Line, c.EndLine)
		}
		head := commentStyle.Render(loc)
		if label, style, ok := m.commentType(c.Type); ok {
			head += " " + style.Render(label)
		}
		body := c.Body
		block := commentBlock{comment: c, lines: []string{
			fmt.Sprintf("%s %s%s", head, accentStyle.Render(c.File), state),
			bodyStyle.Render(truncate(body, 30)) + marker,
		}}
		for _, reply := range c.Replies {
			block.lines = append(block.lines, "   "+dimStyle.Render("↳ "+truncate(reply.Body, 26)))
		}
		block.lines = append(block.lines, "")
		blocks = append(blocks, block)
	}
	return blocks
}

// commentStarts maps each thread to the line where its block begins in the
// comments pane. It uses the same blocks as rendering and click handling so
// scrolling follows the layout the user sees and clicks.
func (m *model) commentStarts() map[string]int {
	starts := make(map[string]int)
	line := 2 // the title and the blank line below it
	for _, block := range m.commentBlocks() {
		starts[block.comment.ID] = line
		for _, text := range block.lines {
			line += 1 + strings.Count(text, "\n")
		}
	}
	return starts
}

func (m model) commentsView() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render("COMMENTS") + "\n\n")
	blocks := m.commentBlocks()
	if len(blocks) == 0 {
		if _, ok := m.currentFile(); !ok {
			b.WriteString(dimStyle.Render("No file selected."))
		} else {
			b.WriteString(dimStyle.Render("None on this file. Press c on a line to add one."))
		}
		return b.String()
	}
	for _, block := range blocks {
		b.WriteString(strings.Join(block.lines, "\n") + "\n")
	}
	return b.String()
}

// scrollComments applies the pane offset before fitHeight caps the result to
// the live pane height, so long threads can be paged through.
func (m model) scrollComments(height int) string {
	lines := strings.Split(strings.TrimSuffix(m.commentsView(), "\n"), "\n")
	maxOffset := max(0, len(lines)-height)
	start := min(max(m.commentOffset, 0), maxOffset)
	end := min(len(lines), start+height)
	return strings.Join(lines[start:end], "\n")
}

func (m model) helpOverlay() string {
	lines := []string{titleStyle.Render("Keyboard help"), ""}
	for _, hint := range strings.Split(m.footerHints(), " · ") {
		lines = append(lines, dimStyle.Render(hint))
	}
	lines = append(lines, "", dimStyle.Render("any key or esc close"))
	box := paneStyle.Render(lipgloss.JoinVertical(lipgloss.Left, lines...))
	return lipgloss.Place(m.width, max(4, m.height-4), lipgloss.Center, lipgloss.Center, box)
}

func (m model) editorOverlay() string {
	anchor := review.Comment{File: m.editFile, Line: m.editLine, EndLine: m.editEnd}.Anchor()
	title := "Comment on " + anchor
	if m.editType != "" {
		if label, style, ok := (&m).commentType(m.editType); ok {
			title += " · " + style.Render(label)
		}
	}
	lines := []string{titleStyle.Render(title), m.editor.View()}
	if m.templateOpen {
		templates := m.templates
		lines = append(lines, dimStyle.Render(m.key(config.ActionMoveDown)+"/"+m.key(config.ActionMoveUp)+" choose · enter insert · esc back"))
		for i, tmpl := range templates {
			label := truncate(fmt.Sprintf("%2d  %s — %s", i+1, tmpl.Label, tmpl.Body), max(8, m.width-6))
			if i == m.templateIdx {
				label = selectedStyle.Render(label)
			} else {
				label = commentStyle.Render(label)
			}
			lines = append(lines, label)
		}
	}
	lines = append(lines, dimStyle.Render("enter submit · esc cancel · "+m.key(config.ActionSuggestion)+" suggestion · "+m.key(config.ActionCommentType)+" type"))
	box := paneStyle.Render(lipgloss.JoinVertical(lipgloss.Left, lines...))
	return lipgloss.Place(m.width, max(4, m.height-4), lipgloss.Center, lipgloss.Center, box)
}

// sendingView shows the agent's output as it arrives, keeping the tail in view.
func (m model) sendingView() string {
	lines := strings.Split(strings.TrimSuffix(m.streamOutput, "\n"), "\n")
	if m.streamOutput == "" {
		lines = []string{"Waiting for output…"}
	}
	if len(lines) > 12 {
		lines = lines[len(lines)-12:]
	}
	width := max(12, m.width-6)
	for i, line := range lines {
		lines[i] = truncate(line, width)
	}
	box := paneStyle.Render(lipgloss.JoinVertical(lipgloss.Left,
		titleStyle.Render(m.result.harness+" is working…"),
		"",
		strings.Join(lines, "\n")))
	return lipgloss.Place(m.width, max(4, m.height-4), lipgloss.Center, lipgloss.Center, box)
}

func (m model) doneView() string {
	headline := accentStyle.Render("Comments sent")
	if m.result.err != nil {
		headline = errorStyle.Render("Delivery failed: " + m.result.err.Error())
	} else if m.publishMode {
		headline = accentStyle.Render("Dry run — nothing was published")
	} else if m.dryRun {
		headline = accentStyle.Render("Dry run — nothing was sent")
	}
	meta := dimStyle.Render(fmt.Sprintf("agent: %s   target: %s", m.result.harness, m.result.session))
	if m.publishMode {
		meta = dimStyle.Render("target: " + m.result.session)
	}
	prompt := m.result.prompt
	lines := strings.Split(prompt, "\n")
	if len(lines) > 18 {
		lines = append(lines[:18], dimStyle.Render("… (truncated)"))
	}
	preview := paneStyle.Render(strings.Join(lines, "\n"))
	parts := []string{headline, "", meta, ""}
	if strings.TrimSpace(m.streamOutput) != "" {
		out := strings.Split(strings.TrimSuffix(m.streamOutput, "\n"), "\n")
		if len(out) > 8 {
			out = out[len(out)-8:]
		}
		for i, line := range out {
			out[i] = truncate(line, max(12, m.width-6))
		}
		parts = append(parts, dimStyle.Render("agent output"), paneStyle.Render(strings.Join(out, "\n")), "")
	}
	return lipgloss.JoinVertical(lipgloss.Left, append(parts, preview)...)
}

func (m *model) setDiffContent() {
	f, ok := m.currentFile()
	lines := m.currentLines()
	if !ok || len(lines) == 0 {
		m.diffRowForLine = nil
		m.vp.SetContent(dimStyle.Render("No differable lines in this file."))
		m.vp.GotoTop()
		return
	}
	rendered := make([]string, 0, len(lines))
	var highlights [][]bool
	if m.wordDiff {
		highlights = wordHighlights(lines)
	}
	if m.sideBySide {
		_, center, _, _ := m.paneWidths()
		rendered, m.diffRowForLine = renderSideBySide(lines, f.Path, m.review, m.lineIdx, center, highlights)
	} else {
		m.diffRowForLine = nil
		for i, l := range lines {
			marker := threadMarker(m.review.At(f.Path, l.NewNo))
			if m.wordDiff {
				rendered = append(rendered, renderDiffLine(l, i == m.lineIdx, marker, m.width/3, highlights[i]))
			} else {
				rendered = append(rendered, renderDiffLine(l, i == m.lineIdx, marker, m.width/3))
			}
			if lo, hi, active := m.rangeBounds(f.Path); active && l.NewNo >= lo && l.NewNo <= hi {
				rendered[len(rendered)-1] += " " + rangeStyle.Render("▐ range")
			}
		}
	}
	m.vp.SetContent(strings.Join(rendered, "\n"))
	m.ensureVisible()
}

// rangeBounds returns the inclusive new-file lines spanned by the active
// visual range selection on a file.
func (m *model) rangeBounds(file string) (int, int, bool) {
	if m.rangeStart == 0 || m.rangeFile != file {
		return 0, 0, false
	}
	current := m.currentLineNo()
	if current == 0 {
		return 0, 0, false
	}
	return min(m.rangeStart, current), max(m.rangeStart, current), true
}

func styleText(s string, selected bool) string {
	if selected {
		return selectedStyle.Render(s)
	}
	return dimStyle.Render(s)
}

func (m *model) setFileContent() {
	f, ok := m.currentFile()
	rendered := []string{dimStyle.Render("File could not be opened.")}
	if ok && len(m.fileLines) > 0 {
		rendered = make([]string, 0, len(m.fileLines))
		lexer := fileLexer(f.Path)
		tokens := tokenizeFile(lexer, m.fileLines)
		for i, content := range m.fileLines {
			no := i + 1
			selected := i == m.fileLineIdx
			gutter := styleText(fmt.Sprintf("    %4d │ ", no), selected)
			body := content
			if tokens == nil {
				body = styleText(content, selected)
			} else {
				body = highlightContent(tokens[i], selected)
			}
			body = gutter + ansi.Truncate(body, max(12, m.width/3), "…")
			if marker := threadMarker(m.review.At(f.Path, no)); marker != "" {
				body += " " + marker
			}
			if lo, hi, active := m.rangeBounds(f.Path); active && no >= lo && no <= hi {
				body += " " + rangeStyle.Render("▐ range")
			}
			rendered = append(rendered, body)
		}
	}
	m.vp.SetContent(strings.Join(rendered, "\n"))
	m.ensureVisible()
}

func diffLineParts(l diffx.DiffLine) (string, string, lipgloss.Style) {
	diffMarker := " "
	num := fmt.Sprintf("%4d/%d", l.OldNo, l.NewNo)
	style := dimStyle
	switch l.Kind {
	case diffx.Added:
		diffMarker, num, style = "+", fmt.Sprintf("    %4d", l.NewNo), addedStyle
	case diffx.Deleted:
		diffMarker, num, style = "-", fmt.Sprintf("%4d    ", l.OldNo), deletedStyle
	case diffx.Context:
		num = fmt.Sprintf("%4d/%d", l.OldNo, l.NewNo)
	}
	return diffMarker, num, style
}

// renderDiffLine renders one diff line. A word-level highlight slice, when
// passed, styles the changed words in place without changing the line count.
func renderDiffLine(l diffx.DiffLine, selected bool, marker string, width int, changed ...[]bool) string {
	diffMarker, num, style := diffLineParts(l)
	content := truncate(l.Content, max(12, width))
	if len(changed) == 0 || changed[0] == nil {
		body := fmt.Sprintf("%s %s │ %s", diffMarker, num, content)
		if selected {
			return selectedStyle.Render(body)
		}
		out := style.Render(body)
		if marker != "" {
			out += " " + marker
		}
		return out
	}
	prefix := fmt.Sprintf("%s %s │ ", diffMarker, num)
	body := styleSegment(prefix, style, selected) + wordSegments(content, changed[0], style, selected)
	if marker != "" && !selected {
		body += " " + marker
	}
	return body
}

// threadMarker marks unresolved threads with a count and resolved ones with a
// check, so handled feedback stays visible but reads as already addressed.
func threadMarker(comments []review.Comment) string {
	threads := len(comments)
	unresolved := 0
	for _, c := range comments {
		if !c.Resolved {
			unresolved++
		}
	}
	if threads > 0 && unresolved == 0 {
		return dimStyle.Render("✓")
	}
	if unresolved > 0 {
		return commentStyle.Render(fmt.Sprintf("●%d", unresolved))
	}
	return ""
}

func (m model) threadsAt(path string) []review.Comment {
	var out []review.Comment
	for _, c := range m.review.Comments {
		if c.File == path {
			out = append(out, c)
		}
	}
	return out
}

func truncate(s string, maxRunes int) string {
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	return string(r[:maxRunes-1]) + "…"
}
