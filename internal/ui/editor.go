package ui

import (
	"fmt"
	"os"
	"os/exec"
	"strings"

	tea "charm.land/bubbletea/v2"
)

// execProcess suspends the TUI while the external editor runs. Tests replace
// it with a stub so no editor binary is ever launched.
var execProcess = tea.ExecProcess

type editorFinishedMsg struct{ err error }

// editorArgs resolves the editor from config, then $EDITOR, then vi. The +N
// argument jumps to a line in vi-family editors, including the vi fallback.
func editorArgs(configured, envEditor, path string, line int) []string {
	name := strings.TrimSpace(configured)
	if name == "" {
		name = strings.TrimSpace(envEditor)
	}
	if name == "" {
		name = "vi"
	}
	return append(strings.Fields(name), fmt.Sprintf("+%d", line), path)
}

// openExternalEditor suspends the TUI on a command that opens the current
// file at the current line. No review state changes, so the editor resumes in
// the same place.
func (m *model) openExternalEditor() tea.Cmd {
	f, ok := m.currentFile()
	if !ok {
		m.status = "no file to open"
		return nil
	}

	line := 1
	if m.fileView {
		if m.fileLineIdx >= 0 && m.fileLineIdx < len(m.fileLines) {
			line = m.fileLineIdx + 1
		}
	} else if lines := m.currentLines(); m.lineIdx >= 0 && m.lineIdx < len(lines) {
		if n := lines[m.lineIdx].NewNo; n > 0 {
			line = n
		} else if n := lines[m.lineIdx].OldNo; n > 0 {
			line = n
		}
	}

	argv := editorArgs(m.externalEditor, os.Getenv("EDITOR"), f.Path, line)
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir = m.repoRoot
	return execProcess(cmd, func(err error) tea.Msg {
		return editorFinishedMsg{err: err}
	})
}
