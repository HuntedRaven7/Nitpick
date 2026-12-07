package review

import "slices"

// Template is a saved snippet offered in the comment editor.
type Template struct {
	Label string
	Body  string
}

var builtinTemplates = []Template{
	{Label: "why?", Body: "Why is this needed? Please explain the reasoning here."},
	{Label: "add a test", Body: "Add a test covering this behavior."},
	{Label: "handle this error", Body: "Handle this error instead of ignoring it."},
}

// Templates returns the built-in snippets in the order shown in the picker.
// The returned slice is a copy, so callers cannot change the saved set.
func Templates() []Template {
	return slices.Clone(builtinTemplates)
}
