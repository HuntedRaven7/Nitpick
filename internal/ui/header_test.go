package ui

import (
	"strings"
	"testing"

	"github.com/HuntedRaven7/nitpick/internal/diffx"
	"github.com/HuntedRaven7/nitpick/internal/gitx"
	"github.com/HuntedRaven7/nitpick/internal/review"
)

const headerDiff = `diff --git a/a.txt b/a.txt
--- a/a.txt
+++ b/a.txt
@@ -1,2 +1,3 @@
 one
+two
 three
diff --git a/b.txt b/b.txt
--- a/b.txt
+++ b/b.txt
@@ -1 +1 @@
-old
+new
`

func TestHeaderShowsDiffStats(t *testing.T) {
	m := New(t.TempDir(), "", review.Review{
		Comments: []review.Comment{
			{Resolved: false},
			{Resolved: false},
			{Resolved: true},
		},
	}, false, gitx.WorkingTree, "")
	m.diff = diffx.Parse(headerDiff)
	m.width = 200

	got := m.headerView()
	for _, want := range []string{"2 files", "+2", "-1", "2 unresolved"} {
		if !strings.Contains(got, want) {
			t.Errorf("header %q does not contain %q", got, want)
		}
	}
}

func TestHeaderOmitsStatsBeforeDiffIsLoaded(t *testing.T) {
	m := New(t.TempDir(), "", review.Review{}, false, gitx.WorkingTree, "")
	m.width = 200

	got := m.headerView()
	for _, unwanted := range []string{"file", "unresolved"} {
		if strings.Contains(got, unwanted) {
			t.Errorf("header %q contains %q before a diff is loaded", got, unwanted)
		}
	}
}
