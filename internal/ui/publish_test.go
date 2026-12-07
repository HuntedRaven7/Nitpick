package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/HuntedRaven7/nitpick/internal/diffx"
	"github.com/HuntedRaven7/nitpick/internal/gitx"
	"github.com/HuntedRaven7/nitpick/internal/review"
)

// stubPublishGH is the only gh on PATH for these tests: publishing must never
// reach a real pull request. It records each invocation in separate files.
func stubPublishGH(t *testing.T, apiScript string) (viewArgs, apiArgs, apiStdin string) {
	t.Helper()
	dir := t.TempDir()
	viewArgs = filepath.Join(dir, "view-args")
	apiArgs = filepath.Join(dir, "api-args")
	apiStdin = filepath.Join(dir, "api-stdin")
	t.Setenv("NITPICK_VIEW_ARGS", viewArgs)
	t.Setenv("NITPICK_API_ARGS", apiArgs)
	t.Setenv("NITPICK_API_STDIN", apiStdin)
	script := `#!/bin/sh
if [ "$1" = "pr" ]; then
  printf '%s\n' "$@" > "$NITPICK_VIEW_ARGS"
  printf 'https://github.com/owner/repo/pull/14\n'
elif [ "$1" = "api" ]; then
  printf '%s\n' "$@" > "$NITPICK_API_ARGS"
  cat > "$NITPICK_API_STDIN"
` + apiScript + "\nfi\n"
	path := filepath.Join(dir, "gh")
	if err := os.WriteFile(path, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return viewArgs, apiArgs, apiStdin
}

func publishFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(data)
}

func publishTestModel(t *testing.T, source gitx.Source, selector string, dryRun bool, r review.Review) *model {
	t.Helper()
	root := t.TempDir()
	m := New(root, filepath.Join(root, "review.json"), r, dryRun, source, selector)
	m = send(m, diffLoadedMsg{diff: diffx.Parse(uiSampleDiff)})
	m.width, m.height = 100, 30
	m.resize()
	return m
}

func publishReview() review.Review {
	r := review.Review{}
	first := review.NewComment("a.txt", 1, "First thread")
	r.Comments = append(r.Comments, first)
	r.AddReply(first.ID, "Follow-up")
	second := review.NewComment("a.txt", 2, "Second thread")
	r.Comments = append(r.Comments, second)
	done := review.NewComment("a.txt", 3, "Already resolved")
	r.Comments = append(r.Comments, done)
	r.SetResolved(done.ID, true)
	return r
}

func pressWithCmd(m *model, key rune) (*model, tea.Cmd) {
	return sendWithCmd(m, tea.KeyPressMsg{Code: key, Text: string(key)})
}

func TestPublishPostsUnresolvedThreadsAndKeepsDraft(t *testing.T) {
	_, apiArgs, apiStdin := stubPublishGH(t, "exit 0")
	r := publishReview()
	m := publishTestModel(t, gitx.PR, "14", false, r)
	before, err := os.ReadFile(m.draftPath)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}

	m, cmd := pressWithCmd(m, 'P')
	if cmd == nil {
		t.Fatal("P did not start a publish command")
	}
	m = send(m, cmd())
	if m.screen != screenReview || m.loading || m.publishErr != nil {
		t.Fatalf("screen=%v loading=%v publishErr=%v", m.screen, m.loading, m.publishErr)
	}
	if got, want := m.status, "published 2 comment(s) to PR 14"; got != want {
		t.Fatalf("status = %q, want %q", got, want)
	}
	if got, want := publishFile(t, apiArgs), "api\nrepos/owner/repo/pulls/14/reviews\n--input\n-\n"; got != want {
		t.Fatalf("gh api args = %q, want %q", got, want)
	}
	body := publishFile(t, apiStdin)
	for _, want := range []string{"First thread", "Follow-up", "Second thread", `"side":"RIGHT"`, `"line":1`, `"line":2`} {
		if !strings.Contains(body, want) {
			t.Errorf("payload missing %q: %s", want, body)
		}
	}
	if strings.Contains(body, "Already resolved") {
		t.Errorf("resolved thread was published: %s", body)
	}
	if len(m.review.Comments) != 3 || !m.review.Comments[2].Resolved {
		t.Fatalf("in-memory draft changed: %+v", m.review)
	}
	after, err := os.ReadFile(m.draftPath)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Fatalf("draft file changed: %q -> %q", before, after)
	}
	if !strings.Contains(m.footerHints(), "P publish") {
		t.Errorf("footer missing publish hint: %s", m.footerHints())
	}
}

