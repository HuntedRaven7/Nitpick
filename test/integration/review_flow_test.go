package integration

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/HuntedRaven7/nitpick/internal/agent"
	"github.com/HuntedRaven7/nitpick/internal/diffx"
	"github.com/HuntedRaven7/nitpick/internal/gitx"
	"github.com/HuntedRaven7/nitpick/internal/review"
)

func gitIn(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v: %s", strings.Join(args, " "), err, out)
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// TestReviewFlowAcrossPackages proves that git discovery, diff parsing,
// comment persistence, prompt formatting and agent delivery cooperate.
func TestReviewFlowAcrossPackages(t *testing.T) {
	root := t.TempDir()
	gitIn(t, root, "init", "-q")
	gitIn(t, root, "config", "user.email", "test@example.com")
	gitIn(t, root, "config", "user.name", "Test")
	writeFile(t, filepath.Join(root, "tracked.go"), "package main\n")
	gitIn(t, root, "add", "tracked.go")
	gitIn(t, root, "commit", "-qm", "init")
	writeFile(t, filepath.Join(root, "tracked.go"), "package main\n\nfunc added() {}\n")
	writeFile(t, filepath.Join(root, "brand-new.go"), "package main\n\nfunc fresh() {}\n")

	repo, err := gitx.RepoRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := gitx.Diff(repo, gitx.WorkingTree, "")
	if err != nil {
		t.Fatal(err)
	}
	d := diffx.Parse(raw)
	stats := d.Stats()
	if stats.Files < 2 || stats.Additions < 3 {
		t.Fatalf("stats = %+v, diff:\n%s", stats, raw)
	}

	line := -1
	for _, f := range d.Files {
		for _, h := range f.Hunks {
			for _, l := range h.Lines {
				if l.Kind == diffx.Added && strings.Contains(l.Content, "added") {
					line = l.NewNo
				}
			}
		}
	}
	if line <= 0 {
		t.Fatalf("no added line found in diff:\n%s", raw)
	}

	c := review.NewComment("tracked.go", line, "why did you add this?")
	var r review.Review
	r.Add(c)
	draft := filepath.Join(repo, ".nitpick", "review.json")
	if err := review.Save(draft, r); err != nil {
		t.Fatal(err)
	}
	loaded, err := review.Load(draft)
	if err != nil || len(loaded.Comments) != 1 {
		t.Fatalf("loaded = %+v, %v", loaded, err)
	}
	prompt := review.Format(loaded, d, filepath.Base(repo))
	for _, want := range []string{"tracked.go", "why did you add this?", "func added()"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt missing %q:\n%s", want, prompt)
		}
	}

	bin := t.TempDir()
	logFile := filepath.Join(bin, "agent-args.log")
	stdinFile := filepath.Join(bin, "agent-stdin.log")
	writeFile(t, filepath.Join(bin, "opencode"), "#!/bin/sh\nprintf '%s\\n' \"$*\" >> "+logFile+"\ncat > "+stdinFile+"\n")
	if err := os.Chmod(filepath.Join(bin, "opencode"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	if err := (agent.Opencode{}).Send(context.Background(), repo, "ses_test", prompt); err != nil {
		t.Fatal(err)
	}
	args, err := os.ReadFile(logFile)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(args), "--session ses_test") || strings.Contains(string(args), "why did you add this?") {
		t.Errorf("delivered args = %q, want session flag and no prompt", args)
	}
	delivered, err := os.ReadFile(stdinFile)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(delivered), "why did you add this?") || !strings.Contains(string(delivered), "func added()") {
		t.Errorf("delivered stdin = %q, want the formatted prompt", delivered)
	}
}
