package config

import (
	"fmt"
	"sort"
	"strings"
)

// Action names accepted in the [keys] table.
const (
	ActionQuit           = "quit"
	ActionHelp           = "help"
	ActionMoveDown       = "move_down"
	ActionMoveUp         = "move_up"
	ActionCommentDown    = "comment_down"
	ActionCommentUp      = "comment_up"
	ActionGoTop          = "go_top"
	ActionGoBottom       = "go_bottom"
	ActionWordDiff       = "word_diff"
	ActionHalfPageDown   = "half_page_down"
	ActionHalfPageUp     = "half_page_up"
	ActionPageDown       = "page_down"
	ActionPageUp         = "page_up"
	ActionNextFile       = "next_file"
	ActionPrevFile       = "prev_file"
	ActionAddComment     = "add_comment"
	ActionRangeComment   = "range_comment"
	ActionFileComment    = "file_comment"
	ActionEditComment    = "edit_comment"
	ActionSuggestion     = "suggestion"
	ActionCommentType    = "comment_type"
	ActionReply          = "reply"
	ActionToggleResolve  = "toggle_resolve"
	ActionResolveAll     = "resolve_all"
	ActionNextUnresolved = "next_unresolved"
	ActionDeleteComment  = "delete_comment"
	ActionFileActions    = "file_actions"
	ActionDrafts         = "drafts"
	ActionSend           = "send"
	ActionPublish        = "publish"
	ActionTemplates      = "templates"
	ActionSubmit         = "submit"
	ActionEditor         = "editor"
	ActionExport         = "export"
	ActionClipboard      = "clipboard"
	ActionSideBySide     = "side_by_side"
	ActionWatch          = "watch"
	ActionToggleReviewed = "toggle_reviewed"
	ActionInfoStrip      = "info_strip"
)

// keySpec holds an action's built-in key and the alternate keystrokes the UI
// accepts for it (arrows, page keys). Keys are canonical: lower case, with a
// shift+ prefix for shifted letters, matching Bubble Tea's keystroke strings.
type keySpec struct {
	key     string
	aliases []string
}

var keySpecs = map[string]keySpec{
	ActionQuit:           {key: "q"},
	ActionHelp:           {key: "?"},
	ActionMoveDown:       {key: "j", aliases: []string{"down"}},
	ActionMoveUp:         {key: "k", aliases: []string{"up"}},
	ActionCommentDown:    {key: "shift+j"},
	ActionCommentUp:      {key: "shift+k"},
	ActionGoTop:          {key: "g"},
	ActionGoBottom:       {key: "shift+g"},
	ActionWordDiff:       {key: "w"},
	ActionHalfPageDown:   {key: "ctrl+d"},
	ActionHalfPageUp:     {key: "ctrl+u"},
	ActionPageDown:       {key: "ctrl+f", aliases: []string{"pgdown"}},
	ActionPageUp:         {key: "ctrl+b", aliases: []string{"pgup"}},
	ActionNextFile:       {key: "n", aliases: []string{"right"}},
	ActionPrevFile:       {key: "p", aliases: []string{"left"}},
	ActionAddComment:     {key: "c"},
	ActionRangeComment:   {key: "shift+r"},
	ActionFileComment:    {key: "shift+f"},
	ActionEditComment:    {key: "e"},
	ActionSuggestion:     {key: "ctrl+r"},
	ActionCommentType:    {key: "ctrl+e"},
	ActionReply:          {key: "r"},
	ActionToggleResolve:  {key: "v"},
	ActionResolveAll:     {key: "shift+v"},
	ActionNextUnresolved: {key: "shift+n"},
	ActionDeleteComment:  {key: "d"},
	ActionFileActions:    {key: "a"},
	ActionDrafts:         {key: "shift+d"},
	ActionSend:           {key: "s"},
	ActionPublish:        {key: "shift+p"},
	ActionTemplates:      {key: "ctrl+t"},
	ActionSubmit:         {key: "ctrl+s"},
	ActionEditor:         {key: "shift+e"},
	ActionExport:         {key: "shift+x"},
	ActionClipboard:      {key: "shift+c"},
	ActionSideBySide:     {key: "shift+s"},
	ActionWatch:          {key: "t"},
	ActionToggleReviewed: {key: "m"},
	ActionInfoStrip:      {key: "shift+i"},
}

