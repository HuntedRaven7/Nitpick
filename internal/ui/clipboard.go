package ui

import (
	"errors"
	"os/exec"
	"strings"
)

// errNoClipboardTool reports that no available clipboard command accepted the
// text. Callers fall back to the file export when they see it.
var errNoClipboardTool = errors.New("no clipboard tool available")

type clipboardTool struct {
	name string
	args []string
}

// clipboardTools lists the platform commands that read text from stdin and
// place it on the system clipboard. The first command that succeeds wins.
var clipboardTools = []clipboardTool{
	{name: "pbcopy"},
	{name: "wl-copy"},
	{name: "xclip", args: []string{"-selection", "clipboard"}},
	{name: "xsel", args: []string{"--clipboard", "--input"}},
	{name: "clip"},
}

// copyToClipboard sends text to the first working platform clipboard tool and
// returns that tool's name. Text goes through stdin, never a shell.
func copyToClipboard(text string) (string, error) {
	for _, tool := range clipboardTools {
		path, err := exec.LookPath(tool.name)
		if err != nil {
			continue
		}
		cmd := exec.Command(path, tool.args...)
		cmd.Stdin = strings.NewReader(text)
		if err := cmd.Run(); err == nil {
			return tool.name, nil
		}
	}
	return "", errNoClipboardTool
}
