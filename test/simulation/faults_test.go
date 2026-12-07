package simulation

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/HuntedRaven7/nitpick/internal/gitx"
	"github.com/HuntedRaven7/nitpick/internal/review"
	"github.com/HuntedRaven7/nitpick/internal/ui"
)

// scenarios are fixed: same script and same key sequence reproduce the same
// run. Faults are injected through the agent binary rather than mocked inside
// the UI, so delivery and stream handling stay on the real path.
var scenarios = []struct {
	name     string
	script   string
	expected string
}{
	{
		name:     "success",
		script:   "#!/bin/sh\nprintf 'working line\\nfinished line\\n'\n",
		expected: "finished line",
	},
	{
		name:     "agent fails",
		script:   "#!/bin/sh\nprintf 'agent failed\\n' >&2\nexit 1\n",
		expected: "failed",
	},
	{
		name:     "agent emits nothing",
		script:   "#!/bin/sh\nexit 0\n",
		expected: "sent",
	},
}

func TestScriptedFaultScenarios(t *testing.T) {
	for _, sc := range scenarios {
		t.Run(sc.name, func(t *testing.T) {
			repo := t.TempDir()
			run(t, repo, "git", "init", "-q")
			run(t, repo, "git", "config", "user.email", "sim@example.com")
			run(t, repo, "git", "config", "user.name", "Sim")
			write(t, filepath.Join(repo, "a.txt"), "hello\n")
			run(t, repo, "git", "add", "a.txt")
			run(t, repo, "git", "commit", "-qm", "init")
			write(t, filepath.Join(repo, "a.txt"), "hello\nworld\n")

			bin := t.TempDir()
			list := "#!/bin/sh\ncase \"$1 $2\" in\n  'session list') printf '[{\"id\":\"ses_sim\",\"title\":\"Sim\",\"updated\":1700000000000,\"directory\":\"$(pwd)\"}]\\n' ;;\n  *) " + strings.TrimPrefix(sc.script, "#!/bin/sh\n") + " ;;\nesac\n"
			write(t, filepath.Join(bin, "opencode"), list)
			if err := os.Chmod(filepath.Join(bin, "opencode"), 0o755); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

			draft := filepath.Join(repo, ".nitpick", "review.json")
			var model tea.Model = ui.New(repo, draft, review.Review{}, false, gitx.WorkingTree, "")
			model, cmd := model.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
			if cmd != nil {
				model, _ = model.Update(cmd())
			}
			if cmd := model.Init(); cmd != nil {
				model, _ = model.Update(cmd())
			}
			press := func(key rune) {
				model, _ = model.Update(tea.KeyPressMsg{Code: key, Text: string(key)})
			}
			drain := func() {
				for i := 0; i < 40 && cmd != nil; i++ {
					model, cmd = model.Update(cmd())
				}
			}
			press('c')
			for _, r := range "fault note" {
				press(r)
			}
			model, _ = model.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
			press('s')
			model, cmd = model.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
			drain()
			press('j')
			model, cmd = model.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
			drain()
			press('y')
			for i := 0; i < 40; i++ {
				if cmd == nil {
					break
				}
				model, cmd = model.Update(cmd())
			}

			view := model.View().Content
			if !strings.Contains(view, sc.expected) {
				t.Errorf("view missing %q:\n%s", sc.expected, view)
			}
			saved, err := review.Load(draft)
			if err != nil || len(saved.Comments) != 1 || saved.Comments[0].Body != "fault note" {
				t.Fatalf("draft after %s = %+v, %v", sc.name, saved, err)
			}
		})
	}
}