// Controls that the UI always handles itself and that no action may claim.
var reservedKeys = map[string]string{
	"enter":     "enter is reserved for selection",
	"esc":       "esc is reserved for going back",
	"backspace": "backspace is reserved for editing filters",
	"ctrl+c":    "ctrl+c is reserved for quitting immediately",
	"ctrl+j":    "ctrl+j is reserved for enter",
	"/":         "/ is reserved for starting a diff search",
}

// KeyMap maps every action to its resolved key string.
type KeyMap map[string]string

// DefaultKeyMap returns the built-in binding for every action.
func DefaultKeyMap() KeyMap {
	keys := make(KeyMap, len(keySpecs))
	for action, spec := range keySpecs {
		keys[action] = spec.key
	}
	return keys
}

// ResolveKeyMap applies overrides to the built-in bindings. An unknown action,
// an empty key, a reserved key, or two actions claiming one key is an error;
// actions left out of overrides keep their defaults.
func ResolveKeyMap(overrides map[string]string) (KeyMap, error) {
	keys := DefaultKeyMap()
	names := make([]string, 0, len(overrides))
	for name := range overrides {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if _, ok := keySpecs[name]; !ok {
			return nil, fmt.Errorf("keys.%s is not a known action", name)
		}
		key := canonicalKey(overrides[name])
		if key == "" {
			return nil, fmt.Errorf("keys.%s needs a key string", name)
		}
		if why, ok := reservedKeys[key]; ok {
			return nil, fmt.Errorf("keys.%s: %s", name, why)
		}
		keys[name] = key
	}

	owners := map[string]map[string]bool{}
	for name, key := range keys {
		for _, candidate := range append([]string{key}, keySpecs[name].aliases...) {
			canonical := canonicalKey(candidate)
			if owners[canonical] == nil {
				owners[canonical] = map[string]bool{}
			}
			owners[canonical][name] = true
		}
	}
	claimed := make([]string, 0, len(owners))
	for key := range owners {
		claimed = append(claimed, key)
	}
	sort.Strings(claimed)
	for _, key := range claimed {
		if len(owners[key]) < 2 {
			continue
		}
		actions := make([]string, 0, len(owners[key]))
		for action := range owners[key] {
			actions = append(actions, action)
		}
		sort.Strings(actions)
		return nil, fmt.Errorf("key %q is assigned to %s", displayKey(key), strings.Join(actions, " and "))
	}
	return keys, nil
}

// Key returns the resolved key for action.
func (m KeyMap) Key(action string) string { return m[action] }

// Display returns the key in the short form used in hints ("J", not "shift+j").
func (m KeyMap) Display(action string) string { return displayKey(m[action]) }

// IsKey reports whether key triggers action, including its built-in aliases.
func (m KeyMap) IsKey(action, key string) bool {
	want, ok := m[action]
	if !ok || want == "" {
		return false
	}
	got := canonicalKey(key)
	if got == canonicalKey(want) {
		return true
	}
	for _, alias := range keySpecs[action].aliases {
		if got == canonicalKey(alias) {
			return true
		}
	}
	return false
}

// Has reports whether key triggers any configured action. Typing a key that
// is bound to a command must not start a file filter instead.
func (m KeyMap) Has(key string) bool {
	got := canonicalKey(key)
	for action, want := range m {
		if got == canonicalKey(want) {
			return true
		}
		for _, alias := range keySpecs[action].aliases {
			if got == canonicalKey(alias) {
				return true
			}
		}
	}
	return false
}

func canonicalKey(key string) string {
	key = strings.TrimSpace(key)
	if len(key) == 1 && key[0] >= 'A' && key[0] <= 'Z' {
		return "shift+" + string(key[0]+('a'-'A'))
	}
	return strings.ToLower(key)
}

func displayKey(key string) string {
	const shift = "shift+"
	if strings.HasPrefix(key, shift) && len(key) == len(shift)+1 {
		return strings.ToUpper(key[len(shift):])
	}
	return key
}
