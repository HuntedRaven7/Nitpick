package property

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/HuntedRaven7/nitpick/internal/diffx"
	"github.com/HuntedRaven7/nitpick/internal/review"
)

// FuzzParseNeverPanics checks the parser's boundary: arbitrary bytes from a
// git or agent log must never crash the TUI.
func FuzzParseNeverPanics(f *testing.F) {
	f.Add("diff --git a/a b/a\n@@ -1 +1 @@\n-a\n+b\n")
	f.Add("")
	f.Add("@@ -1 +1 @@\n")
	f.Add(strings.Repeat("+x\n", 128))
	f.Fuzz(func(t *testing.T, input string) {
		d := diffx.Parse(input)
		s := d.Stats()
		if s.Files < 0 || s.Additions < 0 || s.Deletions < 0 {
			t.Fatalf("negative stats: %+v", s)
		}
		if s.Additions+s.Deletions > len(strings.Split(input, "\n")) {
			t.Fatalf("stats exceed input lines: %+v", s)
		}
	})
}

// FuzzDraftPathStaysInsideRepo checks the path invariant that a named draft
// can never escape the repository's .nitpick/drafts directory.
func FuzzDraftPathStaysInsideRepo(f *testing.F) {
	f.Add("alpha")
	f.Add("../escape")
	f.Add("a-b_2")
	f.Add("a/../b")
	f.Add("..")
	f.Fuzz(func(t *testing.T, name string) {
		if name == "" {
			return
		}
		for _, r := range name {
			if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_') {
				return
			}
		}
		root := filepath.Join(string(filepath.Separator), "repo")
		path, err := review.DraftPath(root, name)
		if err != nil {
			t.Fatalf("DraftPath(%q): %v", name, err)
		}
		rel, err := filepath.Rel(filepath.Join(root, ".nitpick", "drafts"), path)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			t.Fatalf("path %q escapes drafts dir (rel %q)", path, rel)
		}
		if !review.IsNamedDraftPath(path, root) {
			t.Fatalf("path %q not recognized as a named draft", path)
		}
	})
}

// FuzzFormatNeverPanics checks that arbitrary review text can be delivered.
func FuzzFormatNeverPanics(f *testing.F) {
	f.Add("why?")
	f.Add("why")
	f.Add(strings.Repeat("````", 16))
	f.Fuzz(func(t *testing.T, body string) {
		if strings.TrimSpace(body) == "" {
			return
		}
		var r review.Review
		r.Add(review.NewComment("a.go", 1, body))
		out := review.Format(r, diffx.Parse(""), "repo")
		if !strings.Contains(out, "[1] a.go:1") {
			t.Fatalf("prompt missing anchor: %q", out)
		}
	})
}
