package review

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/HuntedRaven7/nitpick/internal/diffx"
)

func TestAddRemoveAt(t *testing.T) {
	var r Review
	r.Add(NewComment("a.go", 3, "why?"))
	r.Add(NewComment("a.go", 3, "again"))
	r.Add(NewComment("b.go", 1, ""))
	if len(r.Comments) != 2 {
		t.Fatalf("got %d comments, want 2", len(r.Comments))
	}
	if got := len(r.At("a.go", 3)); got != 2 {
		t.Errorf("At = %d, want 2", got)
	}
	r.Remove(r.Comments[0].ID)
	if len(r.Comments) != 1 || r.Comments[0].Body != "again" {
		t.Errorf("after Remove = %+v", r.Comments)
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "review.json")
	var r Review
	r.Add(NewComment("main.go", 7, "explain this"))
	if err := Save(path, r); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Comments) != 1 || got.Comments[0].Body != "explain this" || got.Comments[0].Line != 7 {
		t.Errorf("round trip = %+v", got.Comments)
	}
}

func TestLoadMissingIsEmpty(t *testing.T) {
	r, err := Load(filepath.Join(t.TempDir(), "none.json"))
	if err != nil || len(r.Comments) != 0 {
		t.Fatalf("got %+v, %v", r, err)
	}
}

func TestFormatIncludesSnippetAndComment(t *testing.T) {
	d := diffx.Parse(`diff --git a/main.go b/main.go
--- a/main.go
+++ b/main.go
@@ -1,2 +1,2 @@
 package main
-func old() {}
+func new() { return }
`)
	var r Review
	r.Add(NewComment("main.go", 2, "why did you do this?"))
	prompt := Format(r, d, "Nitpick")
	for _, want := range []string{"main.go:2", "func new() { return }", "why did you do this?", "1 comment(s)"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt missing %q:\n%s", want, prompt)
		}
	}
}

func TestSaveWritesNoTempFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "review.json")
	if err := Save(path, Review{}); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "review.json" {
		t.Errorf("unexpected files: %v", entries)
	}
}
