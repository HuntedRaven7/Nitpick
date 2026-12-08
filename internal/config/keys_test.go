package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResolveKeyMapKeepsUnsetDefaults(t *testing.T) {
	keys, err := ResolveKeyMap(map[string]string{ActionSend: "x"})
	if err != nil {
		t.Fatal(err)
	}
	if keys.Key(ActionSend) != "x" {
		t.Fatalf("send = %q, want x", keys.Key(ActionSend))
	}
	if keys.Key(ActionAddComment) != "c" || keys.Key(ActionDrafts) != "shift+d" {
		t.Fatalf("unset actions changed: comment = %q, drafts = %q", keys.Key(ActionAddComment), keys.Key(ActionDrafts))
	}
	if len(keys) != len(keySpecs) {
		t.Fatalf("got %d actions, want %d", len(keys), len(keySpecs))
	}
}

func TestNewerDefaultKeys(t *testing.T) {
	keys := DefaultKeyMap()
	for _, tc := range []struct{ action, key, display string }{
		{ActionEditor, "shift+e", "E"},
		{ActionExport, "shift+x", "X"},
		{ActionClipboard, "shift+c", "C"},
		{ActionSideBySide, "shift+s", "S"},
		{ActionWatch, "t", "t"},
	} {
		if got := keys.Key(tc.action); got != tc.key {
			t.Errorf("%s key = %q, want %q", tc.action, got, tc.key)
		}
		if got := keys.Display(tc.action); got != tc.display {
			t.Errorf("%s display = %q, want %q", tc.action, got, tc.display)
		}
	}
}

func TestResolveKeyMapAcceptsEquivalentShiftNotation(t *testing.T) {
	keys, err := ResolveKeyMap(map[string]string{ActionCommentDown: "J"})
	if err != nil {
		t.Fatal(err)
	}
	if keys.Key(ActionCommentDown) != "shift+j" || keys.Display(ActionCommentDown) != "J" {
		t.Fatalf("comment_down = %q, display = %q", keys.Key(ActionCommentDown), keys.Display(ActionCommentDown))
	}
}

func TestResolveKeyMapReportsConflicts(t *testing.T) {
	for _, tc := range []struct {
		name      string
		overrides map[string]string
		want      []string
	}{
		{"two overrides", map[string]string{ActionSend: "x", ActionDrafts: "x"}, []string{"send", "drafts"}},
		{"override of a default", map[string]string{ActionSend: "c"}, []string{"add_comment", "send"}},
		{"hardcoded alias", map[string]string{ActionSend: "down"}, []string{"move_down", "send"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ResolveKeyMap(tc.overrides)
			if err == nil {
				t.Fatal("conflict was not reported")
			}
			for _, part := range tc.want {
				if !strings.Contains(err.Error(), part) {
					t.Fatalf("error %q does not name %q", err, part)
				}
			}
		})
	}
}

func TestResolveKeyMapRejectsBadValues(t *testing.T) {
	for _, tc := range []struct {
		name      string
		overrides map[string]string
		want      string
	}{
		{"unknown action", map[string]string{"sned": "x"}, "not a known action"},
		{"empty key", map[string]string{ActionSend: "  "}, "needs a key"},
		{"reserved key", map[string]string{ActionSend: "enter"}, "reserved"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ResolveKeyMap(tc.overrides)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestLoadRejectsDuplicateKeyEntries(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	data := "[keys]\nsend = \"x\"\nsend = \"y\"\n"
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("duplicate key entries were silently accepted")
	}
}

func TestLoadValidatesKeys(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	data := "[keys]\nsend = \"c\"\n"
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil || !strings.Contains(err.Error(), "add_comment") {
		t.Fatalf("Load error = %v, want conflict with add_comment", err)
	}

	data = "[keys]\nsend = \"x\"\n"
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	keys, err := ResolveKeyMap(c.Keys)
	if err != nil {
		t.Fatal(err)
	}
	if keys.Key(ActionSend) != "x" || keys.Key(ActionQuit) != "q" {
		t.Fatalf("send = %q, quit = %q", keys.Key(ActionSend), keys.Key(ActionQuit))
	}
}
