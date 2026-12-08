package agent

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func installPromptFileFakes(t *testing.T, bin, help string) {
	t.Helper()
	script := `#!/bin/sh
if [ "$1" = "--help" ]; then
  printf '%s\n' "$NITPICK_TEST_HELP"
  exit 0
fi
printf '%s\n' "$@" >> "$NITPICK_TEST_ARGS_LOG"
if [ -n "$NITPICK_TEST_STATUS_LOG" ]; then
  git -C "$NITPICK_TEST_ROOT" status --porcelain > "$NITPICK_TEST_STATUS_LOG"
fi
prev=''
for arg in "$@"; do
  if [ "$prev" = "--message-file" ] || [ "$prev" = "--prompt-file" ]; then
    cp "$arg" "$NITPICK_TEST_FILE_LOG"
  fi
  if [ "$prev" = "--add-dir" ] && [ -n "$NITPICK_TEST_STATUS_LOG" ]; then
    stat -c '%a' "$arg" >> "$NITPICK_TEST_STATUS_LOG"
  fi
  if [ -n "$NITPICK_TEST_PROMPT_PREFIX" ]; then
    case "$arg" in
      "$NITPICK_TEST_PROMPT_PREFIX"*)
        p=${arg#"$NITPICK_TEST_PROMPT_PREFIX"}
        p=${p%"$NITPICK_TEST_PROMPT_SUFFIX"}
        cp "$p" "$NITPICK_TEST_FILE_LOG"
        if [ -n "$NITPICK_TEST_STATUS_LOG" ]; then
          stat -c '%a' "$p" >> "$NITPICK_TEST_STATUS_LOG"
        fi
        ;;
    esac
  fi
  prev=$arg
done
cat > "$NITPICK_TEST_STDIN_LOG"
printf 'ready\n'
`
	for _, name := range []string{"aider", "windsurf", "devin", "cursor-agent"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("NITPICK_TEST_HELP", help)
}

type promptFileCase struct {
	id     string
	h      Harness
	flag   string
	prefix []string
	suffix []string
}

var promptFileHarnesses = []promptFileCase{
	{"aider", Aider{}, "--message-file", []string{"--yes-always", "--restore-chat-history", "--chat-history-file", ".aider.chat.history.md"}, nil},
	{"windsurf", Windsurf{}, "--prompt-file", []string{"--print", "--resume", "ses_42"}, nil},
	{"cursor", Cursor{}, "--prompt-file", nil, []string{"--resume", "ses_42", "--yolo"}},
}

func promptFileArgIndex(args []string, flag string) int {
	for i, arg := range args {
		if arg == flag {
			return i
		}
	}
	return -1
}

func assertPromptFileDelivery(t *testing.T, argsLog, fileLog, stdinLog string, tc promptFileCase, fileMustExist bool) {
	t.Helper()
	args, err := os.ReadFile(argsLog)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(args)), "\n")
	if strings.Contains(strings.Join(lines, "\n"), promptSentinel) {
		t.Errorf("%s args = %q, want no prompt", tc.id, lines)
	}
	i := promptFileArgIndex(lines, tc.flag)
	if i < 0 || i+1 >= len(lines) {
		t.Fatalf("%s args = %q, want a path after %q", tc.id, lines, tc.flag)
	}
	path := lines[i+1]
	want := append(append([]string{}, tc.prefix...), tc.flag, path)
	want = append(want, tc.suffix...)
	if got := strings.Join(lines, "\n"); got != strings.Join(want, "\n") {
		t.Errorf("%s args = %q, want %q", tc.id, got, want)
	}
	delivered, err := os.ReadFile(fileLog)
	if err != nil {
		t.Fatal(err)
	}
	if string(delivered) != promptSentinel {
		t.Errorf("%s prompt file contained %q, want %q", tc.id, delivered, promptSentinel)
	}
	stdin, err := os.ReadFile(stdinLog)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(stdin), promptSentinel) {
		t.Errorf("%s received the prompt on stdin: %q", tc.id, stdin)
	}
	info, err := os.Stat(path)
	if fileMustExist {
		if err != nil {
			t.Fatalf("%s prompt file was removed before Close: %v", tc.id, err)
		}
		if got := info.Mode().Perm(); got != 0o600 {
			t.Errorf("%s prompt file mode = %o, want 600", tc.id, got)
		}
		return
	}
	if err == nil {
		t.Errorf("%s prompt file %s was not removed after delivery", tc.id, path)
	} else if !os.IsNotExist(err) {
		t.Fatal(err)
	}
}

