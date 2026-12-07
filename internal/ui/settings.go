package ui

import "github.com/HuntedRaven7/nitpick/internal/review"

// SetDefaultAgent preselects the first session row belonging to id. The
// setting has no effect when that agent has no row in the picker.
func (m *model) SetDefaultAgent(id string) {
	m.defaultAgent = id
}

// SetTemplates replaces the built-in comment snippets. An empty list keeps
// the built-ins, so a config file with no templates changes nothing.
func (m *model) SetTemplates(templates []review.Template) {
	if len(templates) > 0 {
		m.templates = append([]review.Template(nil), templates...)
	}
}

// SetEditor names the external file editor used by Shift+E. An empty value
// keeps the $EDITOR (then vi) fallback.
func (m *model) SetEditor(editor string) {
	m.externalEditor = editor
}
