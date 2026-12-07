package plugin

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// repoWithPlugin makes a local git repo containing the given files. No remote
// is involved; Install only ever clones this local path.
func repoWithPlugin(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		mode := os.FileMode(0o644)
		if strings.HasPrefix(content, "#!") {
			mode = 0o755
		}
		if err := os.WriteFile(path, []byte(content), mode); err != nil {
			t.Fatal(err)
		}
	}
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.com",
			"GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL=test@example.com",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %s: %v: %s", strings.Join(args, " "), err, out)
		}
	}
	git("init", "--quiet")
	git("add", ".")
	git("commit", "--quiet", "-m", "plugin")
	return dir
}

func manifest(id string) string {
	return `{"id":"` + id + `","name":"Stub Agent","icon":"X","command":"bin/stub.sh"}`
}

func pluginFiles(id string) map[string]string {
	return map[string]string{
		ManifestFileName: manifest(id),
		"bin/stub.sh":    "#!/bin/sh\nexit 0\n",
	}
}

func TestInstallListRemove(t *testing.T) {
	root := t.TempDir()
	t.Setenv(dirEnv, root)
	src := repoWithPlugin(t, pluginFiles("stub"))

	installed, err := Install(src)
	if err != nil {
		t.Fatal(err)
	}
	if installed.ID != "stub" || installed.Name != "Stub Agent" || installed.Command != "bin/stub.sh" {
		t.Fatalf("unexpected plugin: %+v", installed)
	}
	if installed.Protocol != ProtocolVersion {
		t.Fatalf("protocol = %d, want %d", installed.Protocol, ProtocolVersion)
	}
	if installed.Dir != filepath.Join(root, "stub") {
		t.Fatalf("dir = %q", installed.Dir)
	}

	// A second install from the same manifest converges without replacing data.
	again, err := Install(src)
	if err != nil {
		t.Fatalf("reinstall: %v", err)
	}
	if again.Dir != installed.Dir {
		t.Fatalf("reinstall moved the plugin: %q", again.Dir)
	}

	// A broken sibling does not hide a valid plugin.
	if err := os.MkdirAll(filepath.Join(root, "broken"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "broken", ManifestFileName), []byte("not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	found, err := Installed()
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 1 || found[0].ID != "stub" {
		t.Fatalf("installed = %+v", found)
	}

	if err := Remove("stub"); err != nil {
		t.Fatal(err)
	}
	found, err = Installed()
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 0 {
		t.Fatalf("installed after remove = %+v", found)
	}
	if err := Remove("stub"); err == nil {
		t.Fatal("removing an absent plugin should fail")
	}
}

func TestInstallRejectsConflictsAndInvalidRepos(t *testing.T) {
	root := t.TempDir()
	t.Setenv(dirEnv, root)
	src := repoWithPlugin(t, pluginFiles("stub"))
	if _, err := Install(src); err != nil {
		t.Fatal(err)
	}

	files := pluginFiles("stub")
	files[ManifestFileName] = `{"id":"stub","name":"Different","command":"bin/stub.sh"}`
	conflict := repoWithPlugin(t, files)
	if _, err := Install(conflict); err == nil || !strings.Contains(err.Error(), "already installed") {
		t.Fatalf("conflicting install: %v", err)
	}
	if _, err := Install(root); err == nil {
		t.Fatal("installing from a non-repo directory should fail")
	}
	if err := Remove("../escape"); err == nil {
		t.Fatal("removing an invalid id should fail")
	}
}

func TestManifestValidation(t *testing.T) {
	tests := []struct {
		name string
		m    Manifest
	}{
		{"empty id", Manifest{Name: "x", Command: "x"}},
		{"path id", Manifest{ID: "a/b", Name: "x", Command: "x"}},
		{"empty name", Manifest{ID: "a", Command: "x"}},
		{"empty command", Manifest{ID: "a", Name: "x"}},
		{"absolute command", Manifest{ID: "a", Name: "x", Command: "/bin/sh"}},
		{"escaping command", Manifest{ID: "a", Name: "x", Command: "../bin/sh"}},
		{"unknown protocol", Manifest{ID: "a", Name: "x", Command: "x", Protocol: 2}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.m.Validate(); err == nil {
				t.Fatalf("Validate(%+v) should fail", tt.m)
			}
		})
	}
	if err := (Manifest{ID: "a-1_b", Name: "x", Command: "bin/x"}).Validate(); err != nil {
		t.Fatalf("valid manifest rejected: %v", err)
	}
}

func TestCommandPath(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "bin", "stub.sh")
	if err := os.MkdirAll(filepath.Dir(script), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(script, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	p := Plugin{Manifest: Manifest{ID: "a", Command: "bin/stub.sh"}, Dir: dir}
	if got := p.CommandPath(); got != script {
		t.Fatalf("command path = %q, want %q", got, script)
	}
	p.Command = "bin/missing.sh"
	if got := p.CommandPath(); got != "" {
		t.Fatalf("missing command path = %q", got)
	}
	p.Command = "sh"
	if got := p.CommandPath(); got == "" {
		t.Fatal("bare command on PATH should resolve")
	}
}
