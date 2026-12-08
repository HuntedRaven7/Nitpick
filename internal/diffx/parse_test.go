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

func TestParseQuotedPaths(t *testing.T) {
	d := Parse(`diff --git "a/caf\303\251.txt" "b/caf\303\251.txt"
index 489ce0f..3e5126c 100644
--- "a/caf\303\251.txt"
+++ "b/caf\303\251.txt"
@@ -1 +1 @@
-old
+new
diff --git a/plain.txt b/plain.txt
--- a/plain.txt
+++ b/plain.txt
@@ -1 +1 @@
-old
+new
diff --git a/file with spaces.txt b/file with spaces.txt
--- a/file with spaces.txt	
+++ b/file with spaces.txt	
@@ -1 +1 @@
-old
+new
diff --git "a/logo\303\251.png" "b/logo\303\251.png"
Binary files "a/logo\303\251.png" and "b/logo\303\251.png" differ
`)
	want := []string{"café.txt", "plain.txt", "file with spaces.txt", "logoé.png"}
	if len(d.Files) != len(want) {
		t.Fatalf("got %d files, want %d", len(d.Files), len(want))
	}
	for i, path := range want {
		if d.Files[i].Path != path {
			t.Errorf("file %d path = %q, want %q", i, d.Files[i].Path, path)
		}
	}
}

func TestParseHunkHeadingWithSectionText(t *testing.T) {
	oldNo, newNo := hunkStarts("@@ -4,5 +4,5 @@ # - Section")
	if oldNo != 4 || newNo != 4 {
		t.Errorf("hunkStarts(custom heading) = %d, %d, want 4, 4", oldNo, newNo)
	}
	oldNo, newNo = hunkStarts("@@ -12,3 +20,7 @@ func example()")
	if oldNo != 12 || newNo != 20 {
		t.Errorf("hunkStarts(normal heading) = %d, %d, want 12, 20", oldNo, newNo)
	}
	d := Parse("@@ -4,5 +4,5 @@ # - Section\n context\n+added\n")
	lines := d.Files[0].Hunks[0].Lines
	if lines[0].OldNo != 4 || lines[0].NewNo != 4 || lines[1].NewNo != 5 {
		t.Errorf("parsed line numbers = %+v, %+v, want context 4/4 and added 5", lines[0], lines[1])
	}
}
