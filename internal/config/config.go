// Package config loads Nitpick's optional TOML configuration.
package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

// Defaults are used when a command-line flag is absent.
type Defaults struct {
	Source string `toml:"source"`
	Ref    string `toml:"ref"`
	Agent  string `toml:"agent"`
}

// CommentType is one optional tag a reviewer can attach to a comment.
type CommentType struct {
	ID    string `toml:"id"`
	Label string `toml:"label"`
	Color string `toml:"color"`
}

// Template is a snippet offered in the comment editor.
type Template struct {
	Label string `toml:"label"`
	Body  string `toml:"body"`
}

// AgentOptions override the env-based settings for one agent.
type AgentOptions struct {
	Icon           string `toml:"icon"`
	SessionDir     string `toml:"session_dir"`
	PermissionMode string `toml:"permission_mode"`
	ApprovalMode   string `toml:"approval_mode"`
}

// Config is the root configuration document.
type Config struct {
	Defaults     Defaults                `toml:"defaults"`
	Templates    []Template              `toml:"templates"`
	CommentTypes []CommentType           `toml:"comment_types"`
	Keys         map[string]string       `toml:"keys"`
	Agents       map[string]AgentOptions `toml:"agents"`
	Editor       string                  `toml:"editor"` // name or absolute path; falls back to $EDITOR, then vi
	// Icons selects the icon set: "nerd-font" (default) or "ascii".
	Icons string `toml:"icons"`
	// RememberLastUsed preselects the session chosen in the previous run.
	RememberLastUsed bool `toml:"remember_last_used"`
	// Favorites promotes sessions to the top of the picker. Each entry is
	// "<agent-id>/<session-id>", for example "claude/4f2a1b9c".
	Favorites []string `toml:"favorites"`
}

// DefaultPath returns the platform config location, or empty if it cannot be
// determined.
func DefaultPath() string {
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		return ""
	}
	return filepath.Join(dir, "nitpick", "config.toml")
}

// Load reads a config file. A missing file is an empty config; a malformed
// file is an error so a typo does not silently change behavior.
func Load(path string) (Config, error) {
	if path == "" {
		return Config{}, nil
	}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return Config{}, nil
	}
	if err != nil {
		return Config{}, err
	}
	var c Config
	if err := toml.Unmarshal(data, &c); err != nil {
		return Config{}, fmt.Errorf("parse %s: %w", path, err)
	}
	if err := c.Validate(); err != nil {
		return Config{}, fmt.Errorf("invalid %s: %w", path, err)
	}
	if c.Agents == nil {
		c.Agents = map[string]AgentOptions{}
	}
	return c, nil
}

// Validate rejects values that would put the UI in an unknown state.
func (c Config) Validate() error {
	if _, err := ResolveKeyMap(c.Keys); err != nil {
		return err
	}
	switch c.Defaults.Source {
	case "", "working-tree", "staged", "ref", "pr":
	default:
		return fmt.Errorf("defaults.source %q is not a known diff source", c.Defaults.Source)
	}
	for i, t := range c.Templates {
		if strings.TrimSpace(t.Label) == "" || strings.TrimSpace(t.Body) == "" {
			return fmt.Errorf("templates[%d] needs both label and body", i)
		}
	}
	seenTypes := map[string]bool{}
	for i, t := range c.CommentTypes {
		t.ID = strings.TrimSpace(t.ID)
		c.CommentTypes[i].ID = t.ID
		if t.ID == "" || strings.TrimSpace(t.Label) == "" {
			return fmt.Errorf("comment_types[%d] needs both id and label", i)
		}
		if seenTypes[t.ID] {
			return fmt.Errorf("comment_types[%d] has duplicate id %q", i, t.ID)
		}
		seenTypes[t.ID] = true
	}
	switch c.Icons {
	case "", "nerd-font", "ascii":
	default:
		return fmt.Errorf("icons %q is not a known icon set", c.Icons)
	}
	return nil
}

var sessionDirVars = map[string]string{
	"aider":    "NITPICK_AIDER_CHAT_HISTORY_FILE",
	"amp":      "NITPICK_AMP_SESSION_DIR",
	"claude":   "NITPICK_CLAUDE_PROJECTS_DIR",
	"codex":    "NITPICK_CODEX_SESSIONS_DIR",
	"continue": "NITPICK_CONTINUE_SESSIONS_DIR",
	"copilot":  "NITPICK_COPILOT_SESSIONS_DIR",
	"cursor":   "NITPICK_CURSOR_PROJECTS_DIR",
	"gemini":   "NITPICK_GEMINI_SESSIONS_DIR",
	"pi":       "NITPICK_PI_SESSION_DIR",
	"roo":      "NITPICK_ROO_SESSION_DIR",
	"windsurf": "NITPICK_WINDSURF_SESSION_DIR",
}

// Apply exports agent overrides as env vars for the existing adapters. An
// already-set environment variable always wins, so CI and shell overrides
// keep working.
func (c Config) Apply() {
	set := func(key, value string) {
		if value != "" && os.Getenv(key) == "" {
			_ = os.Setenv(key, value)
		}
	}
	set("NITPICK_ICONS", c.Icons)
	for id, opts := range c.Agents {
		set("NITPICK_ICON_"+strings.ToUpper(id), opts.Icon)
		if key, ok := sessionDirVars[id]; ok {
			set(key, opts.SessionDir)
		}
		switch id {
		case "claude":
			set("NITPICK_CLAUDE_PERMISSION_MODE", opts.PermissionMode)
		case "gemini":
			set("NITPICK_GEMINI_APPROVAL_MODE", opts.ApprovalMode)
		}
	}
}
