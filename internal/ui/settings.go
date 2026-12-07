package ui

import (
	"github.com/HuntedRaven7/nitpick/internal/config"
	"github.com/HuntedRaven7/nitpick/internal/review"
)

// SetDefaultAgent preselects the first session row belonging to id. The
// setting has no effect when that agent has no row in the picker.
func (m *model) SetDefaultAgent(id string) {
	m.defaultAgent = id
}

// SetKeys replaces the built-in key bindings. Unknown actions and keys that
// two actions claim are reported instead of silently overriding a binding.
func (m *model) SetKeys(keys config.KeyMap) error {
	resolved, err := config.ResolveKeyMap(keys)
	if err != nil {
		return err
	}
	m.keys = resolved
	return nil
}

// SetTemplates replaces the built-in comment snippets. An empty list keeps
// the built-ins, so a config file with no templates changes nothing.
func (m *model) SetTemplates(templates []review.Template) {
	if len(templates) > 0 {
		m.templates = append([]review.Template(nil), templates...)
	}
}
