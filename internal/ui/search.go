package ui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/HuntedRaven7/nitpick/internal/diffx"
)

// searchMatch is one diff line containing the active query.
type searchMatch struct {
	file int
	line int
}

// openSearch starts a new query and remembers the cursor so Escape can put it
// back. The prompt doubles as the familiar "/"-prefixed file filter while it is
// open: the text narrows the file list live, and Enter turns it into a diff
// search across the whole diff. Escape clears both.
func (m *model) openSearch() {
	m.searchPrior = m.diffAnchor()
	m.searchBuf = "/"
	m.searchCouplesFilter = m.fileFilter == ""
	m.clearSearchMatches()
	if m.searchCouplesFilter {
		m.setFileFilter("/")
	}
	m.screen = screenSearch
	m.status = "search diff: type a query, enter to apply, esc to clear"
}

func (m *model) clearSearchMatches() {
	m.searchQuery = ""
	m.searchMatches = nil
	m.searchMatchIdx = 0
}

// clearSearch drops the query, closes the prompt and restores the cursor from
// before the search. Marks are unaffected; search never changes the draft.
func (m *model) clearSearch() {
	m.clearSearchMatches()
	m.searchBuf = ""
	if m.searchCouplesFilter {
		m.setFileFilter("")
	}
	m.searchCouplesFilter = false
	if m.screen == screenSearch {
		m.screen = screenReview
	}
	m.fileView = false
	if len(m.diff.Files) > 0 {
		m.restoreDiffAnchor(m.searchPrior)
		m.refreshView()
	}
}

func (m *model) updateSearch(_ tea.KeyPressMsg, key string) (tea.Model, tea.Cmd) {
	switch key {
	case "esc":
		m.clearSearch()
		m.status = "search cleared"
	case "enter":
		m.applySearch()
	case "backspace":
		runes := []rune(m.searchBuf)
		if len(runes) > 0 {
			m.searchBuf = string(runes[:len(runes)-1])
			if m.searchCouplesFilter {
				filter := []rune(m.fileFilter)
				if len(filter) > 0 {
					m.setFileFilter(string(filter[:len(filter)-1]))
				}
			}
		}
	default:
		if text := keyText(key); text != "" {
			m.searchBuf += text
			if m.searchCouplesFilter {
				m.setFileFilter(m.fileFilter + text)
			}
		}
	}
	return m, nil
}

// applySearch finds matches across every visible file, so a file-path filter
// narrows the search without disabling it.
func (m *model) applySearch() {
	query := strings.Trim(strings.TrimSpace(m.searchBuf), "/")
	if query == "" {
		m.clearSearch()
		m.status = "search cleared"
		return
	}
	if m.searchCouplesFilter {
		m.setFileFilter("")
		m.searchCouplesFilter = false
	}
	needle := strings.ToLower(query)
	var matches []searchMatch
	for _, file := range m.visibleFiles() {
		for line, content := range m.linesFor(file) {
			if strings.Contains(strings.ToLower(content.Content), needle) {
				matches = append(matches, searchMatch{file: file, line: line})
			}
		}
	}
	m.searchQuery = query
	m.searchMatches = matches
	m.searchMatchIdx = 0
	m.screen = screenReview
	m.fileView = false
	if len(matches) == 0 {
		m.status = fmt.Sprintf("no matches for %q", query)
		return
	}
	m.gotoMatch()
}

func (m *model) moveSearch(delta int) {
	if len(m.searchMatches) == 0 {
		return
	}
	total := len(m.searchMatches)
	m.searchMatchIdx = (m.searchMatchIdx + delta + total) % total
	m.gotoMatch()
}

func (m *model) gotoMatch() {
	if len(m.searchMatches) == 0 {
		return
	}
	match := m.searchMatches[m.searchMatchIdx]
	m.fileIdx = match.file
	m.clampFileOffset()
	m.commentOffset = 0
	m.lineIdx = match.line
	m.setDiffContent()
	m.ensureCommentVisible()
	m.status = fmt.Sprintf("search %d/%d: %s", m.searchMatchIdx+1, len(m.searchMatches), m.searchQuery)
}

// linesFor flattens a file's hunks into the line order the viewport uses.
func (m *model) linesFor(file int) []diffx.DiffLine {
	if file < 0 || file >= len(m.diff.Files) {
		return nil
	}
	var lines []diffx.DiffLine
	for _, h := range m.diff.Files[file].Hunks {
		lines = append(lines, h.Lines...)
	}
	return lines
}
