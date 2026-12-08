package config

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestLoadAndValidate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	data := `[defaults]
source = "ref"
ref = "main"
agent = "claude"

[[templates]]
label = "ask why"
body = "Why was this written?"

[agents.claude]
icon = "C"
session_dir = "/tmp/claude-projects"
permission_mode = "acceptEdits"
`
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if c.Defaults.Source != "ref" || c.Defaults.Ref != "main" || c.Defaults.Agent != "claude" {
		t.Errorf("defaults = %+v", c.Defaults)
	}
	if len(c.Templates) != 1 || c.Templates[0].Label != "ask why" {
		t.Errorf("templates = %+v", c.Templates)
	}
	if c.Agents["claude"].SessionDir != "/tmp/claude-projects" {
		t.Errorf("agents = %+v", c.Agents)
	}
}

func TestLoadMissingIsEmpty(t *testing.T) {
	c, err := Load(filepath.Join(t.TempDir(), "missing.toml"))
	if err != nil || c.Defaults.Source != "" {
		t.Fatalf("config = %+v, %v", c, err)
	}
	if c.RememberLastUsed || len(c.Favorites) != 0 {
		t.Fatalf("opt-ins must default off: %+v", c)
	}
}

func TestLoadSessionOptIns(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	data := `remember_last_used = true
favorites = ["claude/abc", "opencode/def"]
`
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if !c.RememberLastUsed {
		t.Error("remember_last_used did not load")
	}
	want := []string{"claude/abc", "opencode/def"}
	if !slices.Equal(c.Favorites, want) {
		t.Errorf("favorites = %v, want %v", c.Favorites, want)
	}
}

func TestLoadRejectsUnknownSource(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad.toml")
	if err := os.WriteFile(path, []byte("[defaults]\nsource = \"magic\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("expected an error for an unknown source")
	}
}

func TestApplyEnvDoesNotOverride(t *testing.T) {
	t.Setenv("NITPICK_ICON_CLAUDE", "")
	t.Setenv("NITPICK_CLAUDE_PROJECTS_DIR", "")
	c := Config{Agents: map[string]AgentOptions{
		"claude": {Icon: "X", SessionDir: "/from/config", PermissionMode: "acceptEdits"},
	}}
	c.Apply()
	if os.Getenv("NITPICK_ICON_CLAUDE") != "X" {
		t.Errorf("icon = %q", os.Getenv("NITPICK_ICON_CLAUDE"))
	}
	if os.Getenv("NITPICK_CLAUDE_PROJECTS_DIR") != "/from/config" {
		t.Errorf("session dir = %q", os.Getenv("NITPICK_CLAUDE_PROJECTS_DIR"))
	}
	t.Setenv("NITPICK_ICON_CLAUDE", "from-env")
	c.Apply()
	if os.Getenv("NITPICK_ICON_CLAUDE") != "from-env" {
		t.Error("env value was overwritten by config")
	}
}

func TestIconsConfigAppliesToEnv(t *testing.T) {
	t.Setenv("NITPICK_ICONS", "")
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte("icons = \"ascii\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if c.Icons != "ascii" {
		t.Fatalf("icons = %q, want ascii", c.Icons)
	}
	c.Apply()
	if got := os.Getenv("NITPICK_ICONS"); got != "ascii" {
		t.Errorf("NITPICK_ICONS = %q, want ascii", got)
	}
}

func TestLoadRejectsUnknownIconSet(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad.toml")
	if err := os.WriteFile(path, []byte("icons = \"magic\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("expected an error for an unknown icon set")
	}
}

func TestApplySessionDirForAdditionalAgents(t *testing.T) {
	for _, tc := range []struct{ id, env string }{
		{"amp", "NITPICK_AMP_SESSION_DIR"},
		{"roo", "NITPICK_ROO_SESSION_DIR"},
		{"windsurf", "NITPICK_WINDSURF_SESSION_DIR"},
	} {
		t.Run(tc.id, func(t *testing.T) {
			t.Setenv(tc.env, "")
			c := Config{Agents: map[string]AgentOptions{
				tc.id: {SessionDir: "/tmp/" + tc.id},
			}}
			c.Apply()
			if got := os.Getenv(tc.env); got != "/tmp/"+tc.id {
				t.Errorf("%s = %q, want %q", tc.env, got, "/tmp/"+tc.id)
			}
		})
	}
}
