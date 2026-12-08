package gitx

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// stubPublishGH records every gh invocation in separate files and never
// contacts GitHub. The script is the only gh on PATH for the test.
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
else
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

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(data)
}

var publishComments = []InlineComment{
	{Path: "internal/foo.go", Line: 12, Body: "First thread"},
	{Path: "cmd/root.go", Line: 7, Body: "Quote: \" and\nsecond line"},
}

func TestPublishReviewPostsInlineComments(t *testing.T) {
	viewArgs, apiArgs, apiStdin := stubPublishGH(t, "exit 0")
	if err := PublishReview(t.TempDir(), " 14 ", publishComments); err != nil {
		t.Fatal(err)
	}
	if got, want := readFile(t, viewArgs), "pr\nview\n14\n--json\nurl\n--jq\n.url\n"; got != want {
		t.Fatalf("pr view args = %q, want %q", got, want)
	}
	if got, want := readFile(t, apiArgs), "api\nrepos/owner/repo/pulls/14/reviews\n--input\n-\n"; got != want {
		t.Fatalf("gh api args = %q, want %q", got, want)
	}
	var payload struct {
		Body     string `json:"body"`
		Event    string `json:"event"`
		Comments []struct {
			Path string `json:"path"`
			Line int    `json:"line"`
			Side string `json:"side"`
			Body string `json:"body"`
		} `json:"comments"`
	}
	if err := json.Unmarshal([]byte(readFile(t, apiStdin)), &payload); err != nil {
		t.Fatalf("decode payload: %v", err)
	}
	if payload.Event != "COMMENT" || !strings.Contains(payload.Body, "2 unresolved thread(s)") {
		t.Fatalf("review body/event = %q / %q", payload.Body, payload.Event)
	}
	if len(payload.Comments) != 2 {
		t.Fatalf("comments = %d, want 2", len(payload.Comments))
	}
	for i, want := range publishComments {
		got := payload.Comments[i]
		if got.Path != want.Path || got.Line != want.Line || got.Body != want.Body || got.Side != "RIGHT" {
			t.Errorf("comment %d = %+v, want %+v on RIGHT", i, got, want)
		}
	}
}

func TestPublishPlanBlankSelectorUsesCurrentBranchPR(t *testing.T) {
	viewArgs, _, _ := stubPublishGH(t, "exit 0")
	plan, err := PublishPlan(t.TempDir(), "  ", publishComments)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := readFile(t, viewArgs), "pr\nview\n--json\nurl\n--jq\n.url\n"; got != want {
		t.Fatalf("pr view args = %q, want %q", got, want)
	}
	if got := plan.Args[1]; got != "repos/owner/repo/pulls/14/reviews" {
		t.Fatalf("endpoint = %q", got)
	}
	if !strings.Contains(plan.Input, "internal/foo.go") {
		t.Fatalf("payload = %q", plan.Input)
	}
}

func TestPublishReviewReportsGHError(t *testing.T) {
	_, _, _ = stubPublishGH(t, "echo 'not authorized' >&2; exit 1")
	err := PublishReview(t.TempDir(), "14", publishComments)
	if err == nil || !strings.Contains(err.Error(), "publish review: gh api") || !strings.Contains(err.Error(), "not authorized") {
		t.Fatalf("err = %v", err)
	}
}

func TestPublishReviewReportsResolveError(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "gh")
	script := "#!/bin/sh\necho 'auth required' >&2\nexit 1\n"
	if err := os.WriteFile(path, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	err := PublishReview(t.TempDir(), "14", publishComments)
	if err == nil || !strings.Contains(err.Error(), "resolve PR: gh pr view") || !strings.Contains(err.Error(), "auth required") {
		t.Fatalf("err = %v", err)
	}
}

func TestPublishPlanRejectsMalformedPRURL(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "gh")
	if err := os.WriteFile(path, []byte("#!/bin/sh\nprintf 'not-a-url\\n'\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	_, err := PublishPlan(t.TempDir(), "14", publishComments)
	if err == nil || !strings.Contains(err.Error(), `unexpected PR URL "not-a-url"`) {
		t.Fatalf("err = %v", err)
	}
}

func TestPublishReviewWithoutCommentsDoesNotCallGH(t *testing.T) {
	viewArgs, _, _ := stubPublishGH(t, "exit 0")
	err := PublishReview(t.TempDir(), "14", nil)
	if err == nil || !strings.Contains(err.Error(), "no comments to publish") {
		t.Fatalf("err = %v", err)
	}
	if _, err := os.Stat(viewArgs); !os.IsNotExist(err) {
		t.Fatalf("gh was called with no comments: %v", err)
	}
}

func TestPublishReviewRequestJSONKinds(t *testing.T) {
	_, _, apiStdin := stubPublishGH(t, "exit 0")
	comments := []InlineComment{
		{Path: "a.txt", Line: 0, Body: "file-level note"},
		{Path: "a.txt", Line: 2, EndLine: 4, Body: "[style] range note"},
		{Path: "b.txt", Line: 7, Body: "[security] tagged note"},
	}
	if err := PublishReview(t.TempDir(), "14", comments); err != nil {
		t.Fatal(err)
	}
	raw := readFile(t, apiStdin)
	var payload struct {
		Body     string `json:"body"`
		Comments []struct {
			Path      string `json:"path"`
			Line      int    `json:"line"`
			StartLine int    `json:"start_line"`
			StartSide string `json:"start_side"`
			Body      string `json:"body"`
		} `json:"comments"`
	}
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(payload.Body, "file-level note") {
		t.Errorf("file-level thread missing from review body: %q", payload.Body)
	}
	if len(payload.Comments) != 2 {
		t.Fatalf("inline comments = %d, want 2: %s", len(payload.Comments), raw)
	}
	first, second := payload.Comments[0], payload.Comments[1]
	if first.StartLine != 2 || first.Line != 4 || first.StartSide != "RIGHT" || first.Body != "[style] range note" {
		t.Errorf("range comment = %+v", first)
	}
	if second.Line != 7 || second.StartLine != 0 || second.Body != "[security] tagged note" {
		t.Errorf("tagged comment = %+v", second)
	}
	if strings.Contains(raw, `"line":0`) {
		t.Errorf("file-level comment was sent with line zero: %s", raw)
	}
}
