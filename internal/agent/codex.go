package agent

import (
	"context"
	"os"
	"path/filepath"
	"strings"
)

// Codex discovers sessions in ~/.codex/sessions and delivers through
// `codex exec resume`.
type Codex struct{}

func (Codex) ID() string   { return "codex" }
func (Codex) Name() string { return "codex" }
func (Codex) Icon() string { return icon("codex", baseIconCodex) }
func (Codex) Detect() bool { return onPath("codex") }

func codexSessionsDir() string {
	return envDir("NITPICK_CODEX_SESSIONS_DIR", "/.codex/sessions")
}

func (Codex) ListSessions(repoRoot string) ([]Session, error) {
	return codexSessionsIn(codexSessionsDir(), repoRoot)
}

func codexSessionsIn(base, repoRoot string) ([]Session, error) {
	entries, err := os.ReadDir(base)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var sessions []Session
	match := repoMatcher(repoRoot)
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		_ = filepath.WalkDir(filepath.Join(base, entry.Name()), func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() || filepath.Ext(path) != ".jsonl" {
				return nil
			}
			records := jsonlHead(path, 80)
			if len(records) == 0 || str(records[0], "type") != "session_meta" {
				return nil
			}
			meta := mapAt(records[0], "payload")
			cwd := str(meta, "cwd")
			if !match(cwd) {
				return nil
			}
			id := str(meta, "id")
			if id == "" {
				id = strings.TrimSuffix(filepath.Base(path), ".jsonl")
			}
			title := ""
			for _, rec := range records {
				payload := mapAt(rec, "payload")
				if str(payload, "type") == "user_message" {
					title = shortTitle(str(payload, "message"), 64)
					break
				}
			}
			if title == "" {
				title = id
			}
			updated := anyTime(meta["timestamp"])
			if updated.IsZero() {
				updated = fileTime(path)
			}
			sessions = append(sessions, Session{ID: id, Title: sanitizeTitle(title), Directory: cwd, UpdatedAt: updated})
			return nil
		})
	}
	sortSessions(sessions)
	return sessions, nil
}

func codexArgs(sessionID string) []string {
	args := []string{"codex", "exec"}
	if sessionID != "" {
		args = append(args, "resume", sessionID)
	}
	return append(args, "-")
}

func (Codex) Send(ctx context.Context, repoRoot, sessionID, prompt string) error {
	_, err := runHarnessWithStdin(ctx, repoRoot, prompt, codexArgs(sessionID)...)
	return err
}

func (Codex) SendStream(ctx context.Context, repoRoot, sessionID, prompt string) (*Stream, error) {
	return runHarnessWithStdinStream(ctx, repoRoot, prompt, codexArgs(sessionID)...)
}
