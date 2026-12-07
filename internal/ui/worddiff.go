package ui

import (
	"strings"
	"unicode"

	lipgloss "charm.land/lipgloss/v2"

	"github.com/HuntedRaven7/nitpick/internal/diffx"
)

// wordChangedStyle marks the words that differ between the two versions of a
// changed line. Underline survives both the added/deleted colours and the
// whole-line selection background.
var wordChangedStyle = lipgloss.NewStyle().Underline(true).Bold(true)

// wordSpan is the byte range of one word inside a line's content. Whitespace
// is left out so it is never highlighted.
type wordSpan struct {
	start int
	end   int
}

// splitWords returns the byte ranges of every word in s. A word is a maximal
// run of non-space characters.
func splitWords(s string) []wordSpan {
	var spans []wordSpan
	start := -1
	for i, r := range s {
		if unicode.IsSpace(r) {
			if start >= 0 {
				spans = append(spans, wordSpan{start: start, end: i})
				start = -1
			}
			continue
		}
		if start < 0 {
			start = i
		}
	}
	if start >= 0 {
		spans = append(spans, wordSpan{start: start, end: len(s)})
	}
	return spans
}

func wordsAt(s string, spans []wordSpan) []string {
	words := make([]string, len(spans))
	for i, sp := range spans {
		words[i] = s[sp.start:sp.end]
	}
	return words
}

// wordHighlights reports which words changed on each diff line. Lines of the
// same change block are paired positionally: the i-th deleted line with the
// i-th added line. Unpaired lines have every word marked as changed, and
// context lines have no highlights. The result is indexed like lines, so the
// existing line index and comment anchors keep pointing at the same line.
func wordHighlights(lines []diffx.DiffLine) [][]bool {
	changed := make([][]bool, len(lines))
	for start := 0; start < len(lines); {
		if lines[start].Kind == diffx.Context {
			start++
			continue
		}
		end := start
		for end < len(lines) && lines[end].Kind != diffx.Context {
			end++
		}
		markChangeBlock(lines[start:end], changed[start:end])
		start = end
	}
	return changed
}

func markChangeBlock(block []diffx.DiffLine, changed [][]bool) {
	var deleted, added []int
	for i, line := range block {
		switch line.Kind {
		case diffx.Deleted:
			deleted = append(deleted, i)
		case diffx.Added:
			added = append(added, i)
		}
	}

	pairs := min(len(deleted), len(added))
	for p := 0; p < pairs; p++ {
		d, a := deleted[p], added[p]
		dWords, aWords := splitWords(block[d].Content), splitWords(block[a].Content)
		dChanged, aChanged := lcsWordDiff(wordsAt(block[d].Content, dWords), wordsAt(block[a].Content, aWords))
		changed[d], changed[a] = dChanged, aChanged
	}
	for p := pairs; p < len(deleted); p++ {
		changed[deleted[p]] = allWordsChanged(block[deleted[p]].Content)
	}
	for p := pairs; p < len(added); p++ {
		changed[added[p]] = allWordsChanged(block[added[p]].Content)
	}
}

func allWordsChanged(content string) []bool {
	words := splitWords(content)
	changed := make([]bool, len(words))
	for i := range changed {
		changed[i] = true
	}
	return changed
}

// lcsWordDiff computes a longest-common-subsequence word diff. A word shared
// by both versions is unchanged; every skipped word is a change.
func lcsWordDiff(oldWords, newWords []string) (oldChanged, newChanged []bool) {
	n, m := len(oldWords), len(newWords)
	dp := make([][]int, n+1)
	for i := range dp {
		dp[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if oldWords[i] == newWords[j] {
				dp[i][j] = dp[i+1][j+1] + 1
			} else {
				dp[i][j] = max(dp[i+1][j], dp[i][j+1])
			}
		}
	}

	oldChanged, newChanged = make([]bool, n), make([]bool, m)
	i, j := 0, 0
	for i < n && j < m {
		switch {
		case oldWords[i] == newWords[j]:
			i, j = i+1, j+1
		case dp[i+1][j] >= dp[i][j+1]:
			oldChanged[i] = true
			i++
		default:
			newChanged[j] = true
			j++
		}
	}
	for ; i < n; i++ {
		oldChanged[i] = true
	}
	for ; j < m; j++ {
		newChanged[j] = true
	}
	return oldChanged, newChanged
}

// styleSegment applies the line's base style while keeping the selection
// background on the whole line, the way highlightContent does for syntax.
func styleSegment(s string, base lipgloss.Style, selected bool) string {
	if selected {
		styled := selectedStyle
		if fg := base.GetForeground(); fg != nil {
			styled = styled.Foreground(fg)
		}
		return styled.Render(s)
	}
	return base.Render(s)
}

func wordSegments(content string, changed []bool, base lipgloss.Style, selected bool) string {
	var b strings.Builder
	last := 0
	for i, sp := range splitWords(content) {
		if sp.start > last {
			b.WriteString(styleSegment(content[last:sp.start], base, selected))
		}
		word := content[sp.start:sp.end]
		if i < len(changed) && changed[i] {
			styled := wordChangedStyle
			if selected {
				styled = selectedStyle.Underline(true).Bold(true)
			}
			b.WriteString(styled.Render(word))
		} else {
			b.WriteString(styleSegment(word, base, selected))
		}
		last = sp.end
	}
	if last < len(content) {
		b.WriteString(styleSegment(content[last:], base, selected))
	}
	return b.String()
}
