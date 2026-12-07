package model

import (
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/HuntedRaven7/nitpick/internal/gitx"
	reviewpkg "github.com/HuntedRaven7/nitpick/internal/review"
	"github.com/HuntedRaven7/nitpick/internal/ui"
)

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v: %s", strings.Join(args, " "), err, out)
	}
}

// classifyReal maps the rendered view to the abstract state used above. It is
// deliberately coarse: it only needs to identify which screen is showing.
func classifyReal(content string) screen {
	switch {
	case strings.Contains(content, "Nitpick review: ") || strings.Contains(content, "Delivery failed"):
		return done
	case strings.Contains(content, "Which worktree"):
		return worktree
	case strings.Contains(content, "Choose a source") || strings.Contains(content, "Working tree (staged"):
		return source
	case strings.Contains(content, "Ref to compare") || strings.Contains(content, "Pull request to review"):
		return ref
	case strings.Contains(content, "Choose a session"):
		return session
	case strings.Contains(content, "Review drafts"):
		return draft
	case strings.Contains(content, "Action for "):
		return fileAction
	case strings.Contains(content, "Discard changes to"):
		return confirmDiscard
	case strings.Contains(content, "Send comments to"):
		return confirmSend
	case strings.Contains(content, "Keyboard help"):
		return help
	case strings.Contains(content, "FILE: "):
		return fileView
	case strings.Contains(content, "Comment on ") || strings.Contains(content, "Reply to comment"):
		return review
	case strings.Contains(content, "COMMENTS") && strings.Contains(content, "FILES"):
		return review
	case strings.Contains(strings.ToLower(content), "dry run") || strings.Contains(strings.ToLower(content), "comments sent"):
		return done
	default:
		return invalid
	}
}

// TestModelMatchesRealUI fires the same deterministic command sequence at the
// abstract model and the real Bubble Tea model and compares the screen after
// each step. It is a small differential oracle, not a full DST harness: time
// and process scheduling are not controlled, but the input sequence is seeded
// and reproduced exactly.
func TestModelMatchesRealUI(t *testing.T) {
	repo := t.TempDir()
	runGit(t, repo, "init", "-q")
	runGit(t, repo, "config", "user.email", "model@example.com")
	runGit(t, repo, "config", "user.name", "Model")
	if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("old\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, "add", "a.txt")
	runGit(t, repo, "commit", "-qm", "init")
	if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("old\nnew\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	draft := filepath.Join(repo, ".nitpick", "review.json")
	var real tea.Model = ui.New(repo, draft, reviewpkg.Review{}, true, gitx.WorkingTree, "")
	real, cmd := real.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	if cmd != nil {
		real, _ = real.Update(cmd())
	}
	if cmd := real.Init(); cmd != nil {
		real, _ = real.Update(cmd())
	}
	press := func(key string) {
		switch key {
		case "enter":
			real, _ = real.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
		case "esc":
			real, _ = real.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
		default:
			real, _ = real.Update(tea.KeyPressMsg{Code: []rune(key)[0], Text: key})
		}
	}
	// Add one comment so 's' always opens the session picker.
	press("c")
	for _, r := range "why" {
		press(string(r))
	}
	real, _ = real.Update(tea.KeyPressMsg{Code: tea.KeyEnter})

	// Modal overlays and the draft picker carry hidden state that this coarse
	// classifier cannot observe; the differential oracle covers the review,
	// file-view and delivery states that are directly visible.
	keys := []string{"j", "k", "p", "esc", "enter", "s", "w", "N"}
	rng := rand.New(rand.NewSource(42))
	abstract := review
	helpFrom := invalid
	beforeSend := invalid
	for seq := 0; seq < 20; seq++ {
		length := 1 + rng.Intn(6)
		for i := 0; i < length; i++ {
			key := keys[rng.Intn(len(keys))]
			press(key)
			if abstract == done && (key == "enter" || key == "esc") {
				abstract = beforeSend
				if abstract == invalid {
					abstract = review
				}
			} else if abstract == help {
				abstract = helpFrom
				if abstract == invalid {
					abstract = review
				}
			} else if key == "?" {
				helpFrom = abstract
				abstract = help
			} else if key == "s" && (abstract == review || abstract == fileView) {
				beforeSend = abstract
				abstract = done // this test runs with --dry-run
			} else {
				abstract = step(abstract, key)
			}
			got := classifyReal(real.View().Content)
			if got != abstract {
				t.Fatalf("sequence %d step %d key %q: model=%s real=%s\n%s", seq, i, key, names[abstract], names[got], real.View().Content)
			}
		}
	}
}
