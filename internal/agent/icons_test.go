package agent

import (
	"strings"
	"testing"

	"github.com/HuntedRaven7/nitpick/internal/plugin"
)

func TestDefaultIconSetIsNerdFont(t *testing.T) {
	t.Setenv(iconSetEnv, "")
	if got := (Claude{}).Icon(); got != baseIconClaude {
		t.Errorf("default icon = %q, want %q", got, baseIconClaude)
	}
}

func TestAsciiIconsForAllHarnesses(t *testing.T) {
	t.Setenv(iconSetEnv, "ascii")
	for _, h := range All {
		got := h.Icon()
		if !strings.HasPrefix(got, "[") || !strings.HasSuffix(got, "]") || !strings.ContainsAny(got, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") {
			t.Errorf("%s ascii icon = %q, want a badge", h.ID(), got)
		}
		for _, r := range got[1 : len(got)-1] {
			if r < 'A' || r > 'Z' {
				t.Errorf("%s ascii icon = %q, want uppercase ASCII", h.ID(), got)
			}
		}
	}
}

func TestAsciiIconIgnoresPluginGlyph(t *testing.T) {
	t.Setenv(iconSetEnv, "ascii")
	h := pluginHarness{Plugin: plugin.Plugin{Manifest: plugin.Manifest{ID: "custom", Icon: "\uf1e6"}}}
	if got := h.Icon(); got != "[PL]" {
		t.Errorf("plugin ascii icon = %q, want [PL]", got)
	}
}

func TestPerAgentIconOverrideWinsOverAscii(t *testing.T) {
	t.Setenv(iconSetEnv, "ascii")
	t.Setenv("NITPICK_ICON_CLAUDE", "<C>")
	if got := (Claude{}).Icon(); got != "<C>" {
		t.Errorf("overridden icon = %q, want <C>", got)
	}
}
