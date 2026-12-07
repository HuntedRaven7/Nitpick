package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/HuntedRaven7/nitpick/internal/diffx"
	"github.com/HuntedRaven7/nitpick/internal/gitx"
	"github.com/HuntedRaven7/nitpick/internal/review"
)

var fgColor = regexp.MustCompile(`38;5;(\d+)`)

// hasSyntaxColor reports a colour beyond the dim/plain foreground (241), i.e.
// a token that the highlighter coloured.
func hasSyntaxColor(s string) bool {
	for _, match := range fgColor.FindAllStringSubmatch(s, -1) {
		if match[1] != "241" {
			return true
		}
	}
	return false
}

func openFileViewFor(t *testing.T, path, content string, saved review.Review) *model {
	t.Helper()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, path), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	m := New(root, filepath.Join(root, "review.json"), saved, false, gitx.WorkingTree, "")
	m = send(m, tea.WindowSizeMsg{Width: 120, Height: 40})
	diff := fmt.Sprintf("diff --git a/%s b/%s\n--- a/%s\n+++ b/%s\n@@ -0,0 +1,1 @@\n+x\n", path, path, path, path)
	m = send(m, diffLoadedMsg{diff: diffx.Parse(diff)})
	m = send(m, tea.KeyPressMsg{Code: tea.KeyEnter})
	if !m.fileView {
		t.Fatalf("file view did not open for %s", path)
	}
	return m
}

func TestFileViewColorizesKnownLanguages(t *testing.T) {
	for _, tc := range []struct {
		name, path, content string
	}{
		{"go", "main.go", `func main() { x := "hi" }`},
		{"json", "data.json", `{"key": "value"}`},
		{"markdown", "README.md", "# Title\n**bold**"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := openFileViewFor(t, tc.path, tc.content, review.Review{})
			if out := m.vp.GetContent(); !hasSyntaxColor(out) {
				t.Errorf("%s was not colourised: %q", tc.path, out)
			}
		})
	}
}

func TestFileViewUnknownLanguageStaysPlain(t *testing.T) {
	m := openFileViewFor(t, "notes.unknownext", "just words", review.Review{})
	if out := m.vp.GetContent(); hasSyntaxColor(out) {
		t.Errorf("unknown language was colourised: %q", out)
	}
}

func TestFileViewKeepsSelectionOnHighlightedLines(t *testing.T) {
	m := openFileViewFor(t, "main.go", "first := 1\nsecond := 2", review.Review{})
	m = press(m, 'j')
	lines := strings.Split(m.vp.GetContent(), "\n")
	if len(lines) < 2 {
		t.Fatalf("expected two rendered lines, got %q", lines)
	}
	for i, wantSelected := range []bool{false, true} {
		hasBackground := strings.Contains(lines[i], "48;5;238")
		if hasBackground != wantSelected {
			t.Errorf("line %d background = %v, want %v: %q", i, hasBackground, wantSelected, lines[i])
		}
		if !hasSyntaxColor(lines[i]) {
			t.Errorf("line %d lost its syntax colours: %q", i, lines[i])
		}
	}
}

func TestFileViewKeepsBlockCommentStateAcrossLines(t *testing.T) {
	m := openFileViewFor(t, "main.go", "/* start\ninside\nend */\nx := 1", review.Review{})
	lines := strings.Split(m.vp.GetContent(), "\n")
	if hasSyntaxColor(lines[1]) {
		t.Errorf("line inside a block comment was coloured as code: %q", lines[1])
	}
	if plain := ansi.Strip(lines[1]); !strings.Contains(plain, "inside") {
		t.Errorf("comment text missing: %q", plain)
	}
}

func TestFileViewKeepsCommentMarkerWhenHighlighted(t *testing.T) {
	saved := review.Review{}
	saved.Add(review.NewComment("main.go", 1, "why?"))
	m := openFileViewFor(t, "main.go", `x := "hi"`, saved)
	if out := ansi.Strip(m.vp.GetContent()); !strings.Contains(out, "●1") {
		t.Errorf("comment marker missing from colourised view: %q", out)
	}
}
