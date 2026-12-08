package agent

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestHarnessCmdHasNoInteractiveStdin(t *testing.T) {
	cmd, err := harnessCmd(context.Background(), t.TempDir(), "sh", "-c", "true")
	if err != nil {
		t.Fatal(err)
	}
	if cmd.Stdin != nil {
		t.Fatalf("Stdin = %v, want nil (os.DevNull)", cmd.Stdin)
	}
}

func TestRunHarnessStreamShowsOutputBeforeExit(t *testing.T) {
	bin := t.TempDir()
	script := "#!/bin/sh\nprintf 'first\\n'\nsleep 1\nprintf 'second\\n'\n"
	if err := os.WriteFile(filepath.Join(bin, "opencode"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	stream, err := runHarnessStream(context.Background(), t.TempDir(), "opencode", "run", "ses_1", "prompt")
	if err != nil {
		t.Fatal(err)
	}

	type result struct {
		line string
		err  error
	}
	first := make(chan result, 1)
	go func() {
		line, err := stream.ReadLine()
		first <- result{line: line, err: err}
	}()
	select {
	case got := <-first:
		if got.err != nil || got.line != "first\n" {
			t.Fatalf("first line = %q, err = %v", got.line, got.err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("first line was not available while the process was still running")
	}

	if line, err := stream.ReadLine(); err != nil || line != "second\n" {
		t.Fatalf("second line = %q, err = %v", line, err)
	}
	if line, err := stream.ReadLine(); err != io.EOF || line != "" {
		t.Fatalf("end of stream = %q, err = %v", line, err)
	}
	if err := stream.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
}

func TestRunHarnessStreamReportsFailure(t *testing.T) {
	bin := t.TempDir()
	script := "#!/bin/sh\nprintf 'boom\\n' >&2\nexit 3\n"
	if err := os.WriteFile(filepath.Join(bin, "opencode"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	stream, err := runHarnessStream(context.Background(), t.TempDir(), "opencode", "run", "prompt")
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	for {
		line, err := stream.ReadLine()
		out.WriteString(line)
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("ReadLine: %v", err)
		}
	}
	if !strings.Contains(out.String(), "boom") {
		t.Fatalf("stderr was not streamed: %q", out.String())
	}
	err = stream.Close()
	if err == nil || !strings.Contains(err.Error(), "exit status 3") {
		t.Fatalf("Close error = %v, want exit status 3", err)
	}
}

func TestSendStreamCommands(t *testing.T) {
	bin := t.TempDir()
	logFile := filepath.Join(bin, "args.log")
	for _, name := range []string{"opencode", "claude", "codex", "pi", "copilot", "cline", "cn", "cursor-agent", "gemini", "aider", "amp", "kilo", "roo", "windsurf"} {
		script := "#!/bin/sh\nif [ \"$1\" = \"--help\" ]; then printf '%s\\n' '--prompt-file'; exit 0; fi\nprintf '%s\\n' \"$*\" | sed -E 's@[^ ]*nitpick-prompt-[^ ]*@<prompt-file>@g' >> " + logFile + "\n"
		if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	for _, h := range All {
		stream, err := h.SendStream(context.Background(), t.TempDir(), "ses_42", "explain this")
		if err != nil {
			t.Fatalf("%s.SendStream: %v", h.ID(), err)
		}
		for {
			_, err := stream.ReadLine()
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Fatalf("%s ReadLine: %v", h.ID(), err)
			}
		}
		if err := stream.Close(); err != nil {
			t.Fatalf("%s Close: %v", h.ID(), err)
		}
	}
	data, err := os.ReadFile(logFile)
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Split(strings.TrimSpace(string(data)), "\n")
	want := []string{
		"run --session ses_42",
		"-p --resume ses_42 --permission-mode acceptEdits",
		"exec resume ses_42 -",
		"--print --session ses_42",
		"--resume=ses_42",
		"--id ses_42",
		"--fork ses_42 -p",
		"--prompt-file <prompt-file> --resume ses_42 --yolo",
		"--approval-mode auto_edit --resume ses_42",
		"--yes-always --restore-chat-history --chat-history-file .aider.chat.history.md --message-file <prompt-file>",
		"threads continue ses_42 -x",
		"run --session ses_42",
		"--print --session-id ses_42 --stdin-prompt-stream --output-format stream-json",
		"--print --resume ses_42 --prompt-file <prompt-file>",
	}
	if len(got) != len(want) {
		t.Fatalf("got %d commands: %q", len(got), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("command %d = %q, want %q", i, got[i], want[i])
		}
	}
}
func TestRunHarnessStreamCloseCancelsPendingOutput(t *testing.T) {
	bin := t.TempDir()
	script := "#!/bin/sh\nprintf 'first\\n'\nexec sleep 30\n"
	if err := os.WriteFile(filepath.Join(bin, "stalling-agent"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	stream, err := runHarnessStream(context.Background(), t.TempDir(), "stalling-agent", "run")
	if err != nil {
		t.Fatal(err)
	}
	line, err := stream.ReadLine()
	if err != nil || line != "first\n" {
		t.Fatalf("first line = %q, err = %v", line, err)
	}

	done := make(chan error, 1)
	start := time.Now()
	go func() { done <- stream.Close() }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Close: %v", err)
		}
		elapsed := time.Since(start)
		t.Logf("Close cancelled the pending delivery in %v", elapsed)
		if elapsed > 2*time.Second {
			t.Fatalf("Close took %v, want under 2s", elapsed)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Close did not cancel the pending delivery within 2s")
	}
	if state := stream.cmd.ProcessState; state == nil {
		t.Fatal("process was not reaped")
	}
}
