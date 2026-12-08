package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"sort"
	"strings"
	"time"
)

// Opencode discovers sessions through `opencode session list` and delivers
// through `opencode run --session`.
type Opencode struct{}

func (Opencode) ID() string   { return "opencode" }
func (Opencode) Name() string { return "opencode" }
func (Opencode) Icon() string { return icon("opencode", baseIconOpencode) }
func (Opencode) Detect() bool { return onPath("opencode") }

type opencodeSession struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Updated   int64  `json:"updated"`
	Directory string `json:"directory"`
}

func (Opencode) ListSessions(repoRoot string) ([]Session, error) {
	bin := resolveBinary("opencode")
	if bin == "" {
		return nil, fmt.Errorf("opencode not found on PATH or in a Homebrew prefix")
	}
	cmd := exec.Command(bin, "session", "list", "--format", "json")
	cmd.Dir = repoRoot
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("opencode session list: %w", err)
	}
	var raw []opencodeSession
	if err := json.Unmarshal(out, &raw); err != nil {
		return nil, fmt.Errorf("parse opencode sessions: %w", err)
	}
	var sessions []Session
	match := repoMatcher(repoRoot)
	for _, s := range raw {
		if !match(s.Directory) {
			continue
		}
		title := s.Title
		if title == "" {
			title = s.ID
		}
		sessions = append(sessions, Session{
			ID:        s.ID,
			Title:     sanitizeTitle(title),
			Directory: s.Directory,
			UpdatedAt: time.UnixMilli(s.Updated),
		})
	}
	sortSessions(sessions)
	return sessions, nil
}

func opencodeArgs(sessionID, prompt string) []string {
	args := []string{"opencode", "run"}
	if sessionID != "" {
		args = append(args, "--session", sessionID)
	}
	return append(args, prompt)
}

func (Opencode) Send(ctx context.Context, repoRoot, sessionID, prompt string) error {
	_, err := runHarness(ctx, repoRoot, opencodeArgs(sessionID, prompt)...)
	return err
}

func (Opencode) SendStream(ctx context.Context, repoRoot, sessionID, prompt string) (*Stream, error) {
	return runHarnessStream(ctx, repoRoot, opencodeArgs(sessionID, prompt)...)
}

func sortSessions(sessions []Session) {
	sort.Slice(sessions, func(i, j int) bool {
		return sessions[i].UpdatedAt.After(sessions[j].UpdatedAt)
	})
}

func shortTitle(s string, max int) string {
	s = strings.Join(strings.Fields(s), " ")
	r := []rune(s)
	if len(r) > max {
		return string(r[:max-1]) + "…"
	}
	return s
}
