package agent

import (
	"context"
	"os"
	"strings"
)

// Windsurf lists local Cascade conversations and delivers prompts through the
// Windsurf CLI's print mode. Windsurf and Devin Desktop share a CLI: older
// installs expose `windsurf`, newer ones expose `devin`, each with -p/--print
// and -r/--resume.
type Windsurf struct{}

func (Windsurf) ID() string   { return "windsurf" }
func (Windsurf) Name() string { return "Windsurf" }
func (Windsurf) Icon() string { return icon("windsurf", baseIconWindsurf) }
func (Windsurf) Detect() bool { return windsurfCommand() != "" }

// windsurfCommand picks the installed CLI name. resolveBinary checks PATH and
// Homebrew prefixes, so a binary found in either location is usable.
func windsurfCommand() string {
	for _, name := range []string{"windsurf", "devin"} {
		if resolveBinary(name) != "" {
			return name
		}
	}
	return ""
}

func windsurfSessionsDir() string {
	return envDir("NITPICK_WINDSURF_SESSION_DIR", "/.codeium/windsurf/cascade")
}

func (Windsurf) ListSessions(repoRoot string) ([]Session, error) {
	return windsurfSessionsIn(windsurfSessionsDir(), repoRoot)
}

// windsurfSessionsIn reads the Cascade trajectory files. Their contents are
// encrypted protobuf with no readable workspace path, so every local Cascade
// conversation is attributed to the repository being reviewed; the file name
// is the conversation ID and the file time stands in for its update time.
func windsurfSessionsIn(base, repoRoot string) ([]Session, error) {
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
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".pb") {
			continue
		}
		dir := repoRoot
		if !match(dir) {
			continue
		}
		id := strings.TrimSuffix(entry.Name(), ".pb")
		info, err := entry.Info()
		if err != nil {
			continue
		}
		sessions = append(sessions, Session{
			ID:        id,
			Title:     sanitizeTitle("Cascade session " + id),
			Directory: dir,
			UpdatedAt: info.ModTime(),
		})
	}
	sortSessions(sessions)
	return sessions, nil
}

func windsurfArgs(sessionID, promptPath string) []string {
	bin := windsurfCommand()
	if bin == "" {
		bin = "windsurf"
	}
	args := []string{bin, "--print"}
	if sessionID != "" {
		args = append(args, "--resume", sessionID)
	}
	return append(args, "--prompt-file", promptPath)
}

func (Windsurf) Send(ctx context.Context, repoRoot, sessionID, prompt string) error {
	path, cleanup, err := writePromptFile(os.TempDir(), prompt)
	if err != nil {
		return err
	}
	defer cleanup()
	_, err = runHarness(ctx, repoRoot, windsurfArgs(sessionID, path)...)
	return err
}

func (Windsurf) SendStream(ctx context.Context, repoRoot, sessionID, prompt string) (*Stream, error) {
	path, cleanup, err := writePromptFile(os.TempDir(), prompt)
	if err != nil {
		return nil, err
	}
	stream, err := runHarnessStream(ctx, repoRoot, windsurfArgs(sessionID, path)...)
	if err != nil {
		cleanup()
		return nil, err
	}
	stream.cleanup = cleanup
	return stream, nil
}
