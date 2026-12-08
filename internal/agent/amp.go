package agent

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// Amp discovers local Amp thread files and delivers prompts through Amp's
// execute mode. Amp also keeps threads on ampcode.com; only threads with a
// local JSON copy can be listed here.
type Amp struct{}

func (Amp) ID() string   { return "amp" }
func (Amp) Name() string { return "Amp" }
func (Amp) Icon() string { return icon("amp", baseIconAmp) }
func (Amp) Detect() bool { return onPath("amp") }

// ampSession is the slice of Amp's thread JSON that Nitpick needs. Amp
// records the project as a file:// URI in the first tree of env.initial.
type ampSession struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Created any    `json:"created"`
	Env     struct {
		Initial struct {
			Trees []struct {
				URI string `json:"uri"`
			} `json:"trees"`
		} `json:"initial"`
	} `json:"env"`
}

func ampSessionsDir() string {
	return envDir("NITPICK_AMP_SESSION_DIR", "/.local/share/amp/threads")
}

func (Amp) ListSessions(repoRoot string) ([]Session, error) {
	return ampSessionsIn(ampSessionsDir(), repoRoot)
}

func ampSessionsIn(base, repoRoot string) ([]Session, error) {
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
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		path := filepath.Join(base, entry.Name())
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		var raw ampSession
		if json.Unmarshal(data, &raw) != nil || raw.ID == "" {
			continue
		}
		var dir string
		if len(raw.Env.Initial.Trees) > 0 {
			dir = strings.TrimPrefix(raw.Env.Initial.Trees[0].URI, "file://")
		}
		if !match(dir) {
			continue
		}
		title := raw.Title
		if title == "" {
			title = "Amp thread " + raw.ID
		}
		updated := anyTime(raw.Created)
		if updated.IsZero() {
			updated = fileTime(path)
		}
		sessions = append(sessions, Session{
			ID:        raw.ID,
			Title:     sanitizeTitle(title),
			Directory: dir,
			UpdatedAt: updated,
		})
	}
	sortSessions(sessions)
	return sessions, nil
}

// ampArgs resumes a thread with `amp threads continue <id> -x`, the form Amp
// documents for headless follow-ups. A new session leaves out the subcommand.
func ampArgs(sessionID string) []string {
	args := []string{"amp"}
	if sessionID != "" {
		args = append(args, "threads", "continue", sessionID)
	}
	return append(args, "-x")
}

func (Amp) Send(ctx context.Context, repoRoot, sessionID, prompt string) error {
	_, err := runHarnessWithStdin(ctx, repoRoot, prompt, ampArgs(sessionID)...)
	return err
}

func (Amp) SendStream(ctx context.Context, repoRoot, sessionID, prompt string) (*Stream, error) {
	return runHarnessWithStdinStream(ctx, repoRoot, prompt, ampArgs(sessionID)...)
}
