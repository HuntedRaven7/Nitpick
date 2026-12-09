package agent

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCursorSessionsIn(t *testing.T) {
	base := t.TempDir()
	root := "/Users/quinn/Nitpick"

	writeSession(t, filepath.Join(base, "Users-quinn-Nitpick", "agent-transcripts", "abc-123", "abc-123.jsonl"),
		`{"role":"user","message":{"content":[{"type":"text","text":"<user_query>Fix the parser</user_query>"}]}}`+"\n"+
			`{"role":"assistant","message":{"content":[{"type":"text","text":"done"}]}}`+"\n")
	writeSession(t, filepath.Join(base, "Users-quinn-Nitpick", "agent-transcripts", "def-456.jsonl"),
		`{"role":"user","message":{"content":"<user_query>Add cursor support</user_query>"}}`+"\n")
	writeSession(t, filepath.Join(base, "Users-other-Project", "agent-transcripts", "other-1", "other-1.jsonl"),
		`{"role":"user","message":{"content":"<user_query>Not this repo</user_query>"}}`+"\n")

	sessions, err := cursorSessionsIn(base, root)
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 2 {
		t.Fatalf("got %d sessions: %+v", len(sessions), sessions)
	}
	byID := make(map[string]Session)
	for _, s := range sessions {
		byID[s.ID] = s
		if s.Directory != root {
			t.Errorf("Directory = %q, want %q", s.Directory, root)
		}
		if s.UpdatedAt.IsZero() {
			t.Errorf("session %s has no timestamp", s.ID)
		}
	}
	if got := byID["abc-123"].Title; got != "Fix the parser" {
		t.Errorf("abc-123 title = %q, want %q", got, "Fix the parser")
	}
	if got := byID["def-456"].Title; got != "Add cursor support" {
		t.Errorf("def-456 title = %q, want %q", got, "Add cursor support")
	}
	if _, ok := byID["other-1"]; ok {
		t.Error("session from another repository was included")
	}
}

func TestCursorDetect(t *testing.T) {
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	t.Setenv("HOMEBREW_PREFIX", "")
	t.Setenv("HOME", t.TempDir())

	if (Cursor{}).Detect() {
		t.Fatal("detected cursor-agent before placing a binary on PATH")
	}
	if err := os.WriteFile(filepath.Join(bin, "cursor-agent"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if !(Cursor{}).Detect() {
		t.Fatal("did not detect cursor-agent on PATH")
	}
}

func TestCursorSendNewSessionOmitsResume(t *testing.T) {
	bin := t.TempDir()
	logFile := filepath.Join(bin, "args.log")
	script := "#!/bin/sh\nif [ \"$1\" = \"--help\" ]; then printf '%s\\n' '--prompt-file'; exit 0; fi\nprintf '%s\\n' \"$*\" | sed -E 's@[^ ]*nitpick-prompt-[^ ]*@<prompt-file>@g' >> " + logFile + "\n"
	if err := os.WriteFile(filepath.Join(bin, "cursor-agent"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	if err := (Cursor{}).Send(context.Background(), t.TempDir(), "", "hello"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(logFile)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(data)); got != "--prompt-file <prompt-file> --yolo" {
		t.Errorf("command = %q, want %q", got, "--prompt-file <prompt-file> --yolo")
	}
}

func TestPathInsideCaseAlias(t *testing.T) {
	tests := []struct {
		name, root, candidate string
		want                  bool
	}{
		{"case alias inside", "/repo", "/REPO/tmpdir", true},
		{"shared-prefix sibling", "/repo", "/repo-other/tmpdir", false},
		{"different directory", "/repo", "/tmp/tmpdir", false},
		{"root itself", "/repo", "/repo", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := pathInside(tt.root, tt.candidate); got != tt.want {
				t.Errorf("pathInside(%q, %q) = %v, want %v", tt.root, tt.candidate, got, tt.want)
			}
		})
	}
}

func TestPathInsideUnicodeNormalization(t *testing.T) {
	rootNFD := "/cafe\u0301"
	rootNFC := "/caf\u00e9"
	tests := []struct {
		name, root, candidate string
	}{
		{"nfd root, nfc candidate", rootNFD, rootNFC + "/tmp"},
		{"nfc root, nfd candidate", rootNFC, rootNFD + "/tmp"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if !pathInside(tt.root, tt.candidate) {
				t.Errorf("pathInside(%q, %q) = false, want true", tt.root, tt.candidate)
			}
		})
	}
}
