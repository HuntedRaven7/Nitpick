package agent

import (
	"bufio"
	"context"
	"os"
	"path/filepath"
	"strings"
)

// Aider exposes aider's single per-repository chat history as one session and
// delivers through `aider --message-file`, restoring that history on resume.
type Aider struct{}

// Aider has no session IDs: it keeps one chat per repository.
const aiderSessionID = "aider"

func (Aider) ID() string   { return "aider" }
func (Aider) Name() string { return "aider" }
func (Aider) Icon() string { return icon("aider", baseIconAider) }
func (Aider) Detect() bool { return onPath("aider") }

// aiderChatHistoryFile is the path aider reads and writes. Its default is
// relative to the repository root; the override covers repos configured with
// --chat-history-file and keeps fixtures away from the real home directory.
func aiderChatHistoryFile() string {
	if v := os.Getenv("NITPICK_AIDER_CHAT_HISTORY_FILE"); v != "" {
		return v
	}
	return ".aider.chat.history.md"
}

func (Aider) ListSessions(repoRoot string) ([]Session, error) {
	path := aiderChatHistoryFile()
	if !filepath.IsAbs(path) {
		path = filepath.Join(repoRoot, path)
	}
	info, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	return []Session{{
		ID:        aiderSessionID,
		Title:     sanitizeTitle(aiderChatTitle(path)),
		Directory: repoRoot,
		UpdatedAt: info.ModTime(),
	}}, nil
}

// aiderChatTitle takes the first user turn; aider writes each as a "#### "
// heading in its markdown history.
func aiderChatTitle(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return "aider chat"
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	s.Buffer(make([]byte, 4096), 1024*1024)
	for s.Scan() {
		if after, ok := strings.CutPrefix(strings.TrimSpace(s.Text()), "#### "); ok {
			if title := strings.TrimSpace(after); title != "" {
				return title
			}
		}
	}
	return "aider chat"
}

func aiderArgs(sessionID, promptPath string) []string {
	args := []string{"aider", "--yes-always"}
	if strings.TrimSpace(sessionID) != "" {
		args = append(args, "--restore-chat-history")
	}
	args = append(args, "--chat-history-file", aiderChatHistoryFile(), "--message-file", promptPath)
	return args
}

func (Aider) Send(ctx context.Context, repoRoot, sessionID, prompt string) error {
	path, cleanup, err := writePromptFile(os.TempDir(), prompt)
	if err != nil {
		return err
	}
	defer cleanup()
	_, err = runHarness(ctx, repoRoot, aiderArgs(sessionID, path)...)
	return err
}

func (Aider) SendStream(ctx context.Context, repoRoot, sessionID, prompt string) (*Stream, error) {
	path, cleanup, err := writePromptFile(os.TempDir(), prompt)
	if err != nil {
		return nil, err
	}
	stream, err := runHarnessStream(ctx, repoRoot, aiderArgs(sessionID, path)...)
	if err != nil {
		cleanup()
		return nil, err
	}
	stream.cleanup = cleanup
	return stream, nil
}
