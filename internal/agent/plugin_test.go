package agent

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/HuntedRaven7/nitpick/internal/plugin"
)

const stubScript = `#!/bin/sh
set -eu
case "$1" in
  sessions)
    printf '[{"id":"ses-1","title":"stub session","directory":"%s","updated_at":"2026-01-02T03:04:05Z"},{"id":"ses-away","title":"elsewhere","directory":"/nonexistent/nitpick-away","updated_at":"2026-01-02T03:04:05Z"}]\n' "$2"
    ;;
  send)
    cat > "$NITPICK_TEST_STUB_OUT"
    printf 'delivered %s\n' "$3"
    ;;
  *)
    exit 2
    ;;
esac
`

func installStubPlugin(t *testing.T, manifest string) string {
	t.Helper()
	root := t.TempDir()
	t.Setenv("NITPICK_PLUGIN_DIR", root)
	dir := t.TempDir()
	for name, content := range map[string]string{
		plugin.ManifestFileName: manifest,
		"bin/stub.sh":           stubScript,
	} {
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
	if _, err := plugin.Install(dir); err != nil {
		t.Fatal(err)
	}
	return root
}

func stubManifest(id string) string {
	return `{"id":"` + id + `","name":"Stub Agent","command":"bin/stub.sh","protocol":1}`
}

func findHarness(hs []Harness, id string) (Harness, bool) {
	for _, h := range hs {
		if h.ID() == id {
			return h, true
		}
	}
	return nil, false
}

func TestPluginDetectionAndSessions(t *testing.T) {
	installStubPlugin(t, stubManifest("stubagent"))
	root := t.TempDir()

	h, ok := findHarness(Detected(), "stubagent")
	if !ok {
		t.Fatalf("plugin not detected: %+v", Detected())
	}
	if h.Name() != "Stub Agent" || h.Icon() == "" {
		t.Fatalf("unexpected plugin harness: %s %q", h.Name(), h.Icon())
	}
	if found, ok := ByID("stubagent"); !ok || found.ID() != h.ID() {
		t.Fatal("ByID did not find the plugin")
	}

	sessions := AllSessions(root)
	got, ok := findSession(sessions, "ses-1")
	if !ok {
		t.Fatalf("plugin session missing: %+v", sessions)
	}
	if got.AgentID != "stubagent" || got.Title != "stub session" || got.UpdatedAt.Year() != 2026 {
		t.Fatalf("unexpected plugin session: %+v", got)
	}
	if _, ok := findSession(sessions, "ses-away"); ok {
		t.Fatal("session outside the repository should be filtered")
	}
}

func findSession(sessions []Session, id string) (Session, bool) {
	for _, s := range sessions {
		if s.ID == id {
			return s, true
		}
	}
	return Session{}, false
}

func TestPluginSendAndStream(t *testing.T) {
	installStubPlugin(t, stubManifest("stubagent"))
	root := t.TempDir()
	out := filepath.Join(t.TempDir(), "prompt.txt")
	t.Setenv("NITPICK_TEST_STUB_OUT", out)

	h, ok := ByID("stubagent")
	if !ok {
		t.Fatal("plugin not found")
	}
	if err := Send(context.Background(), h, root, "ses-1", "please fix"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "please fix" {
		t.Fatalf("prompt = %q", data)
	}

	stream, err := h.SendStream(context.Background(), root, "ses-1", "streamed prompt")
	if err != nil {
		t.Fatal(err)
	}
	for {
		line, err := stream.ReadLine()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(line, "delivered ses-1") {
			t.Fatalf("stream line = %q", line)
		}
	}
	if err := stream.Close(); err != nil {
		t.Fatal(err)
	}
	data, err = os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "streamed prompt" {
		t.Fatalf("streamed prompt = %q", data)
	}
}

func TestPluginIgnoresBrokenAndShadowingManifests(t *testing.T) {
	root := installStubPlugin(t, stubManifest("claude"))
	if h, ok := findHarness(pluginHarnesses(), "claude"); ok {
		t.Fatalf("plugin shadowed the built-in id: %v", h)
	}
	broken := filepath.Join(root, "broken")
	if err := os.MkdirAll(broken, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(broken, plugin.ManifestFileName), []byte("bad json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if len(pluginHarnesses()) != 0 {
		t.Fatal("broken or shadowing plugins should not produce harnesses")
	}
}
func TestPluginDisplayTextSanitized(t *testing.T) {
	installStubPlugin(t, `{"id":"stubagent","name":"Stub \u001b]52;c;cGF5bG9hZA==\u0007Agent","icon":"\u001b[31m\ue0b0","command":"bin/stub.sh","protocol":1}`)
	h, ok := findHarness(Detected(), "stubagent")
	if !ok {
		t.Fatalf("plugin not detected: %+v", Detected())
	}
	if h.Name() != "Stub ]52;c;cGF5bG9hZA==Agent" || h.Icon() != "[31m\ue0b0" {
		t.Fatalf("plugin harness name = %q, icon = %q", h.Name(), h.Icon())
	}
}

func TestPluginSessionTitleSanitized(t *testing.T) {
	root := t.TempDir()
	dir := t.TempDir()
	session := `{"id":"ses-1","title":"Fix \u001b]52;c;cGF5bG9hZA==\u0007the \u009fparser \u00e9\ue0b0","directory":"` + root + `","updated_at":"2026-01-02T03:04:05Z"}`
	script := `#!/bin/sh
printf '%s\n' '[` + session + `]'
`
	path := filepath.Join(dir, "sessions.sh")
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	h := pluginHarness{
		Plugin: plugin.Plugin{Manifest: plugin.Manifest{ID: "stubagent"}, Dir: dir},
		path:   path,
	}
	sessions, err := h.ListSessions(root)
	if err != nil || len(sessions) != 1 {
		t.Fatalf("sessions = %v, %v", sessions, err)
	}
	if want := "Fix ]52;c;cGF5bG9hZA==the parser \u00e9\ue0b0"; sessions[0].Title != want {
		t.Errorf("plugin title = %q, want %q", sessions[0].Title, want)
	}
}
