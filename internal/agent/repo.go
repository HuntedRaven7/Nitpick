package agent

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/HuntedRaven7/nitpick/internal/gitx"
)

// repoMatcher reports whether a session directory belongs to the repository
// at root. Every worktree of the same repository and the main checkout count,
// including sessions started in a subdirectory of any of them.
func repoMatcher(root string) func(string) bool {
	roots := []string{canonical(root)}
	if common, err := gitx.CommonRoot(root); err == nil {
		roots = append(roots, canonical(common))
	}
	if worktrees, err := gitx.Worktrees(root); err == nil {
		for _, wt := range worktrees {
			roots = append(roots, canonical(wt.Path))
		}
	}
	sep := string(os.PathSeparator)
	return func(dir string) bool {
		d := canonical(dir)
		if d == "" {
			return false
		}
		for _, r := range roots {
			if r != "" && (d == r || strings.HasPrefix(d, r+sep)) {
				return true
			}
		}
		return false
	}
}

// sameRepo is the single-directory form used by adapters that process one
// session at a time.
func sameRepo(dir, root string) bool {
	return repoMatcher(root)(dir)
}

func canonical(path string) string {
	path = filepath.Clean(path)
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return filepath.Clean(resolved)
	}
	return path
}
