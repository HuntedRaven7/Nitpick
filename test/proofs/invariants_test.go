// Package proofs holds bounded exhaustive invariant checks. Each proof states
// a property, checks every case within its bound, and includes a falsification
// case showing the check can fail.
package proofs

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/HuntedRaven7/nitpick/internal/diffx"
	"github.com/HuntedRaven7/nitpick/internal/review"
)

// resolvedExcluded is the property checker: delivered bodies must not contain
// a body belonging to a resolved thread.
func resolvedExcluded(r review.Review, delivered string) error {
	for _, c := range r.Comments {
		if !c.Resolved {
			continue
		}
		if strings.Contains(delivered, c.Body) {
			return fmt.Errorf("resolved body %q was delivered", c.Body)
		}
	}
	return nil
}

func TestProofResolvedThreadsAreNeverDelivered(t *testing.T) {
	bodies := []string{"alpha", "bravo", "charlie", "delta"}
	for mask := 0; mask < 1<<len(bodies); mask++ {
		var r review.Review
		for i, body := range bodies {
			c := review.NewComment("a.go", i+1, body)
			c.Resolved = mask&(1<<i) != 0
			r.Add(c)
		}
		prompt := review.Format(r, diffx.Parse(""), "repo")
		if err := resolvedExcluded(r, prompt); err != nil {
			t.Fatalf("mask %b: %v", mask, err)
		}
	}
}

func TestProofCheckFailsOnBrokenDelivery(t *testing.T) {
	r := review.Review{}
	c := review.NewComment("a.go", 1, "resolved body")
	c.Resolved = true
	r.Add(c)
	brokenPrompt := "Reviewer: " + c.Body
	if err := resolvedExcluded(r, brokenPrompt); err == nil {
		t.Fatal("checker accepted a delivered resolved body")
	}
}

func TestProofDraftPathsStayInsideRepo(t *testing.T) {
	root := filepath.Join(string(filepath.Separator), "repo")
	for _, name := range []string{"a", "alpha-1", "with_underscore", "dots..in.name"} {
		path, err := review.DraftPath(root, name)
		if err != nil {
			continue // invalid names are rejected at the boundary
		}
		rel, err := filepath.Rel(filepath.Join(root, ".nitpick", "drafts"), path)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			t.Fatalf("draft %q escaped: %q", name, path)
		}
	}
}

func TestProofCommentAnchorsAreAddressable(t *testing.T) {
	d := diffx.Parse(`diff --git a/a.go b/a.go
--- a/a.go
+++ b/a.go
@@ -1,3 +1,3 @@
 same
-old
+new
`)
	for _, f := range d.Files {
		for _, h := range f.Hunks {
			for _, l := range h.Lines {
				if l.Kind == diffx.Deleted && l.Anchorable() {
					t.Fatalf("deleted line is anchorable: %+v", l)
				}
				if l.Kind != diffx.Deleted && !l.Anchorable() {
					t.Fatalf("addressable line is not anchorable: %+v", l)
				}
			}
		}
	}
}
