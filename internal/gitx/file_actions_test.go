package gitx

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func gitOut(t *testing.T, root string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func writeFile(t *testing.T, root, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestStageAndUnstageFile(t *testing.T) {
	root := initRepo(t)
	writeFile(t, root, "tracked.txt", "old\nnew\n")
	writeFile(t, root, "new.txt", "fresh\n")

	if err := StageFile.Apply(root, "tracked.txt"); err != nil {
		t.Fatal(err)
	}
	if err := StageFile.Apply(root, "new.txt"); err != nil {
		t.Fatal(err)
	}
	staged := gitOut(t, root, "diff", "--cached", "--name-only")
	if !strings.Contains(staged, "new.txt") || !strings.Contains(staged, "tracked.txt") || len(strings.Split(staged, "\n")) != 2 {
		t.Fatalf("staged files = %q, want tracked.txt and new.txt", staged)
	}

	if err := UnstageFile.Apply(root, "tracked.txt"); err != nil {
		t.Fatal(err)
	}
	if got := gitOut(t, root, "diff", "--cached", "--name-only"); got != "new.txt" {
		t.Errorf("staged after unstage = %q, want new.txt", got)
	}
	if got := gitOut(t, root, "diff", "--name-only"); got != "tracked.txt" {
		t.Errorf("unstaged changes = %q, want tracked.txt", got)
	}

	if err := UnstageFile.Apply(root, "new.txt"); err != nil {
		t.Fatal(err)
	}
	if got := gitOut(t, root, "diff", "--cached", "--name-only"); got != "" {
		t.Errorf("staged after unstage of new file = %q, want empty", got)
	}
	if got := gitOut(t, root, "status", "--porcelain"); !strings.Contains(got, "?? new.txt") {
		t.Errorf("status = %q, want untracked new.txt", got)
	}
}

func TestDiscardFile(t *testing.T) {
	cases := []struct {
		name    string
		path    string
		setup   func(t *testing.T, root string)
		content string
	}{
		{
			name:    "modified unstaged",
			path:    "tracked.txt",
			setup:   func(t *testing.T, root string) { writeFile(t, root, "tracked.txt", "old\nchanged\n") },
			content: "old\n",
		},
		{
			name: "modified staged",
			path: "tracked.txt",
			setup: func(t *testing.T, root string) {
				writeFile(t, root, "tracked.txt", "old\nchanged\n")
				gitOut(t, root, "add", "tracked.txt")
			},
			content: "old\n",
		},
		{
			name:    "untracked",
			path:    "scratch.txt",
			setup:   func(t *testing.T, root string) { writeFile(t, root, "scratch.txt", "fresh\n") },
			content: "",
		},
		{
			name: "newly added",
			path: "scratch.txt",
			setup: func(t *testing.T, root string) {
				writeFile(t, root, "scratch.txt", "fresh\n")
				gitOut(t, root, "add", "scratch.txt")
			},
			content: "",
		},
		{
			name:    "deleted",
			path:    "tracked.txt",
			setup:   func(t *testing.T, root string) { os.Remove(filepath.Join(root, "tracked.txt")) },
			content: "old\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := initRepo(t)
			tc.setup(t, root)
			if err := DiscardFile.Apply(root, tc.path); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(filepath.Join(root, tc.path))
			if tc.content == "" {
				if !os.IsNotExist(err) {
					t.Fatalf("file still exists after discard: %q (%v)", data, err)
				}
			} else if err != nil || string(data) != tc.content {
				t.Fatalf("content = %q, want %q (%v)", data, tc.content, err)
			}
			if got := gitOut(t, root, "status", "--porcelain"); got != "" {
				t.Errorf("status after discard = %q, want clean", got)
			}
		})
	}
}

func TestUnknownFileAction(t *testing.T) {
	if err := FileAction("explode").Apply(t.TempDir(), "a.txt"); err == nil {
		t.Fatal("unknown action succeeded")
	}
}

func TestDiscardFileTreatsPathspecMagicLiterally(t *testing.T) {
	magic := ":(exclude)keep.txt"
	t.Run("tracked path", func(t *testing.T) {
		root := initRepo(t)
		writeFile(t, root, magic, "magic\n")
		gitOut(t, root, "add", ":(literal)"+magic)
		gitOut(t, root, "commit", "-qm", "add magic path")
		writeFile(t, root, magic, "magic changed\n")
		writeFile(t, root, "tracked.txt", "changed\n")
		writeFile(t, root, "u.txt", "untracked\n")
		if err := DiscardFile.Apply(root, magic); err != nil {
			t.Fatal(err)
		}
		if got, err := os.ReadFile(filepath.Join(root, "tracked.txt")); err != nil || string(got) != "changed\n" {
			t.Errorf("tracked.txt = %q, %v; want unchanged edited content", got, err)
		}
		if got, err := os.ReadFile(filepath.Join(root, "u.txt")); err != nil || string(got) != "untracked\n" {
			t.Errorf("u.txt = %q, %v; want unchanged untracked content", got, err)
		}
		if got, err := os.ReadFile(filepath.Join(root, magic)); err != nil || string(got) != "magic\n" {
			t.Errorf("magic path = %q, %v; want HEAD content", got, err)
		}
	})
	t.Run("untracked path", func(t *testing.T) {
		root := t.TempDir()
		gitOut(t, root, "init", "-q")
		writeFile(t, root, "keep.txt", "keep\n")
		writeFile(t, root, magic, "new\n")
		writeFile(t, root, "u.txt", "untracked\n")
		if err := DiscardFile.Apply(root, magic); err != nil {
			t.Fatal(err)
		}
		if got, err := os.ReadFile(filepath.Join(root, "keep.txt")); err != nil || string(got) != "keep\n" {
			t.Errorf("keep.txt = %q, %v; want unchanged content", got, err)
		}
		if _, err := os.Stat(filepath.Join(root, "u.txt")); err != nil {
			t.Errorf("u.txt was removed: %v", err)
		}
		if _, err := os.Stat(filepath.Join(root, magic)); !os.IsNotExist(err) {
			t.Errorf("magic path still exists: %v", err)
		}
	})
}
