package review

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/HuntedRaven7/nitpick/internal/diffx"
)

const kindsDiff = `diff --git a/a.txt b/a.txt
--- a/a.txt
+++ b/a.txt
@@ -1,2 +1,3 @@
 one
+two
 three
`

func TestFormatRangeTagAndSuggestion(t *testing.T) {
	r := Review{}
	suggestion := "```diff\n-one\n+two\n```"
	r.Add(NewRangeComment("a.txt", 1, 2, "replace these lines\n"+suggestion))
	r.Comments[0].Type = "blocking"

	out := Format(r, diffx.Parse(kindsDiff), "repo")
	for _, want := range []string{
		"a.txt:1-2", "[blocking]", "````diff", "+two",
		"Reviewer: replace these lines\n" + suggestion,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("prompt missing %q:\n%s", want, out)
		}
	}
	if !strings.Contains(out, " one\n+two\n three") {
		t.Errorf("prompt missing the range snippet:\n%s", out)
	}
}

func TestFormatFileLevelIsDistinct(t *testing.T) {
	r := Review{}
	r.Add(NewFileComment("a.txt", "rename this file"))
	out := Format(r, diffx.Parse(kindsDiff), "repo")
	for _, want := range []string{"a.txt (file-level)", "Applies to the whole file.", "rename this file"} {
		if !strings.Contains(out, want) {
			t.Errorf("prompt missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "a.txt:0") {
		t.Errorf("file-level comment rendered as line zero:\n%s", out)
	}
}

func TestExportCarriesRangesTagsAndSuggestions(t *testing.T) {
	r := Review{}
	r.Add(NewRangeComment("a.txt", 1, 2, "replace\n```diff\n-one\n+two\n```"))
	r.Comments[0].Type = "blocking"
	r.Comments[0].LineContent = " one\n+two"
	r.Add(NewFileComment("a.txt", "delete this file"))
	dir := t.TempDir()
	_, _, err := ExportTo(dir, r)
	if err != nil {
		t.Fatal(err)
	}
	md, err := os.ReadFile(filepath.Join(dir, "export.md"))
	if err != nil {
		t.Fatal(err)
	}
	patch, err := os.ReadFile(filepath.Join(dir, "export.patch"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"## a.txt:1-2 [blocking]", "````diff\n one\n+two", "```diff\n-one\n+two\n```", "## a.txt (file-level)"} {
		if !strings.Contains(string(md), want) {
			t.Errorf("markdown missing %q:\n%s", want, md)
		}
	}
	for _, want := range []string{"nitpick: a.txt:1-2", "nitpick-tag: blocking", "snippet: +two", "+```diff", "nitpick: a.txt (file-level)"} {
		if !strings.Contains(string(patch), want) {
			t.Errorf("patch missing %q:\n%s", want, patch)
		}
	}
}

func TestDraftRoundTripRangeAndType(t *testing.T) {
	path := filepath.Join(t.TempDir(), "review.json")
	r := Review{}
	r.Add(NewRangeComment("a.txt", 1, 3, "range"))
	r.Comments[0].Type = "nit"
	r.Add(NewFileComment("a.txt", "file"))
	if err := Save(path, r); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Comments) != 2 || got.Comments[0].EndLine != 3 || got.Comments[0].Type != "nit" || got.Comments[1].Line != 0 {
		t.Fatalf("round trip lost new fields: %+v", got.Comments)
	}
}

func TestLegacyDraftWithoutNewFieldsLoadsUnchanged(t *testing.T) {
	path := filepath.Join(t.TempDir(), "review.json")
	legacy := `{"comments":[{"id":"abc","file":"a.txt","line":2,"body":"why?","created":"2025-01-01T00:00:00Z"}]}`
	if err := os.WriteFile(path, []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	c := got.Comments[0]
	if c.EndLine != 0 || c.Type != "" || c.Line != 2 || c.Body != "why?" {
		t.Fatalf("legacy comment changed: %+v", c)
	}
}
