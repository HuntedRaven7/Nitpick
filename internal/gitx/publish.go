package gitx

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// InlineComment is one review thread anchored to a line of a pull request
// file. Line is the new-side line number, matching review.Comment. EndLine
// greater than Line is an inclusive range. Line zero means a file-level
// comment, which goes in the review body because GitHub has no line to anchor.
type InlineComment struct {
	Path    string
	Line    int
	EndLine int
	Body    string
}

// PublishRequest is the GitHub review request built for a PR. Input is the
// JSON body passed to gh api on standard input; Args are the gh arguments.
type PublishRequest struct {
	Args  []string
	Input string
}

// PublishPlan resolves selector to a PR and builds the review request without
// posting it. selector is the same value used by the PR diff source: a number,
// a URL, or blank for the current branch.
func PublishPlan(root, selector string, comments []InlineComment) (PublishRequest, error) {
	if len(comments) == 0 {
		return PublishRequest{}, fmt.Errorf("no comments to publish")
	}
	ref, err := resolvePR(root, selector)
	if err != nil {
		return PublishRequest{}, err
	}
	body, err := reviewBody(comments)
	if err != nil {
		return PublishRequest{}, err
	}
	endpoint := fmt.Sprintf("repos/%s/%s/pulls/%s/reviews", ref.owner, ref.repo, ref.number)
	return PublishRequest{
		Args:  []string{"api", endpoint, "--input", "-"},
		Input: body,
	}, nil
}

// PublishReview posts comments as one GitHub review on the PR selected by
// selector. It uses authenticated gh and never touches a local draft.
func PublishReview(root, selector string, comments []InlineComment) error {
	plan, err := PublishPlan(root, selector, comments)
	if err != nil {
		return err
	}
	if _, err := runGHInput(root, plan.Input, plan.Args...); err != nil {
		return fmt.Errorf("publish review: %w", err)
	}
	return nil
}

type prRef struct {
	owner  string
	repo   string
	number string
}

// resolvePR uses gh to turn the PR source selector into the PR's canonical
// URL, then derives the repository and number from it. This targets the PR
// itself even when the checkout is a fork of that repository.
func resolvePR(root, selector string) (prRef, error) {
	args := []string{"pr", "view"}
	if s := strings.TrimSpace(selector); s != "" {
		args = append(args, s)
	}
	args = append(args, "--json", "url", "--jq", ".url")
	out, err := runGH(root, args...)
	if err != nil {
		return prRef{}, fmt.Errorf("resolve PR: %w", err)
	}
	return parsePRURL(strings.TrimSpace(out))
}

func parsePRURL(raw string) (prRef, error) {
	bad := fmt.Errorf("resolve PR: unexpected PR URL %q", raw)
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return prRef{}, bad
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) != 4 || parts[2] != "pull" || parts[0] == "" || parts[1] == "" {
		return prRef{}, bad
	}
	if n, err := strconv.Atoi(parts[3]); err != nil || n <= 0 {
		return prRef{}, bad
	}
	return prRef{owner: parts[0], repo: parts[1], number: parts[3]}, nil
}

type reviewInline struct {
	Path      string `json:"path"`
	Line      int    `json:"line"`
	StartLine int    `json:"start_line,omitempty"`
	Side      string `json:"side"`
	StartSide string `json:"start_side,omitempty"`
	Body      string `json:"body"`
}

type reviewRequest struct {
	Body     string         `json:"body"`
	Event    string         `json:"event"`
	Comments []reviewInline `json:"comments"`
}

func reviewBody(comments []InlineComment) (string, error) {
	req := reviewRequest{
		Body:     fmt.Sprintf("Nitpick review: %d unresolved thread(s) from a local draft.", len(comments)),
		Event:    "COMMENT",
		Comments: make([]reviewInline, 0, len(comments)),
	}
	for _, c := range comments {
		if c.Line == 0 {
			req.Body += fmt.Sprintf("\n\n%s (file-level):\n%s", c.Path, c.Body)
			continue
		}
		inline := reviewInline{Path: c.Path, Line: c.Line, Side: "RIGHT", Body: c.Body}
		if c.EndLine > c.Line {
			inline.StartLine, inline.Line = c.Line, c.EndLine
			inline.StartSide = "RIGHT"
		}
		req.Comments = append(req.Comments, inline)
	}
	data, err := json.Marshal(req)
	if err != nil {
		return "", fmt.Errorf("encode review: %w", err)
	}
	return string(data), nil
}
