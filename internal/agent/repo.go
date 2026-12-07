package agent

import (
	"os"
	"path/filepath"
	"strings"
)

// sameRepo reports whether a session directory belongs to the repository at
// root. Sessions started in a subdirectory or through a symlink still count.
func sameRepo(dir, root string) bool {
	dir = canonical(dir)
	root = canonical(root)
	if dir == "" || root == "" {
		return false
	}
	return dir == root || strings.HasPrefix(dir, root+string(os.PathSeparator))
}

func canonical(path string) string {
	path = filepath.Clean(path)
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return filepath.Clean(resolved)
	}
	return path
}
