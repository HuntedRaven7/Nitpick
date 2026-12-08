package ui

import (
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/list"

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
	m.applyListKeys()
	return nil
}

// applyListKeys gives picker lists the same move keys as the review screen.
func (m *model) applyListKeys() {
	down := key.NewBinding(key.WithKeys(m.keys.Key(config.ActionMoveDown), "down"),
		key.WithHelp("↓/"+m.keys.Display(config.ActionMoveDown), "down"))
	up := key.NewBinding(key.WithKeys(m.keys.Key(config.ActionMoveUp), "up"),
		key.WithHelp("↑/"+m.keys.Display(config.ActionMoveUp), "up"))
	for _, l := range []*list.Model{&m.worktreeList, &m.sourceList, &m.sessionList, &m.actionList, &m.draftList} {
		l.KeyMap.CursorDown = down
		l.KeyMap.CursorUp = up
	}
}

// SetRememberLastUsed opts into preselecting the session chosen in the
// previous run. The stored choice is local to this repository and is only
// read when the opt-in is on, so the default flow is unchanged.
func (m *model) SetRememberLastUsed(enabled bool) {
	m.rememberLastUsed = enabled
	if enabled {
		m.lastUsed, _ = review.LoadLastUsed(m.repoRoot)
	}
}

// SetFavorites promotes the listed sessions to the top of the picker. Entries
// use "<agent-id>/<session-id>"; unknown entries never match a row.
func (m *model) SetFavorites(favorites []string) {
	m.favorites = append([]string(nil), favorites...)
}

// rememberSession records the selection for the next run, best effort: a
// failed local write must not block delivery.
func (m *model) rememberSession(agentID, sessionID string) {
	if !m.rememberLastUsed || sessionID == "" {
		return
	}
	m.lastUsed = review.LastUsed{AgentID: agentID, SessionID: sessionID}
	_ = review.SaveLastUsed(m.repoRoot, agentID, sessionID)
}

// favoriteRank returns the configured position of a session, or -1 when it is
// not a favorite. Session IDs are qualified by agent so two harnesses can use
// the same ID without colliding.
func favoriteRank(c choice, favorites []string) int {
	key := c.agentID + "/" + c.id
	for i, fav := range favorites {
		if strings.TrimSpace(fav) == key {
			return i
		}
	}
	return -1
}

func (m *model) isLastUsed(c choice) bool {
	return m.rememberLastUsed && c.id != "" &&
		m.lastUsed.AgentID == c.agentID && m.lastUsed.SessionID == c.id
}

// SetCommentTypes installs the optional tag choices from config. With no
// types, comments stay untagged and the editor offers no type cycling.
func (m *model) SetCommentTypes(types []config.CommentType) {
	m.commentTypes = append([]config.CommentType(nil), types...)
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
