package ui

import (
	"fmt"
	"strings"

	lipgloss "charm.land/lipgloss/v2"

	"github.com/HuntedRaven7/nitpick/internal/diffx"
	"github.com/HuntedRaven7/nitpick/internal/review"
)

// sideRow aligns the old and new halves of one rendered line. An index of -1
// means that half does not exist in the diff.
type sideRow struct {
	oldLine diffx.DiffLine
	newLine diffx.DiffLine
	oldIdx  int
	newIdx  int
}

// pairSideBySide zips each run of deletions with the additions that follow it.
// Context lines carry both halves. Line numbers and content come only from the
// diffx lines, so the two views cannot disagree about the diff.
func pairSideBySide(lines []diffx.DiffLine) []sideRow {
	rows := make([]sideRow, 0, len(lines))
	for i := 0; i < len(lines); {
		switch lines[i].Kind {
		case diffx.Deleted:
			deletedEnd := i
			for deletedEnd < len(lines) && lines[deletedEnd].Kind == diffx.Deleted {
				deletedEnd++
			}
			addedEnd := deletedEnd
			for addedEnd < len(lines) && lines[addedEnd].Kind == diffx.Added {
				addedEnd++
			}
			for k := 0; k < max(deletedEnd-i, addedEnd-deletedEnd); k++ {
				row := sideRow{oldIdx: -1, newIdx: -1}
				if i+k < deletedEnd {
					row.oldLine, row.oldIdx = lines[i+k], i+k
				}
				if deletedEnd+k < addedEnd {
					row.newLine, row.newIdx = lines[deletedEnd+k], deletedEnd+k
				}
				rows = append(rows, row)
			}
			i = addedEnd
		case diffx.Added:
			end := i
			for end < len(lines) && lines[end].Kind == diffx.Added {
				end++
			}
			for k := i; k < end; k++ {
				rows = append(rows, sideRow{oldIdx: -1, newIdx: k, newLine: lines[k]})
			}
			i = end
		default:
			rows = append(rows, sideRow{oldIdx: i, newIdx: i, oldLine: lines[i], newLine: lines[i]})
			i++
		}
	}
	return rows
}

// renderSideBySide returns the rendered rows and, for each diff line index,
// the row that holds it. The mapping keeps viewport scrolling on the selected
// line even though pairing changes the line count.
func renderSideBySide(lines []diffx.DiffLine, path string, r review.Review, selected int, width int, highlights [][]bool) ([]string, []int) {
	rows := pairSideBySide(lines)
	// Two gutters, the divider, and a marker must fit the center pane.
	// Seven columns is the smallest readable half; a marker needs the spare.
	contentWidth := max(7, (width-23)/2)
	cellWidth := 9 + contentWidth
	rowOfLine := make([]int, len(lines))
	for i := range rowOfLine {
		rowOfLine[i] = -1
	}
	rendered := make([]string, 0, len(rows))
	for rowIdx, row := range rows {
		if row.oldIdx >= 0 {
			rowOfLine[row.oldIdx] = rowIdx
		}
		if row.newIdx >= 0 {
			rowOfLine[row.newIdx] = rowIdx
		}
		left := renderSideCell(row, true, selected, contentWidth, highlights)
		right := renderSideCell(row, false, selected, contentWidth, highlights)
		line := left + strings.Repeat(" ", max(0, cellWidth-lipgloss.Width(left))) + " │ " + right
		if row.newIdx >= 0 {
			if marker := threadMarker(r.At(path, row.newLine.NewNo)); marker != "" {
				line += " " + marker
			}
		}
		rendered = append(rendered, line)
	}
	return rendered, rowOfLine
}

func renderSideCell(row sideRow, old bool, selected int, width int, highlights [][]bool) string {
	idx, l := row.newIdx, row.newLine
	if old {
		idx, l = row.oldIdx, row.oldLine
	}
	isSelected := idx >= 0 && idx == selected
	if idx < 0 {
		return strings.Repeat(" ", 9+width)
	}
	sign, no := " ", 0
	if old {
		no = l.OldNo
		if l.Kind == diffx.Deleted {
			sign = "-"
		}
	} else {
		no = l.NewNo
		if l.Kind == diffx.Added {
			sign = "+"
		}
	}
	num := "     "
	if no > 0 {
		num = fmt.Sprintf("%4d", no)
	}
	base := dimStyle
	if old && l.Kind == diffx.Deleted {
		base = deletedStyle
	}
	if !old && l.Kind == diffx.Added {
		base = addedStyle
	}
	var changed []bool
	if highlights != nil && idx < len(highlights) {
		changed = highlights[idx]
	}
	prefix := fmt.Sprintf("%s %s │ ", sign, num)
	content := truncate(l.Content, width)
	return styleSegment(prefix, base, isSelected) + wordSegments(content, changed, base, isSelected)
}
