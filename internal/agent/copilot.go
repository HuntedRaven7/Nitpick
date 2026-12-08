package agent

import (
	"bufio"
	"context"
	"os"
	"path/filepath"
	"strings"
)

// Copilot discovers sessions in ~/.copilot/session-state and delivers through
// `copilot -p --resume=SESSION-ID`.
type Copilot struct{}

func (Copilot) ID() string   { return "copilot" }
func (Copilot) Name() string { return "copilot" }
func (Copilot) Icon() string { return icon("copilot", baseIconCopilot) }
func (Copilot) Detect() bool { return onPath("copilot") }

// COPILOT_HOME moves the session state directory.
func copilotSessionsDir() string {
	if v := os.Getenv("NITPICK_COPILOT_SESSIONS_DIR"); v != "" {
		return v
	}
	if v := os.Getenv("COPILOT_HOME"); v != "" {
		return filepath.Join(v, "session-state")
	}
	return envDir("NITPICK_COPILOT_SESSIONS_DIR", "/.copilot/session-state")
}

func (Copilot) ListSessions(repoRoot string) ([]Session, error) {
	return copilotSessionsIn(copilotSessionsDir(), repoRoot)
}

// copilotSessionsIn reads one directory per session. workspace.yaml holds flat
// key/value metadata (including cwd); events.jsonl holds the event stream.
func copilotSessionsIn(base, repoRoot string) ([]Session, error) {
	entries, err := os.ReadDir(base)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var sessions []Session
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		dir := filepath.Join(base, entry.Name())
		meta := copilotWorkspace(filepath.Join(dir, "workspace.yaml"))
		cwd := meta["cwd"]
		if cwd == "" || !sameRepo(cwd, repoRoot) {
			continue
		}
		events := filepath.Join(dir, "events.jsonl")
		records := jsonlHead(events, 60)
		title := meta["name"]
		if title == "" {
			for _, rec := range records {
				if str(rec, "type") == "user/message" {
					title = shortTitle(contentText(mapAt(rec, "data")["content"]), 60)
					break
				}
			}
		}
		if title == "" {
			title = entry.Name()
		}
		updated := fileTime(events)
		for i := len(records) - 1; i >= 0; i-- {
			if t := anyTime(records[i]["timestamp"]); !t.IsZero() {
				updated = t
				break
			}
		}
		sessions = append(sessions, Session{
			ID:        entry.Name(),
			Title:     sanitizeTitle(title),
			Directory: cwd,
			UpdatedAt: updated,
		})
	}
	sortSessions(sessions)
	return sessions, nil
}

// copilotWorkspace reads the flat `key: value` lines of workspace.yaml.
func copilotWorkspace(path string) map[string]string {
	meta := make(map[string]string)
	f, err := os.Open(path)
	if err != nil {
		return meta
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	for s.Scan() {
		line := strings.TrimSpace(s.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		if value = strings.Trim(strings.TrimSpace(value), `"'`); value != "" {
			meta[strings.TrimSpace(key)] = value
		}
	}
	return meta
}

func copilotArgs(sessionID, prompt string) []string {
	args := []string{"copilot", "-p", prompt}
	if sessionID != "" {
		args = append(args, "--resume="+sessionID)
	}
	return args
}

func (Copilot) Send(ctx context.Context, repoRoot, sessionID, prompt string) error {
	_, err := runHarness(ctx, repoRoot, copilotArgs(sessionID, prompt)...)
	return err
}

func (Copilot) SendStream(ctx context.Context, repoRoot, sessionID, prompt string) (*Stream, error) {
	return runHarnessStream(ctx, repoRoot, copilotArgs(sessionID, prompt)...)
}
