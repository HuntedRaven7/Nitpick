package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/HuntedRaven7/nitpick/internal/plugin"
)

const pluginFallbackIcon = "\uf1e6" // nf-fa-plug

// pluginHarness adapts an installed plugin command to the harness seams. The
// plugin owns its session storage and delivery; Nitpick only speaks the small
// external-command protocol.
type pluginHarness struct {
	plugin.Plugin
	path string
}

func pluginHarnesses() []Harness {
	installed, err := plugin.Installed()
	if err != nil {
		return nil
	}
	var out []Harness
	for _, p := range installed {
		path := p.CommandPath()
		if path == "" {
			continue
		}
		// A plugin cannot shadow a compiled-in harness.
		if _, builtIn := builtInByID(p.ID); builtIn {
			continue
		}
		out = append(out, pluginHarness{Plugin: p, path: path})
	}
	return out
}

func (h pluginHarness) ID() string { return h.Plugin.ID }

func (h pluginHarness) Name() string { return h.Plugin.Name }

func (h pluginHarness) Icon() string {
	if h.Plugin.Icon != "" && os.Getenv(iconSetEnv) != "ascii" {
		return h.Plugin.Icon
	}
	return icon(h.ID(), pluginFallbackIcon)
}

func (h pluginHarness) Detect() bool { return h.path != "" }

// pluginSession is the JSON shape returned by `<command> sessions <repoRoot>`.
type pluginSession struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Directory string    `json:"directory"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (h pluginHarness) ListSessions(repoRoot string) ([]Session, error) {
	out, err := runCommand(context.Background(), h.Dir, "plugin "+h.ID(), nil, h.path, "sessions", repoRoot)
	if err != nil {
		return nil, err
	}
	var raw []pluginSession
	if err := json.Unmarshal([]byte(out), &raw); err != nil {
		return nil, fmt.Errorf("plugin %s sessions: %w", h.ID(), err)
	}
	match := repoMatcher(repoRoot)
	var sessions []Session
	for _, s := range raw {
		if s.ID == "" || !match(s.Directory) {
			continue
		}
		title := s.Title
		if title == "" {
			title = s.ID
		}
		title = sanitizeTitle(title)
		sessions = append(sessions, Session{
			ID:        s.ID,
			Title:     title,
			Directory: s.Directory,
			UpdatedAt: s.UpdatedAt,
		})
	}
	sortSessions(sessions)
	return sessions, nil
}

// Send writes the prompt to the plugin's stdin. An empty session ID asks the
// plugin to start a new conversation.
func (h pluginHarness) Send(ctx context.Context, repoRoot, sessionID, prompt string) error {
	_, err := runCommand(ctx, h.Dir, "plugin "+h.ID(), strings.NewReader(prompt), h.path, "send", repoRoot, sessionID)
	return err
}

func (h pluginHarness) SendStream(ctx context.Context, repoRoot, sessionID, prompt string) (*Stream, error) {
	return streamCommand(ctx, h.Dir, "plugin "+h.ID(), strings.NewReader(prompt), h.path, "send", repoRoot, sessionID)
}
