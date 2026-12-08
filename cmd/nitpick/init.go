package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// starterConfig is intentionally all comments: it documents the available
// settings without changing any default when a user first creates the file.
const starterConfig = `# Nitpick configuration.
# Uncomment a line to change it, then run ` + "`nitpick config check`" + ` to verify.
# A missing config is fine; Nitpick uses its built-in defaults.

# icons = "ascii"   # plain agent badges when your terminal has no Nerd Font

[defaults]
# source = "working-tree"   # working-tree, staged, ref, or pr
# ref = "main"              # compared with HEAD when source = "ref"
# agent = "claude"          # preselect this agent's sessions

# editor = "nvim"           # falls back to $EDITOR, then vi
# remember_last_used = true # preselect the last session; stored in .nitpick/

# [[templates]]
# label = "ask why"
# body = "Why is this needed? Please explain the reasoning here."

# [agents.claude]
# icon = "C"
# session_dir = "/home/me/.claude/projects"
# permission_mode = "acceptEdits"

# [agents.opencode]
# session_dir = "/home/me/.local/share/opencode/storage/session"
`

// runInit writes a commented starter config to path. An existing file is left
// untouched; exclusive creation also protects against a race with another run.
func runInit(path string, fs cliFS, w io.Writer) error {
	if path == "" {
		return errors.New("cannot determine the user config directory; pass --config <path>")
	}
	dir := filepath.Dir(path)
	if err := fs.MkdirAll(dir); err != nil {
		return fmt.Errorf("create config directory %s: %w", dir, err)
	}
	err := fs.CreateExclusive(path, []byte(starterConfig))
	if errors.Is(err, os.ErrExist) {
		fmt.Fprintf(w, "config %s already exists; left unchanged\n", path)
		return nil
	}
	if err != nil {
		return fmt.Errorf("write config %s: %w", path, err)
	}
	fmt.Fprintf(w, "wrote starter config to %s\n", path)
	return nil
}
