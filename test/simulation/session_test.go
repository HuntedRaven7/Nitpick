package simulation

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/HuntedRaven7/nitpick/internal/gitx"
	"github.com/HuntedRaven7/nitpick/internal/review"
	"github.com/HuntedRaven7/nitpick/internal/ui"
)

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func run(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s: %v: %s", strings.Join(args, " "), err, out)
	}
}

// TestScriptedAgentRun simulates a reviewer adding a comment, choosing a
// session, confirming, and watching streamed output. The agent is a script,
// so the whole sequence is deterministic and contacts no real service.
func TestScriptedAgentRun(t *testing.T) {
	repo := t.TempDir()
	run(t, repo, "git", "init", "-q")
	run(t, repo, "git", "config", "user.email", "sim@example.com")
	run(t, repo, "git", "config", "user.name", "Sim")
	write(t, filepath.Join(repo, "a.txt"), "hello\n")
	run(t, repo, "git", "add", "a.txt")
	run(t, repo, "git", "commit", "-qm", "init")
	write(t, filepath.Join(repo, "a.txt"), "hello\nworld\n")

	bin := t.TempDir()
	script := "#!/bin/sh\ncase \"$1 $2\" in\n  'session list') printf '[{\"id\":\"ses_sim\",\"title\":\"Sim session\",\"updated\":1700000000000,\"directory\":\"$(pwd)\"}]\\n' ;;\n  *) printf 'working line\\nfinished line\\n' ;;\nesac\n"
	write(t, filepath.Join(bin, "opencode"), script)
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
	press('c')
	for _, r := range "please explain" {
		press(r)
	}
	model, _ = model.Update(tea.KeyPressMsg{Code: tea.KeyEnter})

	press('s')
	model, cmd = model.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	for i := 0; i < 20 && cmd != nil; i++ {
		model, cmd = model.Update(cmd())
	}
	press('j')
	model, cmd = model.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	for i := 0; i < 20 && cmd != nil; i++ {
		model, cmd = model.Update(cmd())
	}
	press('y')

	for i := 0; i < 40; i++ {
		if strings.Contains(model.View().Content, "finished line") {
			break
		}
		if cmd == nil {
			break
		}
		model, cmd = model.Update(cmd())
	}
	view := model.View().Content
	for _, want := range []string{"working line", "finished line"} {
		if !strings.Contains(view, want) {
			t.Errorf("streamed view missing %q:\n%s", want, view)
		}
	}
	saved, err := review.Load(draft)
	if err != nil || len(saved.Comments) != 1 || saved.Comments[0].Body != "please explain" {
		t.Fatalf("draft = %+v, %v", saved, err)
	}
}
