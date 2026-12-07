// Package gitx locates a repository and produces the raw diff for a review.
package gitx

import (
	"fmt"
	"os/exec"
	"strings"
)

// Source identifies which comparison a review is based on.
type Source string

const (
	WorkingTree Source = "working-tree"
	Staged      Source = "staged"
	Ref         Source = "ref"
)

// Labels for the startup picker, in display order.
var Sources = []Source{WorkingTree, Staged, Ref}

func (s Source) Label() string {
	switch s {
	case WorkingTree:
		return "Working tree (staged + unstaged vs HEAD)"
	case Staged:
		return "Staged only (index vs HEAD)"
	case Ref:
		return "Ref vs HEAD (e.g. main)"
	default:
		return string(s)
	}
}

// RepoRoot returns the top-level directory of the repository containing dir.
func RepoRoot(dir string) (string, error) {
	out, err := run(dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", fmt.Errorf("not inside a git repository: %w", err)
	}
	return strings.TrimSpace(out), nil
}

// Diff returns a color-free unified diff for the requested source.
func Diff(root string, source Source, ref string) (string, error) {
	switch source {
	case WorkingTree:
		base, err := run(root, "diff", "--no-color", "HEAD")
		if err != nil {
			return "", err
		}
		return base + untrackedDiffs(root), nil
	case Staged:
		return run(root, "diff", "--no-color", "--cached")
	case Ref:
		ref = strings.TrimSpace(ref)
		if ref == "" {
			ref = "main"
		}
		if _, err := run(root, "rev-parse", "--verify", "--quiet", ref+"^{commit}"); err != nil {
			return "", fmt.Errorf("unknown ref %q: %w", ref, err)
		}
		return run(root, "diff", "--no-color", ref+"...HEAD")
	default:
		return "", fmt.Errorf("unknown diff source %q", source)
	}
}

// untrackedDiffs renders new files as additions from /dev/null. git diff does
// not include untracked paths, and agents create new files.
func untrackedDiffs(root string) string {
	out, err := run(root, "ls-files", "--others", "--exclude-standard", "-z")
	if err != nil || out == "" {
		return ""
	}
	var b strings.Builder
	for _, path := range strings.Split(out, "\x00") {
		if path == "" {
			continue
		}
		cmd := exec.Command("git", "diff", "--no-index", "--no-color", "--", "/dev/null", path)
		cmd.Dir = root
		diff, err := cmd.Output()
		if err != nil {
			if ee, ok := err.(*exec.ExitError); !ok || ee.ExitCode() != 1 {
				continue
			}
		}
		b.Write(diff)
	}
	return b.String()
}

func run(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return "", fmt.Errorf("git %s: %s", strings.Join(args, " "), strings.TrimSpace(string(ee.Stderr)))
		}
		return "", fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	return string(out), nil
}
