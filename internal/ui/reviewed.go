package ui

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/HuntedRaven7/nitpick/internal/review"
)

// draftPayload is the on-disk shape of a draft as the UI writes it. It embeds
// review.Review verbatim and adds reviewed marks, so old drafts (which have no
// "reviewed" key) still load and review.Load ignores the extra key. Keeping the
// wrapper here means internal/review stays unchanged.
type draftPayload struct {
	review.Review
	Reviewed map[string]bool `json:"reviewed,omitempty"`
}

// loadReviewed reads the reviewed marks from a draft. A missing or malformed
// draft yields an empty set; comments are loaded separately by review.Load.
func loadReviewed(path string) map[string]bool {
	reviewed := make(map[string]bool)
	data, err := os.ReadFile(path)
	if err != nil {
		return reviewed
	}
	var payload struct {
		Reviewed map[string]bool `json:"reviewed"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return reviewed
	}
	for file, marked := range payload.Reviewed {
		if marked {
			reviewed[file] = true
		}
	}
	return reviewed
}

// saveDraft writes comments and reviewed marks to the same draft file. The
// write is atomic so a crash during review cannot truncate an existing draft.
func (m *model) saveDraft() {
	payload := draftPayload{Review: m.review, Reviewed: m.reviewed}
	if err := writeDraft(m.draftPath, payload); err != nil {
		m.status = "could not save draft: " + err.Error()
	}
}

// toggleReviewed marks or unmarks the current file. Reviewed state is separate
// from comment resolution: it records progress, not an agent action.
func (m *model) toggleReviewed() {
	f, ok := m.currentFile()
	if !ok {
		m.status = "no file to mark"
		return
	}
	if m.reviewed == nil {
		m.reviewed = make(map[string]bool)
	}
	if m.reviewed[f.Path] {
		delete(m.reviewed, f.Path)
		m.status = "unmarked " + f.Path
	} else {
		m.reviewed[f.Path] = true
		m.status = "reviewed " + f.Path
	}
	m.saveDraft()
}

func writeDraft(path string, payload draftPayload) error {
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".review-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0o644); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}
