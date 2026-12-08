package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"time"
)

// Cline discovers sessions through `cline history --json` and delivers through
// `cline --id <session-id> <prompt>`.
type Cline struct{}

func (Cline) ID() string   { return "cline" }
func (Cline) Name() string { return "Cline" }
func (Cline) Icon() string { return icon("cline", baseIconCline) }
func (Cline) Detect() bool { return onPath("cline") }

type clineSession struct {
	SessionID     string `json:"sessionId"`
	CWD           string `json:"cwd"`
	WorkspaceRoot string `json:"workspaceRoot"`
	Prompt        string `json:"prompt"`
	UpdatedAt     string `json:"updatedAt"`
	Title         string `json:"title"`
	Metadata      struct {
		Title string `json:"title"`
	} `json:"metadata"`
}

func (Cline) ListSessions(repoRoot string) ([]Session, error) {
	bin := resolveBinary("cline")
	if bin == "" {
		return nil, fmt.Errorf("cline not found on PATH or in a Homebrew prefix")
	}
	cmd := exec.Command(bin, "history", "--json")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("cline history: %w", err)
	}
	var raw []clineSession
	if err := json.Unmarshal(out, &raw); err != nil {
		return nil, fmt.Errorf("parse cline sessions: %w", err)
	}
	var sessions []Session
	for _, s := range raw {
		dir := s.CWD
		if !sameRepo(dir, repoRoot) {
			dir = s.WorkspaceRoot
		}
		if !sameRepo(dir, repoRoot) {
			continue
		}
		updated, _ := time.Parse(time.RFC3339, s.UpdatedAt)
		title := s.Metadata.Title
		if title == "" {
			title = s.Title
		}
		if title == "" {
			title = shortTitle(s.Prompt, 64)
		}
		sessions = append(sessions, Session{ID: s.SessionID, Title: sanitizeTitle(title), Directory: dir, UpdatedAt: updated})
	}
	sortSessions(sessions)
	return sessions, nil
}

func clineArgs(sessionID, prompt string) []string {
	args := []string{"cline"}
	if sessionID != "" {
		args = append(args, "--id", sessionID)
	}
	args = append(args, prompt)
	return args
}

func (Cline) Send(ctx context.Context, repoRoot, sessionID, prompt string) error {
	_, err := runHarness(ctx, repoRoot, clineArgs(sessionID, prompt)...)
	return err
}

func (Cline) SendStream(ctx context.Context, repoRoot, sessionID, prompt string) (*Stream, error) {
	return runHarnessStream(ctx, repoRoot, clineArgs(sessionID, prompt)...)
}