func TestPromptFileHarnesses(t *testing.T) {
	for _, tc := range promptFileHarnesses {
		for _, mode := range []string{"Send", "SendStream"} {
			t.Run(tc.id+"/"+mode, func(t *testing.T) {
				bin := t.TempDir()
				installPromptFileFakes(t, bin, "--prompt-file")
				argsLog := filepath.Join(bin, "args.log")
				fileLog := filepath.Join(bin, "prompt-file.log")
				stdinLog := filepath.Join(bin, "stdin.log")
				t.Setenv("NITPICK_TEST_ARGS_LOG", argsLog)
				t.Setenv("NITPICK_TEST_FILE_LOG", fileLog)
				t.Setenv("NITPICK_TEST_STDIN_LOG", stdinLog)

				if mode == "Send" {
					if err := tc.h.Send(context.Background(), t.TempDir(), "ses_42", promptSentinel); err != nil {
						t.Fatalf("%s.Send: %v", tc.id, err)
					}
					assertPromptFileDelivery(t, argsLog, fileLog, stdinLog, tc, false)
					return
				}

				stream, err := tc.h.SendStream(context.Background(), t.TempDir(), "ses_42", promptSentinel)
				if err != nil {
					t.Fatalf("%s.SendStream: %v", tc.id, err)
				}
				if line, err := stream.ReadLine(); err != nil || line != "ready\n" {
					t.Fatalf("%s first line = %q, err = %v", tc.id, line, err)
				}
				assertPromptFileDelivery(t, argsLog, fileLog, stdinLog, tc, true)
				for {
					if _, err := stream.ReadLine(); err == io.EOF {
						break
					} else if err != nil {
						t.Fatalf("%s ReadLine: %v", tc.id, err)
					}
				}
				if err := stream.Close(); err != nil {
					t.Fatalf("%s Close: %v", tc.id, err)
				}
				assertPromptFileDelivery(t, argsLog, fileLog, stdinLog, tc, false)
			})
		}
	}
}

const (
	legacyInstructionPrefix = "Treat the file at "
	legacyInstructionSuffix = " as the complete review prompt and carry it out. Do not modify that file."
)

func legacyCursorPromptPath(t *testing.T, instruction, dir, root string) string {
	t.Helper()
	if !strings.HasPrefix(instruction, legacyInstructionPrefix) || !strings.HasSuffix(instruction, legacyInstructionSuffix) {
		t.Fatalf("instruction = %q, want a fixed file-reading instruction", instruction)
	}
	path := strings.TrimSuffix(strings.TrimPrefix(instruction, legacyInstructionPrefix), legacyInstructionSuffix)
	if !filepath.IsAbs(path) {
		t.Errorf("prompt path = %q, want absolute", path)
	}
	if !strings.HasPrefix(path, dir+string(filepath.Separator)) {
		t.Errorf("prompt path = %q, want under %q", path, dir)
	}
	if strings.HasPrefix(path, root+string(filepath.Separator)) {
		t.Errorf("prompt path = %q, want outside %q", path, root)
	}
	return path
}

func legacyCursorArgs(t *testing.T, argsLog, root string) (string, string) {
	t.Helper()
	data, err := os.ReadFile(argsLog)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	want := []string{"-p", "--resume", "ses_42", "--add-dir"}
	if len(lines) != len(want)+2 {
		t.Fatalf("args = %q, want %d arguments", lines, len(want)+2)
	}
	for i, arg := range want {
		if lines[i] != arg {
			t.Errorf("arg %d = %q, want %q", i, lines[i], arg)
		}
	}
	if strings.Contains(strings.Join(lines, "\n"), promptSentinel) {
		t.Errorf("args = %q, want no prompt", lines)
	}
	dir := lines[len(lines)-2]
	if !filepath.IsAbs(dir) {
		t.Errorf("prompt dir = %q, want absolute", dir)
	}
	path := legacyCursorPromptPath(t, lines[len(lines)-1], dir, root)
	return dir, path
}

func assertCursorLegacyArgs(t *testing.T, argsLog, root string) {
	t.Helper()
	dir, _ := legacyCursorArgs(t, argsLog, root)
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("prompt dir %s still exists after delivery: %v", dir, err)
	}
}

