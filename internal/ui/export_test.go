package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/HuntedRaven7/nitpick/internal/diffx"
	"github.com/HuntedRaven7/nitpick/internal/gitx"
	"github.com/HuntedRaven7/nitpick/internal/review"
)

func TestExportKeyWritesFilesAndLeavesDraftUnchanged(t *testing.T) {
	root := t.TempDir()
	r := review.Review{}
	first := review.NewComment("a.txt", 1, "First thread")
	r.Comments = append(r.Comments, first)
	r.AddReply(first.ID, "Follow-up")
	second := review.NewComment("a.txt", 2, "Second thread")
	r.Comments = append(r.Comments, second)
	done := review.NewComment("a.txt", 3, "Already resolved")
	r.Comments = append(r.Comments, done)
	r.SetResolved(done.ID, true)

	draft := filepath.Join(root, "review.json")
	if err := os.WriteFile(draft, []byte(`{"original":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	m := New(root, draft, r, false, gitx.WorkingTree, "")
	m = send(m, diffLoadedMsg{diff: diffx.Parse(uiSampleDiff)})
	m.width, m.height = 100, 30
	m.resize()

	m, cmd := pressWithCmd(m, 'E')
	if cmd != nil {
		t.Fatalf("E returned a command; expected a synchronous export")
	}
	wantStatus := "exported 2 comment(s) to export.md and export.patch"
	if m.status != wantStatus {
		t.Fatalf("status = %q, want %q", m.status, wantStatus)
	}

	mdPath, patchPath := review.ExportPaths(root)
	md, err := os.ReadFile(mdPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(md) != review.ExportMarkdown(r) {
		t.Fatalf("export.md = %q, want %q", md, review.ExportMarkdown(r))
	}
	patch, err := os.ReadFile(patchPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(patch) != review.ExportPatch(r) {
		t.Fatalf("export.patch = %q, want %q", patch, review.ExportPatch(r))
	}
	exported := string(md) + string(patch)
	for _, body := range []string{"First thread", "Follow-up", "Second thread"} {
		if !strings.Contains(exported, body) {
			t.Errorf("export missing %q", body)
		}
	}
	if strings.Contains(exported, "Already resolved") {
		t.Errorf("export included a resolved thread")
	}

	got, err := os.ReadFile(draft)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != `{"original":true}` {
		t.Fatalf("draft changed: got %q", got)
	}
}

func TestExportKeyWithNoUnresolvedComments(t *testing.T) {
	root := t.TempDir()
	r := review.Review{}
	c := review.NewComment("a.txt", 1, "Resolved comment")
	r.Comments = append(r.Comments, c)
	r.SetResolved(c.ID, true)
	m := New(root, filepath.Join(root, "review.json"), r, false, gitx.WorkingTree, "")
	m = send(m, diffLoadedMsg{diff: diffx.Parse(uiSampleDiff)})

	m, cmd := pressWithCmd(m, 'E')
	if cmd != nil || m.status != "no unresolved comments to export" {
		t.Fatalf("status = %q, cmd = %v", m.status, cmd)
	}
	if _, err := os.Stat(filepath.Join(root, ".nitpick", "export.md")); !os.IsNotExist(err) {
		t.Fatalf("export.md created with no unresolved comments: %v", err)
	}
}
