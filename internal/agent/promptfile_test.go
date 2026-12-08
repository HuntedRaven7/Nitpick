package agent

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"reflect"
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
prev=''
for arg in "$@"; do
  if [ "$prev" = "--message-file" ] || [ "$prev" = "--prompt-file" ]; then
    cp "$arg" "$NITPICK_TEST_FILE_LOG"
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

func TestCursorLegacyKeepsPromptInArgv(t *testing.T) {
	for _, mode := range []string{"Send", "SendStream"} {
		t.Run(mode, func(t *testing.T) {
			bin := t.TempDir()
			installPromptFileFakes(t, bin, "--yolo")
			argsLog := filepath.Join(bin, "args.log")
			fileLog := filepath.Join(bin, "prompt-file.log")
			stdinLog := filepath.Join(bin, "stdin.log")
			t.Setenv("NITPICK_TEST_ARGS_LOG", argsLog)
			t.Setenv("NITPICK_TEST_FILE_LOG", fileLog)
			if err := os.WriteFile(fileLog, nil, 0o600); err != nil {
				t.Fatal(err)
			}
			t.Setenv("NITPICK_TEST_STDIN_LOG", stdinLog)

			if mode == "Send" {
				if err := (Cursor{}).Send(context.Background(), t.TempDir(), "ses_42", promptSentinel); err != nil {
					t.Fatal(err)
				}
			} else {
				stream, err := (Cursor{}).SendStream(context.Background(), t.TempDir(), "ses_42", promptSentinel)
				if err != nil {
					t.Fatal(err)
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
			args, err := os.ReadFile(argsLog)
			if err != nil {
				t.Fatal(err)
			}
			want := strings.Join([]string{"-p", "--resume", "ses_42", promptSentinel}, "\n")
			if got := strings.TrimSpace(string(args)); got != want {
				t.Errorf("args = %q, want %q", got, want)
			}
			delivered, err := os.ReadFile(fileLog)
			if err != nil {
				t.Fatal(err)
			}
			if len(delivered) != 0 {
				t.Errorf("legacy CLI received a prompt file: %q", delivered)
			}
		})
	}
}

func assertCursorLegacyArgs(t *testing.T, argsLog string) {
	t.Helper()
	data, err := os.ReadFile(argsLog)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"-p", "--resume", "ses_42", promptSentinel}
	if got := strings.Fields(string(data)); !reflect.DeepEqual(got, want) {
		t.Errorf("args = %q, want %q", got, want)
	}
}

func TestCursorHelpProbeHasTimeout(t *testing.T) {
	bin := t.TempDir()
	argsLog := filepath.Join(bin, "args.log")
	script := "#!/bin/sh\nif [ \"$1\" = \"--help\" ]; then sleep 6; fi\nprintf '%s\\n' \"$*\" >> " + argsLog + "\n"
	if err := os.WriteFile(filepath.Join(bin, "cursor-agent"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	start := time.Now()
	if err := (Cursor{}).Send(context.Background(), t.TempDir(), "ses_42", promptSentinel); err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(start); elapsed > 4*time.Second {
		t.Fatalf("Send took %v, want a bounded help probe", elapsed)
	}
	assertCursorLegacyArgs(t, argsLog)
}

func TestCursorHelpProbeRequiresExactFlag(t *testing.T) {
	bin := t.TempDir()
	argsLog := filepath.Join(bin, "args.log")
	script := "#!/bin/sh\nif [ \"$1\" = \"--help\" ]; then printf '%s\\n' '--prompt-file-alias x--prompt-file --prompt-file=<path>'; exit 0; fi\nprintf '%s\\n' \"$*\" >> " + argsLog + "\n"
	if err := os.WriteFile(filepath.Join(bin, "cursor-agent"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	if err := (Cursor{}).Send(context.Background(), t.TempDir(), "ses_42", promptSentinel); err != nil {
		t.Fatal(err)
	}
	assertCursorLegacyArgs(t, argsLog)
}
