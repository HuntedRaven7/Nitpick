package agent

import (
	"os"
	"strings"
)

// Nerd Font v3 glyphs (Font Awesome set, present in essentially every Nerd
// Font). Override any one with NITPICK_ICON_OPENCODE etc. if your font differs.
const (
	baseIconOpencode = "\uf489" // nf-fa-terminal
	baseIconClaude   = "\uf005" // nf-fa-star
	baseIconCodex    = "\uf121" // nf-fa-code
	baseIconPi       = "\uf1ec" // nf-fa-calculator
	baseIconCopilot  = "\uf09b" // nf-fa-github
	baseIconCline    = "\uf135" // nf-fa-rocket
	baseIconContinue = "\uf0c3" // nf-fa-puzzle-piece
	baseIconCursor   = "\uf245" // nf-fa-mouse-pointer
	baseIconGemini   = "\uf185" // nf-fa-sun
	baseIconAider    = "\uf075" // nf-fa-comment
	baseIconAmp      = "\uf0e7" // nf-fa-bolt
	baseIconKilo     = "\uf496" // nf-fa-balance-scale
	baseIconRoo      = "\uf0ac" // nf-fa-globe
	baseIconWindsurf = "\uf072" // nf-fa-paper-plane
)

// Plain ASCII badges for terminals without a patched font. Config selects
// them with icons = "ascii", which Apply exports as NITPICK_ICONS=ascii.
const iconSetEnv = "NITPICK_ICONS"

var asciiBadges = map[string]string{
	"opencode": "[OP]",
	"claude":   "[CL]",
	"codex":    "[CX]",
	"pi":       "[PI]",
	"copilot":  "[CP]",
	"cline":    "[CN]",
	"continue": "[CT]",
	"cursor":   "[CU]",
	"gemini":   "[GE]",
	"aider":    "[AI]",
	"amp":      "[AM]",
	"kilo":     "[KI]",
	"roo":      "[RO]",
	"windsurf": "[WS]",
}

func asciiIcon(id string) string {
	if badge, ok := asciiBadges[id]; ok {
		return badge
	}
	return "[PL]"
}

func icon(id, fallback string) string {
	if v := os.Getenv("NITPICK_ICON_" + strings.ToUpper(id)); v != "" {
		return v
	}
	if os.Getenv(iconSetEnv) == "ascii" {
		return asciiIcon(id)
	}
	return fallback
}
