package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"time"
)

// Kilo discovers sessions through `kilo session list` and delivers prompts
// through `kilo run`. Kilo CLI is an OpenCode fork, so both the session JSON
// and the run flags follow OpenCode's shape.
type Kilo struct{}

func (Kilo) ID() string   { return "kilo" }
func (Kilo) Name() string { return "Kilo Code" }
func (Kilo) Icon() string { return icon("kilo", baseIconKilo) }
func (Kilo) Detect() bool { return onPath("kilo") }

type kiloSession struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Updated   int64  `json:"updated"`
	Directory string `json:"directory"`
}

func (Kilo) ListSessions(repoRoot string) ([]Session, error) {
	bin := resolveBinary("kilo")
	if bin == "" {
		return nil, fmt.Errorf("kilo not found on PATH or in a Homebrew prefix")
	}
	// --all includes sessions from every worktree of a project.
	cmd := exec.Command(bin, "session", "list", "--format", "json", "--all")
	cmd.Dir = repoRoot
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("kilo session list: %w", err)
	}
	var raw []kiloSession
	if err := json.Unmarshal(out, &raw); err != nil {
		return nil, fmt.Errorf("parse kilo sessions: %w", err)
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

func kiloArgs(sessionID, prompt string) []string {
	args := []string{"kilo", "run"}
	if sessionID != "" {
		args = append(args, "--session", sessionID)
	}
	return append(args, prompt)
}

func (Kilo) Send(ctx context.Context, repoRoot, sessionID, prompt string) error {
	_, err := runHarness(ctx, repoRoot, kiloArgs(sessionID, prompt)...)
	return err
}

func (Kilo) SendStream(ctx context.Context, repoRoot, sessionID, prompt string) (*Stream, error) {
	return runHarnessStream(ctx, repoRoot, kiloArgs(sessionID, prompt)...)
}