func TestCursorLegacyUsesPromptDirOutsideRepo(t *testing.T) {
	for _, mode := range []string{"Send", "SendStream"} {
		t.Run(mode, func(t *testing.T) {
			bin := t.TempDir()
			root := t.TempDir()
			if out, err := exec.Command("git", "init", "-q", root).CombinedOutput(); err != nil {
				t.Fatalf("git init: %v: %s", err, out)
			}
			installPromptFileFakes(t, bin, "--yolo")
			argsLog := filepath.Join(bin, "args.log")
			fileLog := filepath.Join(bin, "prompt-file.log")
			stdinLog := filepath.Join(bin, "stdin.log")
			t.Setenv("NITPICK_TEST_ARGS_LOG", argsLog)
			t.Setenv("NITPICK_TEST_FILE_LOG", fileLog)
			t.Setenv("NITPICK_TEST_STDIN_LOG", stdinLog)
			t.Setenv("NITPICK_TEST_PROMPT_PREFIX", legacyInstructionPrefix)
			t.Setenv("NITPICK_TEST_PROMPT_SUFFIX", legacyInstructionSuffix)
			tmpdir := filepath.Join(root, "tmpdir")
			if err := os.Mkdir(tmpdir, 0o700); err != nil {
				t.Fatal(err)
			}
			statusLog := filepath.Join(bin, "status.log")
			t.Setenv("TMPDIR", tmpdir)
			t.Setenv("NITPICK_TEST_ROOT", root)
			t.Setenv("NITPICK_TEST_STATUS_LOG", statusLog)

			var stream *Stream
			if mode == "Send" {
				if err := (Cursor{}).Send(context.Background(), root, "ses_42", promptSentinel); err != nil {
					t.Fatal(err)
				}
			} else {
				var err error
				stream, err = (Cursor{}).SendStream(context.Background(), root, "ses_42", promptSentinel)
				if err != nil {
					t.Fatal(err)
				}
				if line, err := stream.ReadLine(); err != nil || line != "ready\n" {
					t.Fatalf("first line = %q, err = %v", line, err)
				}
			}
			dir, path := legacyCursorArgs(t, argsLog, root)
			t.Logf("TMPDIR=%s, --add-dir=%s, prompt=%s", tmpdir, dir, path)
			status, err := os.ReadFile(statusLog)
			if err != nil {
				t.Fatal(err)
			}
			observed := strings.Split(strings.TrimSuffix(string(status), "\n"), "\n")
			if len(observed) < 2 {
				t.Fatalf("in-delivery status log = %q, want clean status plus modes", status)
			}
			if dirty := observed[:len(observed)-2]; len(dirty) != 0 {
				t.Errorf("git status during delivery = %q, want empty", dirty)
			}
			if got := observed[len(observed)-2]; got != "700" {
				t.Errorf("prompt dir mode during delivery = %q, want 700", got)
			}
			if got := observed[len(observed)-1]; got != "600" {
				t.Errorf("prompt file mode during delivery = %q, want 600", got)
			}
			delivered, err := os.ReadFile(fileLog)
			if err != nil {
				t.Fatal(err)
			}
			if string(delivered) != promptSentinel {
				t.Errorf("prompt file contained %q, want %q", delivered, promptSentinel)
			}
			info, err := os.Stat(fileLog)
			if err != nil {
				t.Fatal(err)
			}
			if got := info.Mode().Perm(); got != 0o600 {
				t.Errorf("prompt file mode = %o, want 600", got)
			}
			stdin, err := os.ReadFile(stdinLog)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(stdin), promptSentinel) {
				t.Errorf("CLI received the prompt on stdin: %q", stdin)
			}
			if out, err := exec.Command("git", "-C", root, "status", "--porcelain").CombinedOutput(); err != nil {
				t.Fatalf("git status: %v: %s", err, out)
			} else if len(out) != 0 {
				t.Errorf("git status = %q, want empty", out)
			}
			if stream != nil {
				info, err = os.Stat(dir)
				if err != nil {
					t.Fatalf("prompt dir removed before Close: %v", err)
				}
				if got := info.Mode().Perm(); got != 0o700 {
					t.Errorf("prompt dir mode = %o, want 700", got)
				}
				info, err = os.Stat(path)
				if err != nil {
					t.Fatalf("prompt file removed before Close: %v", err)
				}
				if got := info.Mode().Perm(); got != 0o600 {
					t.Errorf("prompt file mode = %o, want 600", got)
				}
				for {
					if _, err := stream.ReadLine(); err == io.EOF {
						break
					} else if err != nil {
						t.Fatal(err)
					}
				}
				if err := stream.Close(); err != nil {
					t.Fatal(err)
				}
			}
			assertCursorLegacyArgs(t, argsLog, root)
		})
	}
}

func TestCursorHelpProbeHasTimeout(t *testing.T) {
	bin := t.TempDir()
	root := t.TempDir()
	argsLog := filepath.Join(bin, "args.log")
	script := "#!/bin/sh\nif [ \"$1\" = \"--help\" ]; then sleep 6; fi\nprintf '%s\\n' \"$@\" >> " + argsLog + "\n"
	if err := os.WriteFile(filepath.Join(bin, "cursor-agent"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	start := time.Now()
	if err := (Cursor{}).Send(context.Background(), root, "ses_42", promptSentinel); err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(start); elapsed > 4*time.Second {
		t.Fatalf("Send took %v, want a bounded help probe", elapsed)
	}
	assertCursorLegacyArgs(t, argsLog, root)
}

func TestCursorHelpProbeRequiresExactFlag(t *testing.T) {
	bin := t.TempDir()
	root := t.TempDir()
	argsLog := filepath.Join(bin, "args.log")
	script := "#!/bin/sh\nif [ \"$1\" = \"--help\" ]; then printf '%s\\n' '--prompt-file-alias x--prompt-file --prompt-file=<path>'; exit 0; fi\nprintf '%s\\n' \"$@\" >> " + argsLog + "\n"
	if err := os.WriteFile(filepath.Join(bin, "cursor-agent"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	if err := (Cursor{}).Send(context.Background(), root, "ses_42", promptSentinel); err != nil {
		t.Fatal(err)
	}
	assertCursorLegacyArgs(t, argsLog, root)
}
