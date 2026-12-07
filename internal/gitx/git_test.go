package gitx

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func initRepo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for _, args := range [][]string{
		{"init", "-q"},
		{"config", "user.email", "t@e.com"},
		{"config", "user.name", "T"},
	} {
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "tracked.txt"), []byte("old\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"add", "tracked.txt"}, {"commit", "-qm", "init"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	return root
}

func TestRepoRoot(t *testing.T) {
	root := initRepo(t)
	got, err := RepoRoot(root)
	if err != nil || filepath.Clean(got) != filepath.Clean(root) {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestWorkingTreeIncludesUntracked(t *testing.T) {
	root := initRepo(t)
	if err := os.WriteFile(filepath.Join(root, "tracked.txt"), []byte("new\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "brand-new.txt"), []byte("fresh\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	diff, err := Diff(root, WorkingTree, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"tracked.txt", "brand-new.txt", "+fresh"} {
		if !strings.Contains(diff, want) {
			t.Errorf("diff missing %q:\n%s", want, diff)
		}
	}
}

func TestRefRequiresExistingCommit(t *testing.T) {
	root := initRepo(t)
	if _, err := Diff(root, Ref, "does-not-exist"); err == nil {
		t.Error("expected an error for an unknown ref")
	}
}

const prDiff = `diff --git a/internal/foo.go b/internal/foo.go
index 1111111..2222222 100644
--- a/internal/foo.go
+++ b/internal/foo.go
@@ -1,2 +1,3 @@
 package foo
+// review me
 func Foo() {}
`

func stubGH(t *testing.T, script string) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "gh")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestPRDiffSelector(t *testing.T) {
	root := initRepo(t)
	argsFile := filepath.Join(t.TempDir(), "args")
	stubGH(t, "printf '%s\\n' \"$@\" > \"$NITPICK_GH_ARGS\"\nprintf '%s\\n' \"$NITPICK_GH_DIFF\"")
	t.Setenv("NITPICK_GH_ARGS", argsFile)
	t.Setenv("NITPICK_GH_DIFF", prDiff)

	for _, tc := range []struct {
		name     string
		selector string
		wantArgs string
	}{
		{"number", " 14 ", "pr\ndiff\n14\n"},
		{"url", "https://github.com/owner/repo/pull/14", "pr\ndiff\nhttps://github.com/owner/repo/pull/14\n"},
		{"current branch", "", "pr\ndiff\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Diff(root, PR, tc.selector)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(got, "+++ b/internal/foo.go") {
				t.Errorf("diff = %q", got)
			}
			args, err := os.ReadFile(argsFile)
			if err != nil {
				t.Fatal(err)
			}
			if string(args) != tc.wantArgs {
				t.Errorf("gh args = %q, want %q", args, tc.wantArgs)
			}
		})
	}
}

func TestPRDiffReportsGHError(t *testing.T) {
	root := initRepo(t)
	stubGH(t, "echo 'not authorized' >&2; exit 1")
	if _, err := Diff(root, PR, "14"); err == nil || !strings.Contains(err.Error(), "gh pr diff 14: not authorized") {
		t.Fatalf("err = %v", err)
	}
}
