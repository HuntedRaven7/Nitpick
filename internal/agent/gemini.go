package agent

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
)

// Gemini discovers sessions in ~/.gemini/tmp/<project>/chats and delivers
// through headless `gemini -p --resume`.
type Gemini struct{}

func (Gemini) ID() string   { return "gemini" }
func (Gemini) Name() string { return "gemini" }
func (Gemini) Icon() string { return icon("gemini", baseIconGemini) }
func (Gemini) Detect() bool { return onPath("gemini") }

func geminiSessionsDir() string {
	if v := os.Getenv("NITPICK_GEMINI_SESSIONS_DIR"); v != "" {
		return v
	}
	if home := os.Getenv("GEMINI_CLI_HOME"); home != "" {
		return filepath.Join(home, "tmp")
	}
	return envDir("NITPICK_GEMINI_SESSIONS_DIR", "/.gemini/tmp")
}

// Gemini stores projectHash as sha256 of the project root, which identifies
// the owning repository whether the chats directory is named by hash or slug.
func geminiProjectHash(repoRoot string) string {
	sum := sha256.Sum256([]byte(repoRoot))
	return hex.EncodeToString(sum[:])
}

func (Gemini) ListSessions(repoRoot string) ([]Session, error) {
	return geminiSessionsIn(geminiSessionsDir(), repoRoot)
}

func geminiSessionsIn(base, repoRoot string) ([]Session, error) {
	entries, err := os.ReadDir(base)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	want := geminiProjectHash(repoRoot)
	var sessions []Session
	for _, project := range entries {
		if !project.IsDir() {
			continue
		}
		chats := filepath.Join(base, project.Name(), "chats")
		files, err := os.ReadDir(chats)
		if err != nil {
			continue
		}
		for _, file := range files {
			if file.IsDir() {
				continue
			}
			ext := filepath.Ext(file.Name())
			if ext != ".json" && ext != ".jsonl" {
				continue
			}
			path := filepath.Join(chats, file.Name())
			records := geminiRecords(path)
			if len(records) == 0 {
				continue
			}
			meta := records[0]
			hash := geminiString(meta, "projectHash")
			if hash == "" {
				hash = project.Name()
			}
			if hash != want {
				continue
			}
			id := geminiString(meta, "sessionId")
			title := geminiString(meta, "summary")
			updated := anyTime(meta["lastUpdated"])
			if updated.IsZero() {
				updated = anyTime(meta["startTime"])
			}
			for _, rec := range records[1:] {
				set := mapAt(rec, "$set")
				if set == nil {
					continue
				}
				if v := geminiString(set, "sessionId"); v != "" {
					id = v
				}
				if v := geminiString(set, "summary"); v != "" {
					title = v
				}
				if v := anyTime(set["lastUpdated"]); !v.IsZero() {
					updated = v
				}
			}
			if id == "" || geminiString(meta, "kind") == "subagent" {
				continue
			}
			if title == "" {
				title = shortTitle(geminiFirstUserText(records), 64)
			}
			if updated.IsZero() {
				updated = fileTime(path)
			}
			sessions = append(sessions, Session{ID: id, Title: sanitizeTitle(title), Directory: repoRoot, UpdatedAt: updated})
		}
	}
	sortSessions(sessions)
	return sessions, nil
}

// geminiRecords reads a modern JSONL session, or a legacy JSON session with
// its messages promoted into records for the same title lookup.
func geminiRecords(path string) []map[string]any {
	if filepath.Ext(path) == ".jsonl" {
		return jsonlHead(path, 60)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var top map[string]any
	if json.Unmarshal(data, &top) != nil || top == nil {
		return nil
	}
	records := []map[string]any{top}
	if messages, ok := top["messages"].([]any); ok {
		for _, m := range messages {
			if rec, ok := m.(map[string]any); ok {
				records = append(records, rec)
			}
		}
	}
	return records
}

func geminiString(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	s, _ := m[key].(string)
	return s
}

func geminiFirstUserText(records []map[string]any) string {
	for _, rec := range records {
		if geminiString(rec, "type") != "user" && geminiString(rec, "role") != "user" {
			continue
		}
		if text := contentText(rec["content"]); text != "" {
			return text
		}
		if text := contentText(mapAt(rec, "message")["content"]); text != "" {
			return text
		}
	}
	return ""
}

func geminiArgs(sessionID, prompt string) []string {
	mode := os.Getenv("NITPICK_GEMINI_APPROVAL_MODE")
	if mode == "" {
		mode = "auto_edit"
	}
	args := []string{"gemini", "-p", "--approval-mode", mode}
	if sessionID != "" {
		args = append(args, "--resume", sessionID)
	}
	args = append(args, prompt)
	return args
}

func (Gemini) Send(ctx context.Context, repoRoot, sessionID, prompt string) error {
	_, err := runHarness(ctx, repoRoot, geminiArgs(sessionID, prompt)...)
	return err
}

func (Gemini) SendStream(ctx context.Context, repoRoot, sessionID, prompt string) (*Stream, error) {
	return runHarnessStream(ctx, repoRoot, geminiArgs(sessionID, prompt)...)
}
