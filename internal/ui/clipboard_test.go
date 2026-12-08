package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/HuntedRaven7/nitpick/internal/diffx"
	"github.com/HuntedRaven7/nitpick/internal/gitx"
	"github.com/HuntedRaven7/nitpick/internal/review"
)

// stubClipboardCommand replaces the platform tools with one local script. A
// nil script means no tool is available. Real clipboards are never touched.
func stubClipboardCommand(t *testing.T, script func(out string) string) string {
	t.Helper()
	old := clipboardTools
	t.Cleanup(func() { clipboardTools = old })
	out := filepath.Join(t.TempDir(), "clipboard.txt")
	if script == nil {
		clipboardTools = nil
		return out
	}
	path := filepath.Join(t.TempDir(), "clipboard-stub")
	body := "#!/bin/sh\n" + script(out) + "\n"
	if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	clipboardTools = []clipboardTool{{name: path}}
	return out
}

func clipboardTestModel(t *testing.T, root string, r review.Review) *model {
	t.Helper()
	m := New(root, filepath.Join(root, "review.json"), r, false, gitx.WorkingTree, "")
	m = send(m, diffLoadedMsg{diff: diffx.Parse(uiSampleDiff)})
	m.width, m.height = 100, 30
	m.resize()
	return m
}

func TestClipboardKeyCopiesExportMarkdown(t *testing.T) {
	r := review.Review{}
	r.Add(review.NewComment("a.txt", 2, "nit"))
	want := review.ExportMarkdown(r)
	out := stubClipboardCommand(t, func(path string) string {
		return fmt.Sprintf("/bin/cat > %q", path)
	})
	root := t.TempDir()
	m := clipboardTestModel(t, root, r)

	m = press(m, 'C')

	if !strings.Contains(m.status, "clipboard via ") {
		t.Fatalf("status = %q, want a clipboard confirmation", m.status)
	}
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("clipboard stub did not receive text: %v", err)
	}
	if string(got) != want {
		t.Fatalf("clipboard text = %q, want the export markdown %q", got, want)
	}
	if _, err := os.Stat(filepath.Join(root, ".nitpick", "export.md")); !os.IsNotExist(err) {
		t.Fatalf("export.md created on clipboard success: %v", err)
	}
}

func TestClipboardKeyFallsBackToExportFile(t *testing.T) {
	for _, tc := range []struct {
		name   string
		script func(string) string
	}{
		{name: "no tool"},
		{name: "failing tool", script: func(string) string { return "exit 1" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := review.Review{}
			r.Add(review.NewComment("a.txt", 2, "nit"))
			out := stubClipboardCommand(t, tc.script)
			root := t.TempDir()
			m := clipboardTestModel(t, root, r)

			m = press(m, 'C')

			if !strings.Contains(m.status, "clipboard unavailable") || !strings.Contains(m.status, "export.md") {
				t.Fatalf("status = %q, want a clear fallback to export.md", m.status)
			}
			mdPath, _ := review.ExportPaths(root)
			got, err := os.ReadFile(mdPath)
			if err != nil {
				t.Fatalf("fallback did not write export.md: %v", err)
			}
			if want := review.ExportMarkdown(r); string(got) != want {
				t.Fatalf("export.md = %q, want %q", got, want)
			}
			if _, err := os.Stat(out); !os.IsNotExist(err) {
				t.Fatalf("failing clipboard tool received text: %v", err)
			}
		})
	}
}

func TestClipboardKeyWithNoUnresolvedComments(t *testing.T) {
	root := t.TempDir()
	m := clipboardTestModel(t, root, review.Review{})

	m = press(m, 'C')

	if m.status != "no unresolved comments to export" {
		t.Fatalf("status = %q", m.status)
	}
	mdPath, _ := review.ExportPaths(root)
	if _, err := os.Stat(mdPath); !os.IsNotExist(err) {
		t.Fatalf("export.md created with no unresolved comments: %v", err)
	}
}
