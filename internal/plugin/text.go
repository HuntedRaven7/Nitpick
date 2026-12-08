package plugin

import "strings"

// SanitizeDisplayText removes terminal control characters from untrusted text
// before it reaches the UI. Unicode glyphs, including Nerd Font codepoints,
// are kept.
func SanitizeDisplayText(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f) {
			return -1
		}
		return r
	}, s)
}
