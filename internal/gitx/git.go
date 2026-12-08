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
	PR          Source = "pr"
)

// Labels for the startup picker, in display order.
var Sources = []Source{WorkingTree, Staged, Ref, PR}

func (s Source) Label() string {
	switch s {
	case WorkingTree:
		return "Working tree (staged + unstaged vs HEAD)"
	case Staged:
		return "Staged only (index vs HEAD)"
	case Ref:
		return "Ref vs HEAD (e.g. main)"
	case PR:
		return "GitHub PR (number or URL)"
	default:
		return string(s)
	}
}

// FileAction changes the git state of a single file.
type FileAction string

const (
	StageFile   FileAction = "stage"
	UnstageFile FileAction = "unstage"
	DiscardFile FileAction = "discard"
)

// FileActions are the menu entries, in display order.
var FileActions = []FileAction{StageFile, UnstageFile, DiscardFile}

func (a FileAction) Label() string {
	switch a {
	case StageFile:
		return "Stage file"
	case UnstageFile:
		return "Unstage file"
	case DiscardFile:
		return "Discard all changes to file"
	default:
		return string(a)
	}
}

// Verb is the past-tense label used in status messages.
func (a FileAction) Verb() string {
	switch a {
	case StageFile:
		return "staged"
	case UnstageFile:
		return "unstaged"
	case DiscardFile:
		return "discarded"
	default:
		return string(a)
	}
}

// Apply runs the action on path in the repository rooted at root.
func (a FileAction) Apply(root, path string) error {
	switch a {
	case StageFile:
		return runQuiet(root, "add", "--", literalPath(path))
	case UnstageFile:
		return runQuiet(root, "restore", "--staged", "--", literalPath(path))
	case DiscardFile:
		return discard(root, path)
	default:
		return fmt.Errorf("unknown file action %q", a)
	}
}

// discard returns the file to HEAD. A path unknown to git has no HEAD or index
// entry, so it can only be removed from disk.
func discard(root, path string) error {
	if hasInHEAD(root, path) || hasInIndex(root, path) {
		return runQuiet(root, "restore", "--source=HEAD", "--staged", "--worktree", "--", literalPath(path))
	}
	return runQuiet(root, "clean", "-f", "--", literalPath(path))
}

func hasInHEAD(root, path string) bool {
	_, err := run(root, "cat-file", "-e", "HEAD:"+path)
	return err == nil
}

func hasInIndex(root, path string) bool {
	_, err := run(root, "ls-files", "--error-unmatch", "--", literalPath(path))
	return err == nil
}

func runQuiet(dir string, args ...string) error {
	_, err := run(dir, args...)
	return err
}

// literalPath keeps diff-derived file names from being read as pathspec magic.
func literalPath(path string) string {
	return ":(literal)" + path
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
	case PR:
		selector := strings.TrimSpace(ref)
		if selector == "" {
			return runGH(root, "pr", "diff")
		}
		return runGH(root, "pr", "diff", selector)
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

func runGH(dir string, args ...string) (string, error) {
	return runCmdInput("gh", dir, "", args...)
}

// runGHInput runs gh with input fed to standard input (used by gh api --input -).
func runGHInput(dir, input string, args ...string) (string, error) {
	return runCmdInput("gh", dir, input, args...)
}

func runCmd(bin, dir string, args ...string) (string, error) {
	return runCmdInput(bin, dir, "", args...)
}

func runCmdInput(bin, dir, input string, args ...string) (string, error) {
	cmd := exec.Command(bin, args...)
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(input)
	out, err := cmd.Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return "", fmt.Errorf("%s %s: %s", bin, strings.Join(args, " "), strings.TrimSpace(string(ee.Stderr)))
		}
		return "", fmt.Errorf("%s %s: %w", bin, strings.Join(args, " "), err)
	}
	return string(out), nil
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
