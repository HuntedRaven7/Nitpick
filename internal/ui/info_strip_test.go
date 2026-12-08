package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/HuntedRaven7/nitpick/internal/config"
	"github.com/HuntedRaven7/nitpick/internal/diffx"
	"github.com/HuntedRaven7/nitpick/internal/gitx"
	"github.com/HuntedRaven7/nitpick/internal/review"
)

func infoStripModel(t *testing.T) *model {
	t.Helper()
	m := New(t.TempDir(), "", review.Review{}, false, gitx.WorkingTree, "")
	m = send(m, tea.WindowSizeMsg{Width: 120, Height: 40})
	m = send(m, diffLoadedMsg{diff: diffx.Parse(searchDiff)})
	return m
}

func TestInfoStripTogglesAndSharesFooterHints(t *testing.T) {
	m := infoStripModel(t)
	if m.infoStrip {
		t.Fatal("info strip should start off")
	}
	m = press(m, 'I')
	if !m.infoStrip {
		t.Fatal("I did not turn the info strip on")
	}

	strip := ansi.Strip(m.infoStripView())
	hints := ansi.Strip(m.footerHints())
	for _, hint := range strings.Split(hints, " · ") {
		hint = strings.TrimSpace(hint)
		if hint == "" {
			continue
		}
		if !strings.Contains(strip, hint) {
			t.Errorf("info strip missing footer hint %q: %q", hint, strip)
		}
	}
	help := ansi.Strip(m.helpOverlay())
	if !strings.Contains(help, strings.TrimSpace(strings.Split(hints, " · ")[1])) {
		t.Errorf("help overlay no longer shares footer hints")
	}
	if rendered := ansi.Strip(m.render()); !strings.Contains(rendered, "next unresolved") {
		t.Errorf("info strip not rendered while reviewing: %q", rendered)
	}

	m = press(m, 'I')
	if m.infoStrip {
		t.Fatal("I did not turn the info strip off")
	}
}

func TestInfoStripFollowsResolvedKeyMap(t *testing.T) {
	m := infoStripModel(t)
	keys := config.DefaultKeyMap()
	keys[config.ActionToggleReviewed] = "M"
	keys[config.ActionInfoStrip] = "H"
	m.keys = keys
	m = press(m, 'H')
	if !m.infoStrip {
		t.Fatal("remapped info-strip key did not toggle")
	}
	for _, want := range []string{"M reviewed", "H info"} {
		if strip := ansi.Strip(m.infoStripView()); !strings.Contains(strip, want) {
			t.Errorf("info strip missing %q: %q", want, strip)
		}
	}
}
