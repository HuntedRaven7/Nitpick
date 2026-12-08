package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeConfig(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadCommentTypes(t *testing.T) {
	cfg, err := Load(writeConfig(t, `
[[comment_types]]
id = "blocking"
label = "Blocking"
color = "9"

[[comment_types]]
id = "nit"
label = "Nit"
`))
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.CommentTypes) != 2 {
		t.Fatalf("comment types = %+v", cfg.CommentTypes)
	}
	if cfg.CommentTypes[0].ID != "blocking" || cfg.CommentTypes[0].Label != "Blocking" || cfg.CommentTypes[0].Color != "9" {
		t.Fatalf("first type = %+v", cfg.CommentTypes[0])
	}
	if cfg.CommentTypes[1].Color != "" {
		t.Fatalf("second type color = %q", cfg.CommentTypes[1].Color)
	}
}

func TestLoadRejectsInvalidCommentTypes(t *testing.T) {
	for name, body := range map[string]string{
		"missing id": `[[comment_types]]
label = "No id"
`,
		"missing label": `[[comment_types]]
id = "no-label"
`,
		"duplicate id": `[[comment_types]]
id = "same"
label = "One"

[[comment_types]]
id = "same"
label = "Two"
`,
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := Load(writeConfig(t, body)); err == nil || !strings.Contains(err.Error(), "comment_types") {
				t.Fatalf("Load error = %v, want comment_types validation", err)
			}
		})
	}
}
