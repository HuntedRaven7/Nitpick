package plugin

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// gitIn runs git in dir and fails the test with the command output on error.
func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return string(out)
}

func commitFiles(t *testing.T, dir, msg string, files map[string]string) string {
	t.Helper()
	for name, body := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	gitIn(t, dir, "add", "-A")
	gitIn(t, dir, "-c", "user.name=Nitpick Test", "-c", "user.email=test@example.com",
		"commit", "--quiet", "-m", msg)
	return strings.TrimSpace(gitIn(t, dir, "rev-parse", "HEAD"))
}

// remoteRepo builds a bare repo served by a file:// URL with two commits. The
// checkout starts at first; advance moves the branch to second so tests can
// simulate an explicit update without contacting a remote.
func remoteRepo(t *testing.T) (rawURL, first string, advance func(*testing.T)) {
	t.Helper()
	work := t.TempDir()
	gitIn(t, work, "init", "--quiet")
	first = commitFiles(t, work, "first", pluginFiles("remote-stub"))
	updated := pluginFiles("remote-stub")
	updated[ManifestFileName] = `{"id":"remote-stub","name":"Updated Stub","icon":"X","command":"bin/stub.sh"}`
	second := commitFiles(t, work, "second", updated)

	bare := filepath.Join(t.TempDir(), "remote.git")
	gitIn(t, t.TempDir(), "clone", "--bare", "--quiet", work, bare)
	branch := strings.TrimSpace(gitIn(t, bare, "symbolic-ref", "--short", "HEAD"))
	gitIn(t, bare, "update-ref", "refs/heads/"+branch, first)
	advance = func(t *testing.T) {
		t.Helper()
		gitIn(t, bare, "update-ref", "refs/heads/"+branch, second)
	}
	return "file://" + filepath.ToSlash(bare), first, advance
}

func TestInstallRemote(t *testing.T) {
	root := t.TempDir()
	rawURL, first, _ := remoteRepo(t)

	id, commit, err := InstallRemote(rawURL, root)
	if err != nil {
		t.Fatal(err)
	}
	if id != "remote-stub" || commit != first {
		t.Fatalf("InstallRemote = (%q, %q), want (%q, %q)", id, commit, "remote-stub", first)
	}

	manifest, err := ReadManifest(filepath.Join(root, id))
	if err != nil {
		t.Fatal(err)
	}
	if manifest.Source != rawURL || manifest.Commit != first {
		t.Fatalf("stored source/commit = (%q, %q), want (%q, %q)", manifest.Source, manifest.Commit, rawURL, first)
	}
	if manifest.Name != "Stub Agent" {
		t.Fatalf("stored name = %q, want %q", manifest.Name, "Stub Agent")
	}

	t.Setenv(dirEnv, root)
	installed, err := Installed()
	if err != nil {
		t.Fatal(err)
	}
	if len(installed) != 1 || installed[0].ID != id || installed[0].Commit != first {
		t.Fatalf("Installed() = %+v, want one plugin pinned to %q", installed, first)
	}

	id, commit, err = InstallRemote(rawURL, root)
	if err != nil {
		t.Fatal(err)
	}
	if id != "remote-stub" || commit != first {
		t.Fatalf("reinstall = (%q, %q), want (%q, %q)", id, commit, "remote-stub", first)
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("reinstall left %d entries in %q, want 1", len(entries), root)
	}
}

func TestInstallRemotePinsCommit(t *testing.T) {
	root := t.TempDir()
	rawURL, first, advance := remoteRepo(t)
	if _, _, err := InstallRemote(rawURL, root); err != nil {
		t.Fatal(err)
	}

	advance(t)
	if _, _, err := InstallRemote(rawURL, root); err == nil || !strings.Contains(err.Error(), "already installed") {
		t.Fatalf("reinstall after update: got %v, want an explicit-update error", err)
	}
	manifest, err := ReadManifest(filepath.Join(root, "remote-stub"))
	if err != nil {
		t.Fatal(err)
	}
	if manifest.Commit != first {
		t.Fatalf("commit after update = %q, want %q", manifest.Commit, first)
	}
}

func TestInstallRemoteRejectsInvalid(t *testing.T) {
	root := t.TempDir()
	for _, tc := range []struct{ src, want string }{
		{"ssh://host/plugin.git", "https://"},
		{"/tmp/plugin", "https://"},
		{"https://", "https://"},
		{"https://user:secret@host/plugin.git", "credentials"},
		{"file://" + filepath.Join(t.TempDir(), "missing.git"), "clone"},
	} {
		if _, _, err := InstallRemote(tc.src, root); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("InstallRemote(%q) = %v, want error containing %q", tc.src, err, tc.want)
		}
	}

	src := t.TempDir()
	gitIn(t, src, "init", "--quiet")
	commitFiles(t, src, "no manifest", map[string]string{"README.md": "no manifest"})
	bare := filepath.Join(t.TempDir(), "bad.git")
	gitIn(t, t.TempDir(), "clone", "--bare", "--quiet", src, bare)
	if _, _, err := InstallRemote("file://"+filepath.ToSlash(bare), root); err == nil || !strings.Contains(err.Error(), "invalid plugin") {
		t.Fatalf("InstallRemote without manifest = %v, want invalid plugin error", err)
	}
}

func TestInstallRemoteRejectsSymlinkManifest(t *testing.T) {
	src := t.TempDir()
	gitIn(t, src, "init", "--quiet")
	files := pluginFiles("remote-stub")
	files["real.json"] = files[ManifestFileName]
	delete(files, ManifestFileName)
	commitFiles(t, src, "symlink manifest", files)
	if err := os.Symlink("real.json", filepath.Join(src, ManifestFileName)); err != nil {
		t.Fatal(err)
	}
	gitIn(t, src, "add", "-A")
	gitIn(t, src, "-c", "user.name=Nitpick Test", "-c", "user.email=test@example.com",
		"commit", "--quiet", "-m", "link manifest")
	bare := filepath.Join(t.TempDir(), "linked.git")
	gitIn(t, t.TempDir(), "clone", "--bare", "--quiet", src, bare)

	if _, _, err := InstallRemote("file://"+filepath.ToSlash(bare), t.TempDir()); err == nil || !strings.Contains(err.Error(), "not a regular file") {
		t.Fatalf("InstallRemote with symlinked manifest = %v, want regular-file error", err)
	}
}
