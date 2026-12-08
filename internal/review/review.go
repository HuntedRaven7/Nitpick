// Package review owns review comments, their persistence, and the prompt
// delivered to an agent session.
package review

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/HuntedRaven7/nitpick/internal/diffx"
)

// Reply is a follow-up on a comment thread.
type Reply struct {
	ID      string    `json:"id"`
	Body    string    `json:"body"`
	Created time.Time `json:"created"`
}

// Comment is feedback pinned to a line in the new version of a file. A Line of
// zero means the whole file, and EndLine greater than Line means a range.
type Comment struct {
	ID      string    `json:"id"`
	File    string    `json:"file"`
	Line    int       `json:"line"`
	Body    string    `json:"body"`
	Created time.Time `json:"created"`

	// EndLine is the inclusive end of a range comment. Zero means one line.
	EndLine int `json:"end_line,omitempty"`

	// Type is the optional comment-type id from config. Empty is the default,
	// untagged kind.
	Type string `json:"type,omitempty"`

	// LineContent is the source line captured when the comment was written.
	// It gives context to comments on lines outside the diff.
	LineContent string `json:"line_content,omitempty"`

	// Replies and Resolved describe the thread rooted at this comment. Drafts
	// written before threads existed omit both, so old comments stay unresolved.
	Replies  []Reply `json:"replies,omitempty"`
	Resolved bool    `json:"resolved,omitempty"`
}

// Review is the set of comments for one diff.
type Review struct {
	Comments []Comment `json:"comments"`
}

// NewComment builds a comment with a short random ID.
func NewComment(file string, line int, body string) Comment {
	return Comment{
		ID:      newID(),
		File:    file,
		Line:    line,
		Body:    strings.TrimSpace(body),
		Created: time.Now(),
	}
}

// NewRangeComment builds a comment anchored to an inclusive line range.
func NewRangeComment(file string, start, end int, body string) Comment {
	if end < start {
		start, end = end, start
	}
	c := NewComment(file, start, body)
	c.EndLine = end
	return c
}

// NewFileComment builds a comment anchored to a file with no line number.
func NewFileComment(file, body string) Comment {
	return NewComment(file, 0, body)
}

// Anchor renders the location of a comment for prompts and exports.
func (c Comment) Anchor() string {
	if c.Line == 0 {
		return c.File + " (file-level)"
	}
	if c.EndLine > c.Line {
		return fmt.Sprintf("%s:%d-%d", c.File, c.Line, c.EndLine)
	}
	return fmt.Sprintf("%s:%d", c.File, c.Line)
}

// Tag renders the comment type for prompts and exports. Untagged comments
// have no label so older drafts read exactly as they did before.
func (c Comment) Tag() string {
	if strings.TrimSpace(c.Type) == "" {
		return ""
	}
	return fmt.Sprintf("[%s]", strings.TrimSpace(c.Type))
}

// Add appends a non-empty comment.
func (r *Review) Add(c Comment) {
	if c.Body == "" {
		return
	}
	r.Comments = append(r.Comments, c)
}

// Remove deletes a comment by ID.
func (r *Review) Remove(id string) {
	for i, c := range r.Comments {
		if c.ID == id {
			r.Comments = append(r.Comments[:i], r.Comments[i+1:]...)
			return
		}
	}
}

// At returns comments pinned to file and line, in insertion order.
func (r *Review) At(file string, line int) []Comment {
	var out []Comment
	for _, c := range r.Comments {
		if c.File == file && c.Line == line {
			out = append(out, c)
		}
	}
	return out
}

// AddReply appends a non-empty reply to the thread with the given ID. A new
// reply reopens a resolved thread so the agent sees the follow-up.
func (r *Review) AddReply(id, body string) bool {
	body = strings.TrimSpace(body)
	if body == "" {
		return false
	}
	for i := range r.Comments {
		if r.Comments[i].ID == id {
			r.Comments[i].Replies = append(r.Comments[i].Replies, Reply{
				ID: newID(), Body: body, Created: time.Now(),
			})
			r.Comments[i].Resolved = false
			return true
		}
	}
	return false
}

