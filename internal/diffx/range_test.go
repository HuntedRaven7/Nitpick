package diffx

import "testing"

func TestSnippetRangeCoversEveryLineInTheSpan(t *testing.T) {
	d := Parse(`diff --git a/a.txt b/a.txt
--- a/a.txt
+++ b/a.txt
@@ -1,3 +1,4 @@
 one
-old
+new
 three
+four
`)
	lines := d.SnippetRange("a.txt", 1, 3, 0)
	var got []string
	for _, l := range lines {
		got = append(got, l.Content)
	}
	want := []string{"one", "old", "new", "three"}
	if len(got) != len(want) {
		t.Fatalf("snippet = %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("snippet = %q, want %q", got, want)
		}
	}
	if lines := d.SnippetRange("a.txt", 1, 1, 1); len(lines) == 0 {
		t.Fatal("padded single-line range returned no snippet")
	}
	if lines := d.SnippetRange("missing.txt", 1, 2, 0); len(lines) != 0 {
		t.Fatalf("unknown file returned %d lines", len(lines))
	}
}
