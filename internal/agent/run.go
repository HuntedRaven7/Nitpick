package agent

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func onPath(name string) bool {
	return resolveBinary(name) != ""
}

// resolveBinary finds an agent binary on PATH or in a Homebrew prefix.
// Homebrew's bin directory is not always exported into the TUI's PATH.
func resolveBinary(name string) string {
	if path, err := exec.LookPath(name); err == nil {
		return path
	}
	for _, dir := range brewBinDirs() {
		path := filepath.Join(dir, name)
		if info, err := os.Stat(path); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			return path
		}
	}
	return ""
}

func brewBinDirs() []string {
	var dirs []string
	if prefix := os.Getenv("HOMEBREW_PREFIX"); prefix != "" {
		dirs = append(dirs, filepath.Join(prefix, "bin"))
	}
	home, _ := os.UserHomeDir()
	if home != "" {
		dirs = append(dirs,
			filepath.Join(home, "linuxbrew", ".linuxbrew", "bin"),
			filepath.Join(home, ".homebrew", "bin"))
	}
	dirs = append(dirs,
		"/home/linuxbrew/.linuxbrew/bin",
		"/opt/homebrew/bin",
		"/usr/local/bin")
	return dirs
}

// runHarness executes an agent CLI in the repository with no interactive
// stdin, so a review delivery always terminates on its own.
func runHarness(ctx context.Context, dir string, args ...string) (string, error) {
	bin := resolveBinary(args[0])
	if bin == "" {
		return "", fmt.Errorf("%s not found on PATH or in a Homebrew prefix", args[0])
	}
	cmd := exec.CommandContext(ctx, bin, args[1:]...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		detail := strings.TrimSpace(string(out))
		if detail == "" {
			return "", fmt.Errorf("%s %s: %w", args[0], strings.Join(args[1:], " "), err)
		}
		return "", fmt.Errorf("%s %s: %s: %w", args[0], strings.Join(args[1:], " "), detail, err)
	}
	return string(out), nil
}
