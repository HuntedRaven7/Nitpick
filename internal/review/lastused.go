package review

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

// LastUsed is the session chosen in a previous run. It is local state, not a
// config setting: only the reviewer who ran Nitpick sees their own choice.
type LastUsed struct {
	AgentID   string `json:"agent_id"`
	SessionID string `json:"session_id"`
}

// LastUsedPath returns the per-repository state file. It lives under .nitpick,
// which the repository ignores, so remembering a session never dirties the diff.
func LastUsedPath(root string) string {
	return filepath.Join(root, ".nitpick", "last-used.json")
}

// LoadLastUsed reads the previous choice. A missing or empty file is not an
// error; the zero value means there is nothing to preselect.
func LoadLastUsed(root string) (LastUsed, error) {
	data, err := os.ReadFile(LastUsedPath(root))
	if errors.Is(err, os.ErrNotExist) {
		return LastUsed{}, nil
	}
	if err != nil {
		return LastUsed{}, err
	}
	var last LastUsed
	if err := json.Unmarshal(data, &last); err != nil {
		return LastUsed{}, err
	}
	return last, nil
}

// SaveLastUsed stores the chosen session for the next run.
func SaveLastUsed(root, agentID, sessionID string) error {
	dir := filepath.Dir(LastUsedPath(root))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(LastUsed{AgentID: agentID, SessionID: sessionID})
	if err != nil {
		return err
	}
	return writeFileAtomic(LastUsedPath(root), append(data, '\n'), 0o600)
}
