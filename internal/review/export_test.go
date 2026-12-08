package review

import (
	"os"
	"path/filepath"
	"testing"
)

// exportFixture is a small review with two unresolved threads, one with
// replies, and one resolved thread that must never be exported.
func exportFixture() Review {
	var r Review
	first := NewComment("main.go", 12, "Use errors.Is here.")
	r.Comments = append(r.Comments, first)
	r.AddReply(first.ID, "Good catch.")
	r.AddReply(first.ID, "Fixed in latest.")
	second := NewComment("ui/view.go", 7, "Rename this variable.")
	r.Comments = append(r.Comments, second)
	done := NewComment("main.go", 3, "Already fixed.")
	r.Comments = append(r.Comments, done)
	r.SetResolved(done.ID, true)
	return r
}

func TestExportMarkdownExactContent(t *testing.T) {
	want := `# Nitpick export

Unresolved threads: 2

## main.go:12

Use errors.Is here.

Reply: Good catch.

Reply: Fixed in latest.

## ui/view.go:7

Rename this variable.
`
	if got := ExportMarkdown(exportFixture()); got != want {
		t.Fatalf("export markdown mismatch:\n got: %q\nwant: %q", got, want)
	}
}

func TestExportPatchExactContent(t *testing.T) {
	want := `diff --git a/main.go b/main.go
--- a/main.go
+++ b/main.go
@@ -12,0 +12,3 @@
+Use errors.Is here.
+Reply: Good catch.
+Reply: Fixed in latest.
diff --git a/ui/view.go b/ui/view.go
--- a/ui/view.go
+++ b/ui/view.go
@@ -7,0 +7,1 @@
+Rename this variable.
`
	if got := ExportPatch(exportFixture()); got != want {
		t.Fatalf("export patch mismatch:\n got: %q\nwant: %q", got, want)
	}
}

func TestExportWritesDeterministicPathsWithoutTouchingDraft(t *testing.T) {
	root := t.TempDir()
	draft := filepath.Join(root, ".nitpick", "review.json")
	if err := os.MkdirAll(filepath.Dir(draft), 0o755); err != nil {
		t.Fatal(err)
	}
	original := "{\"comments\":[]}\n"
	if err := os.WriteFile(draft, []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}

	r := exportFixture()
	mdPath, patchPath, err := Export(root, r)
	if err != nil {
		t.Fatalf("Export: %v", err)
	}
	wantMD, wantPatch := ExportPaths(root)
	if mdPath != wantMD || patchPath != wantPatch {
		t.Fatalf("paths = %q, %q; want %q, %q", mdPath, patchPath, wantMD, wantPatch)
	}

	md, err := os.ReadFile(mdPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(md) != ExportMarkdown(r) {
		t.Fatalf("export.md content = %q, want %q", md, ExportMarkdown(r))
	}
	patch, err := os.ReadFile(patchPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(patch) != ExportPatch(r) {
		t.Fatalf("export.patch content = %q, want %q", patch, ExportPatch(r))
	}

	gotDraft, err := os.ReadFile(draft)
	if err != nil {
		t.Fatal(err)
	}
	if string(gotDraft) != original {
		t.Fatalf("draft changed: got %q, want %q", gotDraft, original)
	}
	if len(r.Comments) != 3 {
		t.Fatalf("Export modified the review: %d comments", len(r.Comments))
	}
}

func TestExportOverwritesPreviousOutput(t *testing.T) {
	root := t.TempDir()
	mdPath, patchPath := ExportPaths(root)
	if err := os.MkdirAll(filepath.Dir(mdPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mdPath, []byte("stale"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(patchPath, []byte("stale"), 0o644); err != nil {
		t.Fatal(err)
	}

	r := Review{}
	first := NewComment("a.go", 1, "Only comment.")
	r.Comments = append(r.Comments, first)
	if _, _, err := Export(root, r); err != nil {
		t.Fatal(err)
	}
	md, err := os.ReadFile(mdPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(md) != ExportMarkdown(r) {
		t.Fatalf("stale markdown left behind: %q", md)
	}
}

func TestExportReplacesSymlinkedDestinations(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".nitpick")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	mdPath, patchPath := ExportPaths(root)
	for _, path := range []string{mdPath, patchPath} {
		victim := filepath.Join(root, filepath.Base(path)+".victim")
		if err := os.WriteFile(victim, []byte("untouched\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(victim, path); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := Export(root, exportFixture()); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{mdPath, patchPath} {
		victim := filepath.Join(root, filepath.Base(path)+".victim")
		got, err := os.ReadFile(victim)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != "untouched\n" {
			t.Errorf("%s changed to %q", victim, got)
		}
		info, err := os.Lstat(path)
		if err != nil {
			t.Fatal(err)
		}
		if !info.Mode().IsRegular() {
			t.Errorf("%s is %v, want a regular file", path, info.Mode())
		}
		if info.Mode().Perm() != 0o644 {
			t.Errorf("%s mode = %v, want 0644", path, info.Mode().Perm())
		}
	}
}
