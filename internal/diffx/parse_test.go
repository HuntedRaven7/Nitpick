package diffx

import "testing"

const sample = `diff --git a/main.go b/main.go
index 111..222 100644
--- a/main.go
+++ b/main.go
@@ -1,4 +1,5 @@
 package main
-func old() {}
+func new() {
+	return
+}
` // keep the trailing hunk line intact

func TestParseLineNumbersAndKinds(t *testing.T) {
	d := Parse(sample)
	if len(d.Files) != 1 {
		t.Fatalf("got %d files, want 1", len(d.Files))
	}
	f := d.Files[0]
	if f.Path != "main.go" {
		t.Errorf("path = %q, want main.go", f.Path)
	}
	if len(f.Hunks) != 1 {
		t.Fatalf("got %d hunks, want 1", len(f.Hunks))
	}
	lines := f.Hunks[0].Lines
	if len(lines) != 5 {
		t.Fatalf("got %d lines, want 5", len(lines))
	}
	want := []struct {
		kind    LineKind
		old, nw int
		content string
		anchor  bool
	}{
		{Context, 1, 1, "package main", true},
		{Deleted, 2, 0, "func old() {}", false},
		{Added, 0, 2, "func new() {", true},
		{Added, 0, 3, "\treturn", true},
		{Added, 0, 4, "}", true},
	}
	for i, w := range want {
		l := lines[i]
		if l.Kind != w.kind || l.OldNo != w.old || l.NewNo != w.nw || l.Content != w.content {
			t.Errorf("line %d = %+v, want kind=%d old=%d new=%d content=%q", i, l, w.kind, w.old, w.nw, w.content)
		}
		if l.Anchorable() != w.anchor {
			t.Errorf("line %d anchorable = %v, want %v", i, l.Anchorable(), w.anchor)
		}
	}
}

func TestParseMultipleFilesAndBinary(t *testing.T) {
	d := Parse(`diff --git a/a.txt b/a.txt
--- a/a.txt
+++ b/a.txt
@@ -0,0 +1 @@
+hello
diff --git a/logo.png b/logo.png
Binary files a/logo.png and b/logo.png differ
`)
	if len(d.Files) != 2 {
		t.Fatalf("got %d files, want 2", len(d.Files))
	}
	if d.Files[1].Path != "logo.png" || !d.Files[1].Binary {
		t.Errorf("binary file = %+v", d.Files[1])
	}
}

func TestStats(t *testing.T) {
	got := Parse(sample).Stats()
	want := Stats{Files: 1, Additions: 3, Deletions: 1}
	if got != want {
		t.Fatalf("Stats() = %+v, want %+v", got, want)
	}
}

func TestStatsAcrossFilesAndBinary(t *testing.T) {
	d := Parse(`diff --git a/a.txt b/a.txt
--- a/a.txt
+++ b/a.txt
@@ -1 +1 @@
-old
+new
diff --git a/logo.png b/logo.png
Binary files a/logo.png and b/logo.png differ
`)
	got := d.Stats()
	want := Stats{Files: 2, Additions: 1, Deletions: 1}
	if got != want {
		t.Fatalf("Stats() = %+v, want %+v", got, want)
	}
}

func TestSnippetIncludesNeighbours(t *testing.T) {
	d := Parse(sample)
	got := d.Snippet("main.go", 3, 1)
	if len(got) != 3 {
		t.Fatalf("got %d snippet lines, want 3", len(got))
	}
	if got[1].NewNo != 3 {
		t.Errorf("middle line = %d, want 3", got[1].NewNo)
	}
}
