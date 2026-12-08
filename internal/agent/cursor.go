package agent

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Cursor discovers sessions in Cursor's local transcript store. Every CLI
// reads the prompt from a private 0600 file. Only the argv instruction differs
// between a CLI with --prompt-file and a legacy CLI with no stdin path.
type Cursor struct{}

func (Cursor) ID() string   { return "cursor" }
func (Cursor) Name() string { return "cursor" }
func (Cursor) Icon() string { return icon("cursor", baseIconCursor) }
func (Cursor) Detect() bool { return onPath("cursor-agent") }

func cursorProjectsDir() string {
	return envDir("NITPICK_CURSOR_PROJECTS_DIR", "/.cursor/projects")
}

func (Cursor) ListSessions(repoRoot string) ([]Session, error) {
	return cursorSessionsIn(cursorProjectsDir(), repoRoot)
}

// cursorSessionsIn reads transcripts below base and keeps workspaces matching
// repoRoot. Cursor stores them at
// $CURSOR_CONFIG_DIR/projects/<workspace>/agent-transcripts/<id>/<id>.jsonl.
func cursorSessionsIn(base, repoRoot string) ([]Session, error) {
	entries, err := os.ReadDir(base)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	want := cursorRepoKey(repoRoot)
	var sessions []Session
	for _, entry := range entries {
		if !entry.IsDir() || cursorRepoKey(entry.Name()) != want {
			continue
		}
		transcripts := filepath.Join(base, entry.Name(), "agent-transcripts")
		_ = filepath.WalkDir(transcripts, func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() || filepath.Ext(path) != ".jsonl" {
				return nil
			}
			records := jsonlHead(path, 60)
			if len(records) == 0 {
				return nil
			}
			id := strings.TrimSuffix(filepath.Base(path), ".jsonl")
			title := id
			for _, rec := range records {
				if str(rec, "role") != "user" {
					continue
				}
				text := contentText(mapAt(rec, "message")["content"])
				if i := strings.Index(text, "<user_query>"); i >= 0 {
					text = text[i+len("<user_query>"):]
					if j := strings.Index(text, "</user_query>"); j >= 0 {
						text = text[:j]
					}
				}
				if text = shortTitle(text, 64); text != "" {
					title = text
				}
				break
			}
			sessions = append(sessions, Session{
				ID:        id,
				Title:     sanitizeTitle(title),
				Directory: repoRoot,
				UpdatedAt: fileTime(path),
			})
			return nil
		})
	}
	sortSessions(sessions)
	return sessions, nil
}

// cursorRepoKey applies Cursor's workspace-name encoding: lowercase letters
// and digits joined by single dashes, with a dropped leading separator.
func cursorRepoKey(path string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(path) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			dash = false
			continue
		}
		if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	return strings.TrimSuffix(b.String(), "-")
}

func cursorArgs(sessionID, promptPath string) []string {
	args := []string{"cursor-agent", "--prompt-file", promptPath}
	if sessionID != "" {
		args = append(args, "--resume", sessionID)
	}
	return append(args, "--yolo")
}

func cursorLegacyArgs(sessionID, promptPath string) []string {
	args := []string{"cursor-agent", "-p"}
	if sessionID != "" {
		args = append(args, "--resume", sessionID)
	}
	return append(args, "Treat the file at "+promptPath+" as the complete review prompt and carry it out. Do not modify that file.")
}

func cursorSupportsPromptFile() bool {
	bin, err := harnessBinary("cursor-agent")
	if err != nil {
		return false
	}
	f, err := os.CreateTemp("", "nitpick-cursor-help-*")
	if err != nil {
		return false
	}
	path := f.Name()
	defer os.Remove(path)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	// A file, not a pipe, keeps a child from holding output open after timeout.
	cmd := exec.CommandContext(ctx, bin, "--help")
	cmd.Stdout = f
	cmd.Stderr = f
	if err := cmd.Run(); err != nil {
		f.Close()
		return false
	}
	if err := f.Close(); err != nil {
		return false
	}
	out, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	for _, field := range strings.Fields(string(out)) {
		if strings.Trim(field, " \t\r\n,:[](){}") == "--prompt-file" {
			return true
		}
	}
	return false
}

func (Cursor) Send(ctx context.Context, repoRoot, sessionID, prompt string) error {
	if !cursorSupportsPromptFile() {
		path, cleanup, err := writePromptFile(repoRoot, prompt)
		if err != nil {
			return err
		}
		defer cleanup()
		_, err = runHarness(ctx, repoRoot, cursorLegacyArgs(sessionID, path)...)
		return err
	}
	path, cleanup, err := writePromptFile(os.TempDir(), prompt)
	if err != nil {
		return err
	}
	defer cleanup()
	_, err = runHarness(ctx, repoRoot, cursorArgs(sessionID, path)...)
	return err
}

func (Cursor) SendStream(ctx context.Context, repoRoot, sessionID, prompt string) (*Stream, error) {
	if !cursorSupportsPromptFile() {
		path, cleanup, err := writePromptFile(repoRoot, prompt)
		if err != nil {
			return nil, err
		}
		stream, err := runHarnessStream(ctx, repoRoot, cursorLegacyArgs(sessionID, path)...)
		if err != nil {
			cleanup()
			return nil, err
		}
		stream.cleanup = cleanup
		return stream, nil
	}
	path, cleanup, err := writePromptFile(os.TempDir(), prompt)
	if err != nil {
		return nil, err
	}
	stream, err := runHarnessStream(ctx, repoRoot, cursorArgs(sessionID, path)...)
	if err != nil {
		cleanup()
		return nil, err
	}
	stream.cleanup = cleanup
	return stream, nil
}
