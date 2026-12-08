package agent

import "github.com/HuntedRaven7/nitpick/internal/plugin"

// sanitizeTitle keeps a session title read from an agent store from emitting
// terminal control sequences when the UI renders it.
func sanitizeTitle(s string) string { return plugin.SanitizeDisplayText(s) }
