package review

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ExportPaths returns the deterministic locations of the review export files.
// They live beside the draft, which the repository already ignores.
func ExportPaths(root string) (markdown, patch string) {
	return exportPaths(filepath.Join(root, ".nitpick"))
}

func exportPaths(dir string) (markdown, patch string) {
	return filepath.Join(dir, "export.md"), filepath.Join(dir, "export.patch")
}

// writeFileAtomic replaces a file through a temporary file in the same
// directory. A symlink at path is replaced instead of followed.
func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".nitpick-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(perm); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

// Export writes the unresolved threads to the markdown and patch-style export
// files. Resolved threads are excluded, and neither the review nor its draft
// is modified.
func Export(root string, r Review) (markdown, patch string, err error) {
	return ExportTo(filepath.Join(root, ".nitpick"), r)
}

// ExportTo writes the same export files into an explicit directory. It backs
// both the in-TUI export and nitpick --export.
func ExportTo(dir string, r Review) (markdown, patch string, err error) {
	markdown = filepath.Join(dir, "export.md")
	patch = filepath.Join(dir, "export.patch")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", "", err
	}
	if err := writeFileAtomic(markdown, []byte(ExportMarkdown(r)), 0o644); err != nil {
		return "", "", err
	}
	if err := writeFileAtomic(patch, []byte(ExportPatch(r)), 0o644); err != nil {
		return "", "", err
	}
	return markdown, patch, nil
}

// ExportMarkdown renders the unresolved threads as markdown. Output is
// deterministic: no timestamps, IDs, or repository-specific data is included.
func ExportMarkdown(r Review) string {
	threads := Unresolved(r)
	var b strings.Builder
	b.WriteString("# Nitpick export\n\n")
	fmt.Fprintf(&b, "Unresolved threads: %d\n", len(threads))
	for _, c := range threads {
		fmt.Fprintf(&b, "\n## %s", c.Anchor())
		if tag := c.Tag(); tag != "" {
			fmt.Fprintf(&b, " %s", tag)
		}
		b.WriteString("\n\n")
		if c.EndLine > c.Line && strings.TrimSpace(c.LineContent) != "" {
			b.WriteString("````diff\n")
			b.WriteString(strings.TrimRight(c.LineContent, "\n"))
			b.WriteString("\n````\n\n")
		}
		b.WriteString(strings.TrimSpace(c.Body))
		b.WriteByte('\n')
		for _, reply := range c.Replies {
			fmt.Fprintf(&b, "\nReply: %s\n", strings.TrimSpace(reply.Body))
		}
	}
	return b.String()
}

// ExportPatch renders the unresolved threads as patch-style text. Each thread
// becomes a hunk that adds its comment and replies at the commented line.
func ExportPatch(r Review) string {
	var b strings.Builder
	for _, c := range Unresolved(r) {
		lines := exportLines(c)
		fmt.Fprintf(&b, "diff --git a/%s b/%s\n", c.File, c.File)
		fmt.Fprintf(&b, "--- a/%s\n+++ b/%s\n", c.File, c.File)
		fmt.Fprintf(&b, "@@ -%d,0 +%d,%d @@\n", c.Line, c.Line, len(lines))
		for _, line := range lines {
			fmt.Fprintf(&b, "+%s\n", line)
		}
	}
	return b.String()
}

// exportLines flattens a thread into the text lines a patch hunk adds.
func exportLines(c Comment) []string {
	var lines []string
	if c.Line == 0 || c.EndLine > c.Line || strings.TrimSpace(c.Type) != "" {
		lines = append(lines, "nitpick: "+c.Anchor())
		if tag := strings.TrimSpace(c.Type); tag != "" {
			lines = append(lines, "nitpick-tag: "+tag)
		}
	}
	if c.EndLine > c.Line && strings.TrimSpace(c.LineContent) != "" {
		for _, line := range strings.Split(strings.TrimRight(c.LineContent, "\n"), "\n") {
			lines = append(lines, "snippet: "+line)
		}
	}
	for _, line := range strings.Split(strings.TrimSpace(c.Body), "\n") {
		lines = append(lines, line)
	}
	for _, reply := range c.Replies {
		parts := strings.Split(strings.TrimSpace(reply.Body), "\n")
		parts[0] = "Reply: " + parts[0]
		lines = append(lines, parts...)
	}
	return lines
}
