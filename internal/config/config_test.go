package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadAndValidate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	data := `editor = "nvim"
[defaults]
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
	if c.Editor != "nvim" {
		t.Errorf("editor = %q, want nvim", c.Editor)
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
