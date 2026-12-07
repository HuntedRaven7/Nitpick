package review

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDraftPathKeepsDefaultAndNamesDrafts(t *testing.T) {
	root := t.TempDir()
	def, err := DraftPath(root, "")
	if err != nil || def != filepath.Join(root, ".nitpick", "review.json") {
		t.Fatalf("default path = %q, err = %v", def, err)
	}
	blank, err := DraftPath(root, "   ")
	if err != nil || blank != def {
		t.Fatalf("blank name path = %q, err = %v", blank, err)
	}

	got, err := DraftPath(root, "API Review!")
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(root, ".nitpick", "drafts", "api-review.json")
	if got != want {
		t.Fatalf("named path = %q, want %q", got, want)
	}

	if p, err := DraftPath(root, ".."); err == nil {
		t.Fatalf("expected error for %q, got %q", "..", p)
	}
}

func TestNamedDraftStaysInsideDraftDirectory(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"../escape", "/abs", "a/b", `..\win`} {
		path, err := DraftPath(root, name)
		if err != nil {
			continue
		}
		if !IsNamedDraftPath(path, root) {
			t.Errorf("path %q for name %q escaped the draft directory", path, name)
		}
	}
	if IsNamedDraftPath(DefaultDraftPath(root), root) {
		t.Error("default draft must not count as a named draft")
	}
}

func TestDraftsListsDefaultAndNamedFiles(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".nitpick", "drafts")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"bravo.json", "alpha.json", "notes.txt"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "subdir.json"), 0o700); err != nil {
		t.Fatal(err)
	}

	drafts, err := Drafts(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(drafts) != 3 {
		t.Fatalf("drafts = %+v, want default plus two named", drafts)
	}
	if drafts[0].Name != "" || drafts[0].Path != DefaultDraftPath(root) {
		t.Errorf("first draft = %+v, want default", drafts[0])
	}
	if drafts[1].Name != "alpha" || drafts[2].Name != "bravo" {
		t.Errorf("named drafts out of order: %+v", drafts[1:])
	}
}

func TestDraftsWithNoFilesReturnsDefault(t *testing.T) {
	drafts, err := Drafts(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if len(drafts) != 1 || drafts[0].Name != "" {
		t.Fatalf("drafts = %+v, want just the default", drafts)
	}
}

func TestNamedDraftRoundTrip(t *testing.T) {
	root := t.TempDir()
	path, err := DraftPath(root, "second pass")
	if err != nil {
		t.Fatal(err)
	}
	r := Review{}
	r.Add(NewComment("main.go", 3, "named draft comment"))
	if err := Save(path, r); err != nil {
		t.Fatal(err)
	}

	other, err := DraftPath(root, "first pass")
	if err != nil {
		t.Fatal(err)
	}
	first := Review{}
	first.Add(NewComment("main.go", 1, "default comment"))
	if err := Save(DefaultDraftPath(root), first); err != nil {
		t.Fatal(err)
	}

	loaded, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.Comments) != 1 || loaded.Comments[0].Body != "named draft comment" {
		t.Fatalf("loaded = %+v", loaded.Comments)
	}
	def, err := Load(DefaultDraftPath(root))
	if err != nil {
		t.Fatal(err)
	}
	if len(def.Comments) != 1 || def.Comments[0].Body != "default comment" {
		t.Fatalf("default = %+v", def.Comments)
	}
	if _, err := os.Stat(other); !os.IsNotExist(err) {
		t.Errorf("unrelated draft should not exist: %v", err)
	}
}
