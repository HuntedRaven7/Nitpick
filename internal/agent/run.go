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

// commandAt builds a command for an already resolved binary. A nil stdin is
// connected to os.DevNull so a delivery never waits for terminal input;
// plugins pass a reader to carry the review prompt.
func commandAt(ctx context.Context, dir string, stdin io.Reader, bin string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = dir
	cmd.Stdin = stdin
	return cmd
}

// harnessBinary resolves a built-in CLI name.
func harnessBinary(name string) (string, error) {
	bin := resolveBinary(name)
	if bin == "" {
		return "", fmt.Errorf("%s not found on PATH or in a Homebrew prefix", name)
	}
	return bin, nil
}

// harnessCmd builds a delivery command for a binary on PATH, with no stdin.
func harnessCmd(ctx context.Context, dir string, args ...string) (*exec.Cmd, error) {
	bin, err := harnessBinary(args[0])
	if err != nil {
		return nil, err
	}
	return commandAt(ctx, dir, nil, bin, args[1:]...), nil
}

// runCommand executes a resolved binary and returns its combined output.
func runCommand(ctx context.Context, dir, label string, stdin io.Reader, bin string, args ...string) (string, error) {
	return runCmd(commandAt(ctx, dir, stdin, bin, args...), label, args)
}

func runCmd(cmd *exec.Cmd, label string, args []string) (string, error) {
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", commandError(label, args, out, err)
	}
	return string(out), nil
}

func commandError(label string, args []string, out []byte, err error) error {
	detail := strings.TrimSpace(string(out))
	if detail == "" {
		return fmt.Errorf("%s %s: %w", label, strings.Join(args, " "), err)
	}
	return fmt.Errorf("%s %s: %s: %w", label, strings.Join(args, " "), detail, err)
}

// runHarness executes an agent CLI in the repository with no interactive
// stdin, so a review delivery always terminates on its own.
func runHarness(ctx context.Context, dir string, args ...string) (string, error) {
	cmd, err := harnessCmd(ctx, dir, args...)
	if err != nil {
		return "", err
	}
	return runCmd(cmd, args[0], args[1:])
}

// runHarnessWithStdin sends the prompt on stdin instead of argv, so another
// local user cannot read it from the process argument list.
func runHarnessWithStdin(ctx context.Context, dir, prompt string, args ...string) (string, error) {
	bin, err := harnessBinary(args[0])
	if err != nil {
		return "", err
	}
	return runCommand(ctx, dir, args[0], strings.NewReader(prompt), bin, args[1:]...)
}

func runHarnessWithStdinStream(ctx context.Context, dir, prompt string, args ...string) (*Stream, error) {
	bin, err := harnessBinary(args[0])
	if err != nil {
		return nil, err
	}
	return streamCommand(ctx, dir, args[0], strings.NewReader(prompt), bin, args[1:]...)
}

// writePromptFile stores a prompt in dir where a CLI can read it without
// exposing the text in argv. os.CreateTemp uses mode 0600.
func writePromptFile(dir, prompt string) (string, func(), error) {
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return "", nil, err
	}
	f, err := os.CreateTemp(absDir, "nitpick-prompt-*")
	if err != nil {
		return "", nil, err
	}
	path := f.Name()
	cleanup := func() { _ = os.Remove(path) }
	if _, err := f.WriteString(prompt); err != nil {
		f.Close()
		cleanup()
		return "", nil, err
	}
	if err := f.Close(); err != nil {
		cleanup()
		return "", nil, err
	}
	return path, cleanup, nil
}

// Stream is a running delivery whose combined stdout and stderr are read as
// the agent produces them. Drain it with ReadLine until io.EOF, then call
// Close to collect the process exit status.
type Stream struct {
	cmd     *exec.Cmd
	pr      *os.File
	br      *bufio.Reader
	args    []string
	eof     bool
	cleanup func()
}

// runHarnessStream starts an agent CLI with its output connected to a pipe.
// Both streams share one pipe so a chatty stderr cannot block on stdout.
func runHarnessStream(ctx context.Context, dir string, args ...string) (*Stream, error) {
	cmd, err := harnessCmd(ctx, dir, args...)
	if err != nil {
		return nil, err
	}
	return streamCmd(cmd, args[0], args[1:])
}

// streamCommand starts a resolved binary with both output streams on one pipe.
func streamCommand(ctx context.Context, dir, label string, stdin io.Reader, bin string, args ...string) (*Stream, error) {
	return streamCmd(commandAt(ctx, dir, stdin, bin, args...), label, args)
}

func streamCmd(cmd *exec.Cmd, label string, args []string) (*Stream, error) {
	pr, pw, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	cmd.Stdout = pw
	cmd.Stderr = pw
	if err := cmd.Start(); err != nil {
		pr.Close()
		pw.Close()
		return nil, fmt.Errorf("%s %s: %w", label, strings.Join(args, " "), err)
	}
	// Closing the parent's descriptor lets the reader see EOF on child exit.
	pw.Close()
	return &Stream{cmd: cmd, pr: pr, br: bufio.NewReader(pr), args: append([]string{label}, args...)}, nil
}

// ReadLine returns the next output line, including its trailing newline.
func (s *Stream) ReadLine() (string, error) {
	line, err := s.br.ReadString('\n')
	if err == io.EOF {
		if line != "" {
			return line, nil
		}
		s.eof = true
	}
	return line, err
}

// Close releases the pipe and waits for the process. Call it after ReadLine
// returns io.EOF, or to cancel a delivery that is still producing output.
func (s *Stream) Close() error {
	if s.cleanup != nil {
		defer s.cleanup()
	}
	s.pr.Close()
	// Cancel a delivery that is still producing output. After EOF the process
	// is finishing on its own, so its real exit status stays visible.
	cancelled := !s.eof
	if cancelled {
		_ = s.cmd.Process.Kill()
	}
	err := s.cmd.Wait()
	if err != nil && !cancelled {
		return fmt.Errorf("%s %s: %w", s.args[0], strings.Join(s.args[1:], " "), err)
	}
	return nil
}
