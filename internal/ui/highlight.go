package ui

import (
	"strings"

	lipgloss "charm.land/lipgloss/v2"
	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
)

// A small palette keeps syntax colours independent of Chroma's themes and,
// more importantly, lets each token carry the selection background itself.
var (
	commentColor = lipgloss.NewStyle().Foreground(lipgloss.Color("241")).Italic(true)
	keywordColor = lipgloss.NewStyle().Foreground(lipgloss.Color("205"))
	stringColor  = lipgloss.NewStyle().Foreground(lipgloss.Color("114"))
	numberColor  = lipgloss.NewStyle().Foreground(lipgloss.Color("214"))
	nameColor    = lipgloss.NewStyle().Foreground(lipgloss.Color("111"))
	markupColor  = lipgloss.NewStyle().Foreground(lipgloss.Color("99")).Bold(true)
)

// fileLexer resolves the language from the file name. Unknown languages get
// nil so the view keeps its plain-text rendering.
func fileLexer(path string) chroma.Lexer {
	lexer := lexers.Match(path)
	if lexer == nil || lexer.Config().Name == "plaintext" {
		return nil
	}
	return lexer
}

func tokenColor(tokenType chroma.TokenType) lipgloss.Style {
	switch {
	case tokenType.InCategory(chroma.Comment):
		return commentColor
	case tokenType.InCategory(chroma.Keyword):
		return keywordColor
	case tokenType.InSubCategory(chroma.LiteralString), tokenType.InSubCategory(chroma.LiteralDate):
		return stringColor
	case tokenType.InSubCategory(chroma.LiteralNumber):
		return numberColor
	case tokenType.InCategory(chroma.Name):
		return nameColor
	case tokenType.InCategory(chroma.Generic):
		return markupColor
	default:
		return lipgloss.NewStyle()
	}
}

// tokenizeFile lexes the whole file so multi-line constructs such as block
// comments and Markdown headings keep their state, then groups tokens by line.
// A nil result means plain text.
func tokenizeFile(lexer chroma.Lexer, lines []string) (out [][]chroma.Token) {
	if lexer == nil {
		return nil
	}

	// Chroma lexers are external input and may panic on malformed text.
	defer func() {
		if recover() != nil {
			out = nil
		}
	}()

	iterator, err := lexer.Tokenise(nil, strings.Join(lines, "\n"))
	if err != nil {
		return nil
	}

	out = make([][]chroma.Token, len(lines))
	line := 0
	for _, token := range iterator.Tokens() {
		for i, part := range strings.Split(token.Value, "\n") {
			if i > 0 {
				line++
			}
			if line >= len(lines) {
				return out
			}
			if part != "" {
				out[line] = append(out[line], chroma.Token{Type: token.Type, Value: part})
			}
		}
	}
	for i, tokens := range out {
		if len(tokens) == 0 {
			out[i] = []chroma.Token{{Type: chroma.Text, Value: lines[i]}}
		}
	}
	return out
}

// highlightContent renders a line's tokens. Chroma's resets between tokens
// would wipe out a whole-line selection style, so each token carries the
// selection background itself when the line is selected.
func highlightContent(tokens []chroma.Token, selected bool) string {
	var b strings.Builder
	for _, token := range tokens {
		style := tokenColor(token.Type)
		if selected {
			base := selectedStyle
			if fg := style.GetForeground(); fg != nil {
				base = base.Foreground(fg)
			}
			b.WriteString(base.Render(token.Value))
			continue
		}
		if style.GetForeground() == nil {
			style = dimStyle
		}
		b.WriteString(style.Render(token.Value))
	}
	return b.String()
}