// SetResolved marks the thread with the given ID resolved or unresolved.
func (r *Review) SetResolved(id string, resolved bool) bool {
	for i := range r.Comments {
		if r.Comments[i].ID == id {
			r.Comments[i].Resolved = resolved
			return true
		}
	}
	return false
}

// ResolveAll marks every unresolved thread resolved and returns how many
// threads changed. Already-resolved threads are left untouched.
func (r *Review) ResolveAll() int {
	n := 0
	for i := range r.Comments {
		if !r.Comments[i].Resolved {
			r.Comments[i].Resolved = true
			n++
		}
	}
	return n
}

// Unresolved returns the threads the agent still needs to address.
func Unresolved(r Review) []Comment {
	var out []Comment
	for _, c := range r.Comments {
		if !c.Resolved {
			out = append(out, c)
		}
	}
	return out
}

// Save writes the review as JSON, creating parent directories. The write is
// atomic so an interrupted save cannot leave a truncated draft.
func Save(path string, r Review) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Load reads a saved review. A missing file is an empty review.
func Load(path string) (Review, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return Review{}, nil
	}
	if err != nil {
		return Review{}, err
	}
	var r Review
	if err := json.Unmarshal(data, &r); err != nil {
		return Review{}, fmt.Errorf("parse %s: %w", path, err)
	}
	return r, nil
}

// Format renders the review as a prompt for an agent to act on. Snippets keep
// each comment anchored to the actual changed line.
func Format(r Review, d diffx.Diff, repoName string) string {
	threads := Unresolved(r)
	var b strings.Builder
	fmt.Fprintf(&b, "Nitpick review: %d comment(s) on the current changes in %s.\n", len(threads), repoName)
	b.WriteString("Address every item below. Keep changes scoped to these comments, and say so if you decline one.\n")
	for i, c := range threads {
		fmt.Fprintf(&b, "\n[%d] %s", i+1, c.Anchor())
		if tag := c.Tag(); tag != "" {
			fmt.Fprintf(&b, " %s", tag)
		}
		b.WriteString("\n")
		if c.Line == 0 {
			b.WriteString("Applies to the whole file.\n")
		} else {
			lines := d.SnippetRange(c.File, c.Line, max(c.Line, c.EndLine), 2)
			if len(lines) == 0 {
				lines = d.Snippet(c.File, c.Line, 2)
			}
			if len(lines) > 0 {
				b.WriteString("````diff\n")
				for _, l := range lines {
					marker := " "
					switch l.Kind {
					case diffx.Added:
						marker = "+"
					case diffx.Deleted:
						marker = "-"
					}
					fmt.Fprintf(&b, "%s%s\n", marker, l.Content)
				}
				b.WriteString("````\n")
			} else if strings.TrimSpace(c.LineContent) != "" {
				b.WriteString("````\n")
				fmt.Fprintf(&b, "%s\n", strings.TrimSpace(c.LineContent))
				b.WriteString("````\n")
			}
		}
		fmt.Fprintf(&b, "Reviewer: %s\n", strings.TrimSpace(c.Body))
		for _, reply := range c.Replies {
			fmt.Fprintf(&b, "  Reply: %s\n", strings.TrimSpace(reply.Body))
		}
	}
	return b.String()
}

// ThreadBody renders one thread for publishing: the reviewer's comment and
// its replies. GitHub anchors the comment to the file and line separately.
func ThreadBody(c Comment) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s", strings.TrimSpace(c.Body))
	for _, reply := range c.Replies {
		fmt.Fprintf(&b, "\n\nReply: %s", strings.TrimSpace(reply.Body))
	}
	return b.String()
}

func newID() string {
	b := make([]byte, 4)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}
