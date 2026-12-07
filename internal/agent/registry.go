package agent

import (
	"context"
)

// All is the supported harness set, in display order.
var All = []Harness{
	Opencode{},
	Claude{},
	Codex{},
	Pi{},
	Copilot{},
	Cline{},
	Continue{},
	Cursor{},
	Gemini{},
	Aider{},
	Amp{},
	Kilo{},
	Roo{},
	Windsurf{},
}

// Detected returns the harnesses whose binary is on PATH.
func Detected() []Harness {
	var out []Harness
	for _, h := range All {
		if h.Detect() {
			out = append(out, h)
		}
	}
	return out
}

// ByID finds a supported harness by its stable ID.
func ByID(id string) (Harness, bool) {
	for _, h := range All {
		if h.ID() == id {
			return h, true
		}
	}
	return nil, false
}

// Send delivers a prompt to a session of this harness.
func Send(ctx context.Context, h Harness, repoRoot, sessionID, prompt string) error {
	return h.Send(ctx, repoRoot, sessionID, prompt)
}