func TestPublishFailureSurfacesInStatus(t *testing.T) {
	_, apiArgs, _ := stubPublishGH(t, "echo 'not authorized' >&2; exit 1")
	m := publishTestModel(t, gitx.PR, "14", false, publishReview())
	m, cmd := pressWithCmd(m, 'P')
	if cmd == nil {
		t.Fatal("P did not start a publish command")
	}
	m = send(m, cmd())
	if m.publishErr == nil || !strings.Contains(m.status, "not authorized") {
		t.Fatalf("status = %q, err = %v", m.status, m.publishErr)
	}
	if m.loading || m.screen != screenReview {
		t.Fatalf("loading=%v screen=%v", m.loading, m.screen)
	}
	if publishFile(t, apiArgs) == "" {
		t.Fatal("gh api was not called")
	}
	if !strings.Contains(m.footerView(), "not authorized") {
		t.Errorf("footer did not show failure: %s", m.footerView())
	}
}

func TestPublishDryRunPreviewsRequestWithoutPosting(t *testing.T) {
	_, apiArgs, apiStdin := stubPublishGH(t, "exit 0")
	m := publishTestModel(t, gitx.PR, "14", true, publishReview())
	m, cmd := pressWithCmd(m, 'P')
	if cmd != nil {
		t.Fatal("dry run started a publish command")
	}
	if m.screen != screenDone || !m.publishMode {
		t.Fatalf("screen=%v publishMode=%v", m.screen, m.publishMode)
	}
	if got, want := m.status, "dry run — nothing was published"; got != want {
		t.Fatalf("status = %q, want %q", got, want)
	}
	if !strings.Contains(m.doneView(), "nothing was published") || !strings.Contains(m.doneView(), "First thread") {
		t.Errorf("done view missing preview: %s", m.doneView())
	}
	if _, err := os.Stat(apiArgs); !os.IsNotExist(err) {
		t.Fatalf("dry run posted to GitHub: %v", err)
	}
	if _, err := os.Stat(apiStdin); !os.IsNotExist(err) {
		t.Fatalf("dry run built a post without showing it: %v", err)
	}
}

func TestPublishRequiresPRSource(t *testing.T) {
	viewArgs, apiArgs, _ := stubPublishGH(t, "exit 0")
	m := publishTestModel(t, gitx.WorkingTree, "", false, publishReview())
	m, cmd := pressWithCmd(m, 'P')
	if cmd != nil {
		t.Fatal("publish started outside a PR review")
	}
	if !strings.Contains(m.status, "only available for PR reviews") {
		t.Fatalf("status = %q", m.status)
	}
	for _, path := range []string{viewArgs, apiArgs} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("gh was called outside a PR review: %v", err)
		}
	}
}

func TestPublishWithoutUnresolvedComments(t *testing.T) {
	viewArgs, apiArgs, _ := stubPublishGH(t, "exit 0")
	r := review.Review{}
	c := review.NewComment("a.txt", 1, "Resolved only")
	r.Comments = append(r.Comments, c)
	r.SetResolved(c.ID, true)
	m := publishTestModel(t, gitx.PR, "14", false, r)
	m, cmd := pressWithCmd(m, 'P')
	if cmd != nil {
		t.Fatal("publish started with no unresolved comments")
	}
	if !strings.Contains(m.status, "no unresolved comments to publish") {
		t.Fatalf("status = %q", m.status)
	}
	for _, path := range []string{viewArgs, apiArgs} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("gh was called with no unresolved comments: %v", err)
		}
	}
}
