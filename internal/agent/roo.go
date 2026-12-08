package agent

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
)

// Roo discovers Roo Code CLI tasks from their on-disk metadata and delivers
// prompts with `roo --print`. Task IDs are UUIDs; resuming passes --session-id.
type Roo struct{}

func (Roo) ID() string   { return "roo" }
func (Roo) Name() string { return "Roo Code" }
func (Roo) Icon() string { return icon("roo", baseIconRoo) }
func (Roo) Detect() bool { return onPath("roo") }

// rooTask is the metadata Roo writes beside each task's conversation history.
type rooTask struct {
	ID        string `json:"id"`
	Task      string `json:"task"`
	Workspace string `json:"workspace"`
	TS        any    `json:"ts"`
}

func rooSessionsDir() string {
	return envDir("NITPICK_ROO_SESSION_DIR", "/.vscode-mock/global-storage/tasks")
}

func (Roo) ListSessions(repoRoot string) ([]Session, error) {
	return rooSessionsIn(rooSessionsDir(), repoRoot)
}

func rooSessionsIn(base, repoRoot string) ([]Session, error) {
	entries, err := os.ReadDir(base)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	match := repoMatcher(repoRoot)
	var sessions []Session
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		path := filepath.Join(base, entry.Name(), "history_item.json")
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		var raw rooTask
		if json.Unmarshal(data, &raw) != nil {
			continue
		}
		id := raw.ID
		if id == "" {
			id = entry.Name()
		}
		if !match(raw.Workspace) {
			continue
		}
		title := raw.Task
		if title == "" {
			title = "Roo task " + id
		}
		updated := anyTime(raw.TS)
		if updated.IsZero() {
			updated = fileTime(path)
		}
		sessions = append(sessions, Session{
			ID:        id,
			Title:     sanitizeTitle(title),
			Directory: raw.Workspace,
			UpdatedAt: updated,
		})
	}
	sortSessions(sessions)
	return sessions, nil
}

func rooArgs(sessionID string) []string {
	args := []string{"roo", "--print"}
	if sessionID != "" {
		args = append(args, "--session-id", sessionID)
	}
	return append(args, "--stdin-prompt-stream", "--output-format", "stream-json")
}

// rooStdinPrompt wraps the prompt in the NDJSON start command Roo reads.
func rooStdinPrompt(prompt string) string {
	line, _ := json.Marshal(map[string]string{
		"command":   "start",
		"requestId": "1",
		"prompt":    prompt,
	})
	return string(line) + "\n"
}

func (Roo) Send(ctx context.Context, repoRoot, sessionID, prompt string) error {
	_, err := runHarnessWithStdin(ctx, repoRoot, rooStdinPrompt(prompt), rooArgs(sessionID)...)
	return err
}

func (Roo) SendStream(ctx context.Context, repoRoot, sessionID, prompt string) (*Stream, error) {
	return runHarnessWithStdinStream(ctx, repoRoot, rooStdinPrompt(prompt), rooArgs(sessionID)...)
}
