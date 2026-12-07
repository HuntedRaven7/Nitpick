// Package agent discovers installed coding harnesses, lists their sessions
// for a repository, and delivers review prompts to a chosen session.
package agent

import (
	"context"
	"time"
)

// Session is one agent conversation relevant to the current repository.
type Session struct {
	ID        string
	Title     string
	Directory string
	UpdatedAt time.Time
	AgentID   string // ID of the harness that owns this session
}

// Harness is the single seam every supported agent implements.
type Harness interface {
	ID() string
	Name() string
	Icon() string // Nerd Font glyph
	Detect() bool // binary present on PATH
	ListSessions(repoRoot string) ([]Session, error)
	Send(ctx context.Context, repoRoot, sessionID, prompt string) error
	SendStream(ctx context.Context, repoRoot, sessionID, prompt string) (*Stream, error)
}
