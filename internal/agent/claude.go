package agent

import (
	"context"
	"os"
	"path/filepath"
	"strings"
)

// Claude discovers sessions in ~/.claude/projects and delivers through
// `claude -p --resume`.
type Claude struct{}

func (Claude) ID() string   { return "claude" }
func (Claude) Name() string { return "claude" }
func (Claude) Icon() string { return icon("claude", baseIconClaude) }
func (Claude) Detect() bool { return onPath("claude") }

func claudeProjectsDir() string {
	return envDir("NITPICK_CLAUDE_PROJECTS_DIR", "/.claude/projects")
}

func (Claude) ListSessions(repoRoot string) ([]Session, error) {
	return claudeSessionsIn(claudeProjectsDir(), repoRoot)
}

func claudeSessionsIn(base, repoRoot string) ([]Session, error) {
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
			if len(records) == 0 {
				return nil
			}
			cwd := ""
			summary := ""
			for _, rec := range records {
				if str(rec, "type") == "summary" && summary == "" {
					summary = str(rec, "summary")
				}
				if cwd == "" {
					cwd = str(rec, "cwd")
				}
			}
			if !match(cwd) {
				return nil
			}
			title := summary
			if title == "" {
				for _, rec := range records {
					if str(rec, "type") == "user" {
						title = shortTitle(contentText(mapAt(rec, "message")["content"]), 64)
						break
					}
				}
			}
			if title == "" {
				title = strings.TrimSuffix(filepath.Base(path), ".jsonl")
			}
			updated := fileTime(path)
			for i := len(records) - 1; i >= 0; i-- {
				if t := anyTime(records[i]["timestamp"]); !t.IsZero() {
					updated = t
					break
				}
			}
			sessions = append(sessions, Session{
				ID:        strings.TrimSuffix(filepath.Base(path), ".jsonl"),
				Title:     sanitizeTitle(title),
				Directory: cwd,
				UpdatedAt: updated,
			})
			return nil
		})
	}
	sortSessions(sessions)
	return sessions, nil
}

func claudeArgs(sessionID string) []string {
	mode := os.Getenv("NITPICK_CLAUDE_PERMISSION_MODE")
	if mode == "" {
		mode = "acceptEdits"
	}
	args := []string{"claude", "-p"}
	if sessionID != "" {
		args = append(args, "--resume", sessionID)
	}
	return append(args, "--permission-mode", mode)
}

func (Claude) Send(ctx context.Context, repoRoot, sessionID, prompt string) error {
	_, err := runHarnessWithStdin(ctx, repoRoot, prompt, claudeArgs(sessionID)...)
	return err
}

func (Claude) SendStream(ctx context.Context, repoRoot, sessionID, prompt string) (*Stream, error) {
	return runHarnessWithStdinStream(ctx, repoRoot, prompt, claudeArgs(sessionID)...)
}
