package agent

import (
	"bufio"
	"context"
	"fmt"
	"io"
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

// harnessCmd builds a delivery command. Stdin is deliberately left nil: Go
// connects a nil Stdin to os.DevNull, so an agent CLI can never wait for input
// from the TUI's terminal.
func harnessCmd(ctx context.Context, dir string, args ...string) (*exec.Cmd, error) {
	bin := resolveBinary(args[0])
	if bin == "" {
		return nil, fmt.Errorf("%s not found on PATH or in a Homebrew prefix", args[0])
	}
	cmd := exec.CommandContext(ctx, bin, args[1:]...)
	cmd.Dir = dir
	return cmd, nil
}

// runHarness executes an agent CLI in the repository with no interactive
// stdin, so a review delivery always terminates on its own.
func runHarness(ctx context.Context, dir string, args ...string) (string, error) {
	cmd, err := harnessCmd(ctx, dir, args...)
	if err != nil {
		return "", err
	}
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

// Stream is a running delivery whose combined stdout and stderr are read as
// the agent produces them. Drain it with ReadLine until io.EOF, then call
// Close to collect the process exit status.
type Stream struct {
	cmd  *exec.Cmd
	pr   *os.File
	br   *bufio.Reader
	args []string
}

// runHarnessStream starts an agent CLI with its output connected to a pipe.
// Both streams share one pipe so a chatty stderr cannot block on stdout.
func runHarnessStream(ctx context.Context, dir string, args ...string) (*Stream, error) {
	cmd, err := harnessCmd(ctx, dir, args...)
	if err != nil {
		return nil, err
	}
	pr, pw, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	cmd.Stdout = pw
	cmd.Stderr = pw
	if err := cmd.Start(); err != nil {
		pr.Close()
		pw.Close()
		return nil, fmt.Errorf("%s %s: %w", args[0], strings.Join(args[1:], " "), err)
	}
	// Closing the parent's descriptor lets the reader see EOF on child exit.
	pw.Close()
	return &Stream{cmd: cmd, pr: pr, br: bufio.NewReader(pr), args: args}, nil
}

// ReadLine returns the next output line, including its trailing newline.
func (s *Stream) ReadLine() (string, error) {
	line, err := s.br.ReadString('\n')
	if err == io.EOF && line != "" {
		return line, nil
	}
	return line, err
}

// Close releases the pipe and waits for the process. Call it after ReadLine
// returns io.EOF, or to cancel a delivery that is still producing output.
func (s *Stream) Close() error {
	s.pr.Close()
	err := s.cmd.Wait()
	if err != nil {
		return fmt.Errorf("%s %s: %w", s.args[0], strings.Join(s.args[1:], " "), err)
	}
	return nil
}
