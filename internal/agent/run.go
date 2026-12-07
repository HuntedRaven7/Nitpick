package agent

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
)

func onPath(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}

// runHarness executes an agent CLI in the repository with no interactive
// stdin, so a review delivery always terminates on its own.
func runHarness(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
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
