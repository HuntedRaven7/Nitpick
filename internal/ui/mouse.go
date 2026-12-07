package ui

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/HuntedRaven7/nitpick/internal/review"
)

// clickPane identifies one of the three panes on the review screen.
type clickPane int

const (
	clickNone clickPane = iota
	clickFiles
	clickDiff
	clickComments
)

// handleMouseClick maps a left click onto the same model updates the keyboard
// uses. Other buttons and screens are ignored so existing key handling stands.
func (m *model) handleMouseClick(msg tea.MouseClickMsg) (tea.Model, tea.Cmd) {
	if msg.Button != tea.MouseLeft || m.editing || m.screen != screenReview {
		return m, nil
	}

	pane, row := m.clickLocation(msg.X, msg.Y)
	switch pane {
	case clickFiles:
		m.clickFile(row)
	case clickDiff:
		m.clickDiffLine(row)
	case clickComments:
		m.clickComment(row)
	}
	return m, nil
}

// clickLocation returns the pane under a cell and the row within that pane's
// content. The review body starts after the one-line header; each pane has a
// top border and one padding row above its content.
func (m *model) clickLocation(x, y int) (clickPane, int) {
	side, center, comments, _ := m.paneWidths()
	inner := m.innerHeight()
	if y < 2 || y >= 2+inner {
		return clickNone, 0
	}
	row := y - 2
	switch {
	case x >= 2 && x < side-2:
		return clickFiles, row
	case x >= side+2 && x < side+2+center:
		return clickDiff, row
	case x >= side+center+6 && x < side+center+comments+2:
		return clickComments, row
	}
	return clickNone, 0
}

// clickFile selects the file drawn at row, skipping the title, blank and
// ellipsis rows. changeFile is the same update that n and p call.
func (m *model) clickFile(row int) {
	if len(m.diff.Files) == 0 {
		return
	}
	row -= 2
	if m.fileOffset > 0 {
		if row == 0 {
			return
		}
		row--
	}
	files := m.visibleFiles()
	idx := m.fileOffset + row
	if idx < 0 || idx >= len(files) {
		return
	}
	m.changeFile(idx - filePosition(files, m.fileIdx))
}

// clickDiffLine selects the line drawn at row in the viewport. moveLine is the
// same update that j and k call, and it works in both diff and file views.
func (m *model) clickDiffLine(row int) {
	idx := m.vp.YOffset() + row
	if m.fileView {
		if idx < 0 || idx >= len(m.fileLines) {
			return
		}
		m.moveLine(idx - m.fileLineIdx)
		return
	}
	lines := m.currentLines()
	if idx < 0 || idx >= len(lines) {
		return
	}
	m.moveLine(idx - m.lineIdx)
}

// clickComment jumps to the line of the comment drawn at row. It uses the same
// blocks the view renders, including their reply and wrapped-body rows.
func (m *model) clickComment(row int) {
	// The pane is rendered with commentOffset lines skipped, so map the
	// visible row back to its line in the unscrolled comments view.
	row += m.commentOffset
	start := 2
	for _, block := range m.commentBlocks() {
		height := 0
		for _, line := range block.lines {
			height += 1 + strings.Count(line, "\n")
		}
		if row >= start && row < start+height {
			m.jumpToComment(block.comment)
			return
		}
		start += height
	}
}

// jumpToComment selects the comment's file and line through the keyboard
// update functions. changeFile resets the diff-line selection, so the line
// move comes second.
func (m *model) jumpToComment(c review.Comment) {
	files := m.visibleFiles()
	found := false
	for pos, i := range files {
		if m.diff.Files[i].Path == c.File {
			m.changeFile(pos - filePosition(files, m.fileIdx))
			found = true
			break
		}
	}
	if !found {
		return
	}
	if m.fileView {
		m.moveLine(c.Line - 1 - m.fileLineIdx)
		return
	}
	for i, line := range m.currentLines() {
		if line.NewNo == c.Line {
			m.moveLine(i - m.lineIdx)
			return
		}
	}
}
