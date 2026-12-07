package ui

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestEditorArgsPrecedence(t *testing.T) {
	for _, tc := range []struct {
		name       string
		configured string
		env        string
		want       []string
	}{
		{"config wins", "nvim", "code --wait", []string{"nvim", "+12", "a.txt"}},
		{"env with args", "", "vim -f", []string{"vim", "-f", "+12", "a.txt"}},
		{"vi fallback", "", "", []string{"vi", "+12", "a.txt"}},
		{"absolute path", "/usr/bin/nvim", "", []string{"/usr/bin/nvim", "+12", "a.txt"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := editorArgs(tc.configured, tc.env, "a.txt", 12)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("editorArgs = %q, want %q", got, tc.want)
			}
		})
	}
}

// stubEditor replaces the TUI process runner so tests inspect the command
// without ever launching an editor binary.
func stubEditor(t *testing.T, runErr error) (func() *exec.Cmd, *tea.Cmd) {
	t.Helper()
	original := execProcess
	t.Cleanup(func() { execProcess = original })
	var captured *exec.Cmd
	var returned tea.Cmd
	execProcess = func(cmd *exec.Cmd, done tea.ExecCallback) tea.Cmd {
		captured = cmd
		returned = func() tea.Msg { return done(runErr) }
		return returned
	}
	return func() *exec.Cmd { return captured }, &returned
}

func TestShiftEOpensCurrentFileAndResumesAtSameLine(t *testing.T) {
	captured, returned := stubEditor(t, nil)
	m := helpTestModel(t)
	m.SetEditor("stub-editor")
	m.lineIdx = 1 // the added "world" line is line 2

	before := *m
	next, cmd := sendWithCmd(m, tea.KeyPressMsg{Code: 'E', Text: "E"})
	if cmd == nil || captured() == nil {
		t.Fatalf("Shift+E did not suspend into an editor: cmd=%v captured=%v", cmd, captured())
	}
	want := []string{"stub-editor", "+2", "a.txt"}
	if !reflect.DeepEqual(captured().Args, want) {
		t.Fatalf("editor argv = %q, want %q", captured().Args, want)
	}
	if captured().Dir != before.repoRoot {
		t.Fatalf("editor dir = %q, want %q", captured().Dir, before.repoRoot)
	}
	if next.fileIdx != before.fileIdx || next.lineIdx != before.lineIdx || next.fileView != before.fileView {
		t.Fatalf("Shift+E moved the cursor: before=(%d,%d,%v) after=(%d,%d,%v)",
			before.fileIdx, before.lineIdx, before.fileView, next.fileIdx, next.lineIdx, next.fileView)
	}

	resumed := send(next, (*returned)())
	if resumed.fileIdx != before.fileIdx || resumed.lineIdx != before.lineIdx || resumed.screen != before.screen {
		t.Fatalf("editor did not resume in place: %+v", resumed)
	}
	if strings.Contains(resumed.status, "failed") {
		t.Fatalf("unexpected editor failure: %q", resumed.status)
	}
}

func TestShiftEInFileViewUsesFileLine(t *testing.T) {
	captured, _ := stubEditor(t, nil)
	m := helpTestModel(t)
	path := filepath.Join(m.repoRoot, "a.txt")
	if err := os.WriteFile(path, []byte("one\nworld\nthree\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	m = press(m, tea.KeyEnter) // open the file view
	if !m.fileView {
		t.Fatal("enter did not open the file view")
	}
	m.fileLineIdx = 2
	m.SetEditor("stub-editor")

	next, cmd := sendWithCmd(m, tea.KeyPressMsg{Code: 'E', Text: "E"})
	if cmd == nil || captured() == nil {
		t.Fatal("Shift+E did not open the editor in the file view")
	}
	want := []string{"stub-editor", "+3", "a.txt"}
	if !reflect.DeepEqual(captured().Args, want) {
		t.Fatalf("editor argv = %q, want %q", captured().Args, want)
	}
	if !next.fileView || next.fileLineIdx != 2 {
		t.Fatalf("file view moved: fileView=%v fileLineIdx=%d", next.fileView, next.fileLineIdx)
	}
}

func TestEditorFailureReportsStatusWithoutMoving(t *testing.T) {
	_, returned := stubEditor(t, errors.New("exit 1"))
	m := helpTestModel(t)
	m.SetEditor("stub-editor")
	before := *m

	next, cmd := sendWithCmd(m, tea.KeyPressMsg{Code: 'E', Text: "E"})
	if cmd == nil {
		t.Fatal("Shift+E returned no command")
	}
	resumed := send(next, (*returned)())
	if !strings.Contains(resumed.status, "editor failed") {
		t.Fatalf("status = %q, want an editor failure", resumed.status)
	}
	if resumed.fileIdx != before.fileIdx || resumed.lineIdx != before.lineIdx {
		t.Fatalf("editor failure moved the cursor: %+v", resumed)
	}
}

func TestEditorUsesEnvWhenConfigEmpty(t *testing.T) {
	captured, _ := stubEditor(t, nil)
	t.Setenv("EDITOR", "stub-env --wait")
	m := helpTestModel(t)

	if _, cmd := sendWithCmd(m, tea.KeyPressMsg{Code: 'E', Text: "E"}); cmd == nil || captured() == nil {
		t.Fatal("Shift+E did not launch the configured stub")
	}
	if got := captured().Args[0]; got != "stub-env" {
		t.Fatalf("editor = %q, want stub-env", got)
	}
}
