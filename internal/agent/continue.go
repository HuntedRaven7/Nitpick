package agent

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// Continue discovers sessions in ~/.continue/sessions (or CONTINUE_GLOBAL_DIR)
// and delivers through the `cn` CLI.
type Continue struct{}

func (Continue) ID() string   { return "continue" }
func (Continue) Name() string { return "Continue" }
func (Continue) Icon() string { return icon("continue", baseIconContinue) }
func (Continue) Detect() bool { return onPath("cn") }

func continueSessionsDir() string {
	if dir := os.Getenv("NITPICK_CONTINUE_SESSIONS_DIR"); dir != "" {
		return dir
	}
	if global := os.Getenv("CONTINUE_GLOBAL_DIR"); global != "" {
		return filepath.Join(global, "sessions")
	}
	return envDir("", "/.continue/sessions")
}

func (Continue) ListSessions(repoRoot string) ([]Session, error) {
	return continueSessionsIn(continueSessionsDir(), repoRoot)
}

// continueSessionsIn reads one JSON document per session. sessions.json holds
// the metadata (notably dateCreated) for the same session IDs.
func continueSessionsIn(base, repoRoot string) ([]Session, error) {
	meta := map[string]map[string]any{}
	if data, err := os.ReadFile(filepath.Join(base, "sessions.json")); err == nil {
		var list []map[string]any
		if json.Unmarshal(data, &list) == nil {
			for _, entry := range list {
				if id := str(entry, "sessionId"); id != "" {
					meta[id] = entry
				}
			}
		}
	}

	entries, err := os.ReadDir(base)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var sessions []Session
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" || entry.Name() == "sessions.json" {
			continue
		}
		path := filepath.Join(base, entry.Name())
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		var raw map[string]any
		if json.Unmarshal(data, &raw) != nil {
			continue
		}
		id := str(raw, "sessionId")
		if id == "" {
			id = strings.TrimSuffix(entry.Name(), ".json")
		}
		cwd := str(raw, "workspaceDirectory")
		if cwd == "" {
			cwd = str(meta[id], "workspaceDirectory")
		}
		if !sameRepo(cwd, repoRoot) {
			continue
		}
		title := shortTitle(str(raw, "title"), 64)
		if title == "" {
			title = shortTitle(str(meta[id], "title"), 64)
		}
		if title == "" {
			if history, ok := raw["history"].([]any); ok {
				for _, item := range history {
					entry, ok := item.(map[string]any)
					if !ok {
						continue
					}
					message := mapAt(entry, "message")
					if str(message, "role") != "user" {
						continue
					}
					title = shortTitle(contentText(message["content"]), 64)
					if title != "" {
						break
					}
				}
			}
		}
		if title == "" {
			title = id
		}
		updated := anyTime(meta[id]["dateCreated"])
		if updated.IsZero() {
			updated = fileTime(path)
		}
		sessions = append(sessions, Session{ID: id, Title: sanitizeTitle(title), Directory: cwd, UpdatedAt: updated})
	}
	sortSessions(sessions)
	return sessions, nil
}

// Send resumes a specific session headlessly. cn only offers --resume for the
// most recent session; --fork <sessionId> reads that session's history.
// -p reads the prompt from stdin and must be the last argument.
func continueArgs(sessionID string) []string {
	args := []string{"cn"}
	if sessionID != "" {
		args = append(args, "--fork", sessionID)
	}
	return append(args, "-p")
}

func (Continue) Send(ctx context.Context, repoRoot, sessionID, prompt string) error {
	_, err := runHarnessWithStdin(ctx, repoRoot, prompt, continueArgs(sessionID)...)
	return err
}

func (Continue) SendStream(ctx context.Context, repoRoot, sessionID, prompt string) (*Stream, error) {
	return runHarnessWithStdinStream(ctx, repoRoot, prompt, continueArgs(sessionID)...)
}
