package review

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Draft describes a saved review draft. An empty Name is the default draft.
type Draft struct {
	Name string
	Path string
}

// DefaultDraftPath returns the path of the long-standing default draft. Its
// location is unchanged so existing reviews keep loading.
func DefaultDraftPath(root string) string {
	return filepath.Join(root, ".nitpick", "review.json")
}

// DraftPath returns the path for a named draft. An empty or blank name selects
// the default draft. Named drafts live under .nitpick/drafts/, which is already
// ignored by the repository's .gitignore.
func DraftPath(root, name string) (string, error) {
	if strings.TrimSpace(name) == "" {
		return DefaultDraftPath(root), nil
	}
	slug := draftSlug(name)
	if slug == "" {
		return "", fmt.Errorf("invalid draft name %q: use letters, digits, - or _", name)
	}
	return filepath.Join(root, ".nitpick", "drafts", slug+".json"), nil
}

// IsNamedDraftPath reports whether path is a named draft under root.
func IsNamedDraftPath(path, root string) bool {
	rel, err := filepath.Rel(filepath.Join(root, ".nitpick", "drafts"), path)
	if err != nil || rel == "." || filepath.IsAbs(rel) {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// Drafts lists the default draft and every named draft under root. The default
// draft is first even when its file is missing, so it can always be reopened.
func Drafts(root string) ([]Draft, error) {
	out := []Draft{{Path: DefaultDraftPath(root)}}
	dir := filepath.Join(root, ".nitpick", "drafts")
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return out, nil
		}
		return nil, err
	}
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		name := strings.TrimSuffix(entry.Name(), ".json")
		out = append(out, Draft{Name: name, Path: filepath.Join(dir, entry.Name())})
	}
	return out, nil
}

// draftSlug reduces a user-supplied name to a safe, single path component.
func draftSlug(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteByte('-')
		}
	}
	slug := strings.Trim(b.String(), "-_")
	if len(slug) > 64 {
		slug = strings.Trim(slug[:64], "-_")
	}
	return slug
}
