package agent

// Diagnostic is the offline state of one harness, used by `nitpick doctor`.
// Inspect never runs an agent binary; it only resolves paths.
type Diagnostic struct {
	ID         string
	Name       string
	Detected   bool
	Binary     string
	SessionDir string
}

// Inspect returns the Homebrew bin directories and the state of every
// compiled-in harness. An empty SessionDir means the harness discovers
// sessions through its own command rather than a local directory.
func Inspect() ([]string, []Diagnostic) {
	brew := brewBinDirs()
	out := make([]Diagnostic, 0, len(All))
	for _, h := range All {
		d := Diagnostic{
			ID:         h.ID(),
			Name:       h.Name(),
			Detected:   h.Detect(),
			SessionDir: sessionDirForID(h.ID()),
		}
		if bin := binaryForID(h.ID()); bin != "" {
			d.Binary = resolveBinary(bin)
		}
		out = append(out, d)
	}
	return brew, out
}

func binaryForID(id string) string {
	switch id {
	case "continue":
		return "cn"
	case "cursor":
		return "cursor-agent"
	case "windsurf":
		return windsurfCommand()
	default:
		return id
	}
}

func sessionDirForID(id string) string {
	switch id {
	case "amp":
		return ampSessionsDir()
	case "claude":
		return claudeProjectsDir()
	case "codex":
		return codexSessionsDir()
	case "continue":
		return continueSessionsDir()
	case "copilot":
		return copilotSessionsDir()
	case "cursor":
		return cursorProjectsDir()
	case "gemini":
		return geminiSessionsDir()
	case "pi":
		return piSessionsDir()
	case "roo":
		return rooSessionsDir()
	case "windsurf":
		return windsurfSessionsDir()
	default:
		return ""
	}
}
