package agent

import (
	"context"
	"os"
	"path/filepath"
	"strings"
)

// Pi discovers sessions in ~/.pi/agent/sessions and delivers through
// `pi --session --print`.
type Pi struct{}

func (Pi) ID() string   { return "pi" }
func (Pi) Name() string { return "pi" }
func (Pi) Icon() string { return icon("pi", baseIconPi) }
func (Pi) Detect() bool { return onPath("pi") }

func piSessionsDir() string {
	return envDir("NITPICK_PI_SESSION_DIR", "/.pi/agent/sessions")
}

func (Pi) ListSessions(repoRoot string) ([]Session, error) {
	return piSessionsIn(piSessionsDir(), repoRoot)
}

func piSessionsIn(base, repoRoot string) ([]Session, error) {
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
			records := jsonlHead(path, 60)
			if len(records) == 0 || str(records[0], "type") != "session" {
				return nil
			}
			cwd := str(records[0], "cwd")
			if !match(cwd) {
				return nil
			}
			id := str(records[0], "id")
			if id == "" {
				name := strings.TrimSuffix(filepath.Base(path), ".jsonl")
				if i := strings.LastIndexByte(name, '_'); i >= 0 {
					id = name[i+1:]
				} else {
					id = name
				}
			}
			title := ""
			for _, rec := range records {
				if str(rec, "type") != "message" {
					continue
				}
				m := mapAt(rec, "message")
				if str(m, "role") == "user" {
					title = shortTitle(contentText(m["content"]), 64)
					break
				}
			}
			if title == "" {
				title = id
			}
			updated := anyTime(records[0]["timestamp"])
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

func piArgs(sessionID, prompt string) []string {
	args := []string{"pi", "--print"}
	if sessionID != "" {
		args = append(args, "--session", sessionID)
	}
	return append(args, prompt)
}

func (Pi) Send(ctx context.Context, repoRoot, sessionID, prompt string) error {
	_, err := runHarness(ctx, repoRoot, piArgs(sessionID, prompt)...)
	return err
}

func (Pi) SendStream(ctx context.Context, repoRoot, sessionID, prompt string) (*Stream, error) {
	return runHarnessStream(ctx, repoRoot, piArgs(sessionID, prompt)...)
}
