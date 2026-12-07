package review

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/HuntedRaven7/nitpick/internal/diffx"
)

func TestFormatUnresolvedThreadsOnly(t *testing.T) {
	d := diffx.Parse(`diff --git a/main.go b/main.go
--- a/main.go
+++ b/main.go
@@ -1,2 +1,2 @@
 package main
-func old() {}
+func new() { return }
`)
	var r Review
	resolved := NewComment("main.go", 2, "done issue")
	r.Add(resolved)
	open := NewComment("main.go", 2, "still open")
	r.Add(open)
	if !r.SetResolved(resolved.ID, true) {
		t.Fatal("could not resolve thread")
	}
	if !r.AddReply(open.ID, "following up") {
		t.Fatal("could not add reply")
	}
	got := Format(r, d, "repo")
	for _, want := range []string{"1 comment(s)", "still open", "Reply: following up"} {
		if !strings.Contains(got, want) {
			t.Errorf("prompt missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "done issue") {
		t.Errorf("resolved thread leaked into prompt:\n%s", got)
	}
	if !r.AddReply(resolved.ID, "actually still broken") {
		t.Fatal("could not reply to resolved thread")
	}
	got = Format(r, d, "repo")
	if !strings.Contains(got, "2 comment(s)") || !strings.Contains(got, "actually still broken") {
		t.Errorf("reply did not reopen the resolved thread:\n%s", got)
	}
}

func TestLoadLegacyDraftAndRoundTripThreads(t *testing.T) {
	path := filepath.Join(t.TempDir(), "review.json")
	legacy := `{"comments":[{"id":"old","file":"a.go","line":1,"body":"old feedback","created":"2026-01-01T00:00:00Z"}]}`
	if err := os.WriteFile(path, []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}
	r, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Comments) != 1 || r.Comments[0].Resolved || len(r.Comments[0].Replies) != 0 {
		t.Fatalf("legacy draft changed: %+v", r.Comments)
	}
	if !r.AddReply("old", "reply") || !r.SetResolved("old", true) {
		t.Fatal("could not update thread")
	}
	if err := Save(path, r); err != nil {
		t.Fatal(err)
	}
	again, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(again.Comments) != 1 || !again.Comments[0].Resolved {
		t.Fatalf("resolved state lost: %+v", again.Comments)
	}
	if len(again.Comments[0].Replies) != 1 || again.Comments[0].Replies[0].Body != "reply" {
		t.Fatalf("reply lost: %+v", again.Comments[0].Replies)
	}
}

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

func TestResolveAllMarksEveryThreadAndIsIdempotent(t *testing.T) {
	var r Review
	r.Add(NewComment("a.go", 1, "one"))
	r.Add(NewComment("a.go", 2, "two"))
	already := NewComment("b.go", 3, "already done")
	already.Resolved = true
	r.Add(already)

	if n := r.ResolveAll(); n != 2 {
		t.Fatalf("ResolveAll = %d, want 2", n)
	}
	if got := len(Unresolved(r)); got != 0 {
		t.Errorf("unresolved after ResolveAll = %d, want 0", got)
	}
	for _, c := range r.Comments {
		if !c.Resolved {
			t.Errorf("comment %q left unresolved", c.Body)
		}
	}
	if n := r.ResolveAll(); n != 0 {
		t.Errorf("second ResolveAll = %d, want 0", n)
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

func TestLegacyDraftLoadsWithoutTemplateData(t *testing.T) {
	path := filepath.Join(t.TempDir(), "review.json")
	legacy := `{"comments":[{"id":"abc","file":"main.go","line":2,"body":"why?","created":"2026-01-01T00:00:00Z"}]}`
	if err := os.WriteFile(path, []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}
	r, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Comments) != 1 {
		t.Fatalf("comments = %+v", r.Comments)
	}
	c := r.Comments[0]
	if c.ID != "abc" || c.File != "main.go" || c.Line != 2 || c.Body != "why?" {
		t.Errorf("legacy comment = %+v", c)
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
