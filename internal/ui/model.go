// Package ui implements the Nitpick terminal review flow.
package ui

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"

	"charm.land/bubbles/v2/list"
	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"

	"github.com/HuntedRaven7/nitpick/internal/agent"
	"github.com/HuntedRaven7/nitpick/internal/config"
	"github.com/HuntedRaven7/nitpick/internal/diffx"
	"github.com/HuntedRaven7/nitpick/internal/gitx"
	"github.com/HuntedRaven7/nitpick/internal/review"
)

type screen int

const (
	screenSource screen = iota
	screenRef
	screenReview
	screenSession
	screenSessionID
	screenSending
	screenResolve
	screenDone
	screenWorktree
	screenFileAction
	screenConfirmDiscard
	screenConfirmResolveAll
	screenConfirmSend
	screenConfirmPublish
	screenDraft
	screenDraftName
	screenSearch
)

// pendingPublish holds the GitHub review until the reviewer confirms it.
type pendingPublish struct {
	selector string
	label    string
	comments []gitx.InlineComment
}

type choice struct {
	title   string
	desc    string
	id      string
	agentID string
}

func (c choice) Title() string       { return c.title }
func (c choice) Description() string { return c.desc }
func (c choice) FilterValue() string { return c.title + " " + c.desc }

// defaultWatchInterval is the poll cadence while watch mode is on. Ticks are
// armed by Update commands, never by a goroutine writing into the model.
const defaultWatchInterval = 750 * time.Millisecond

type diffLoadedMsg struct {
	diff  diffx.Diff
	raw   string
	err   error
	watch bool
	seq   int
}

type watchTickMsg struct{ seq int }

type fileActionDoneMsg struct {
	action gitx.FileAction
	path   string
	err    error
}

type sessionsLoadedMsg struct {
	sessions []agent.Session
	err      error
}

type sendResultMsg struct {
	err     error
	harness string
	session string
	prompt  string
}

// pendingSend holds the exact delivery the reviewer must confirm. Nothing is
// dispatched until the confirm key is pressed.
type pendingSend struct {
	sessionID    string
	sessionLabel string
	prompt       string
	manual       bool
}

type sendStartedMsg struct {
	stream *agent.Stream
	err    error
	seq    int
}

type streamLineMsg struct {
	line string
	seq  int
}

type streamDoneMsg struct {
	err error
	seq int
}

type publishResultMsg struct {
	err      error
	count    int
	selector string
}

type model struct {
	repoRoot    string
	initialRoot string
	draftPath   string
	repoName    string
	dryRun      bool
	keys        config.KeyMap

	worktrees    []gitx.Worktree
	worktreeList list.Model

	screen screen
	width  int
	height int

	sourceList list.Model
	refBuf     string
	source     gitx.Source
	diff       diffx.Diff
	diffRaw    string
	loadErr    error

	// Watch mode polls the working tree through Bubble Tea commands. seq
	// invalidates ticks from a previous toggle so only one chain stays live.
	watch         bool
	watchSeq      int
	watchInterval time.Duration

	review     review.Review
	fileIdx    int
	fileOffset int
	fileFilter string
	lineIdx    int

	// reviewed holds paths the reviewer marked as reviewed. It is deliberately
	// separate from resolved comment threads and persists in the local draft.
	reviewed map[string]bool

	// infoStrip keeps the full key hints for the current screen visible.
	infoStrip bool

	// searchQuery is the committed diff search; searchBuf is the text typed in
	// the search prompt. searchPrior restores the cursor when search is cleared.
	searchQuery         string
	searchBuf           string
	searchCouplesFilter bool
	searchMatches       []searchMatch
	searchMatchIdx      int
	searchPrior         diffAnchor
	// commentOffset is the first comment-pane line shown when the thread
	// list is taller than the pane.
	commentOffset  int
	vp             viewport.Model
	wordDiff       bool
	sideBySide     bool
	diffRowForLine []int

	fileView    bool
	fileLines   []string
	fileLineIdx int

	chosen            agent.Harness
	sessionList       list.Model
	sessions          []agent.Session
	sessionIDBuf      string
	sessionFilter     string
	sessionFilterOpen bool
	editor            textarea.Model
	editing           bool
	showHelp          bool
	templateOpen      bool
	templateIdx       int
	templates         []review.Template
	commentTypes      []config.CommentType
	rangeFile         string
	rangeStart        int
	defaultAgent      string
	favorites         []string
	rememberLastUsed  bool
	lastUsed          review.LastUsed
	editFile          string
	editLine          int
	editEnd           int
	editType          string
	editFileLevel     bool
	editContent       string
	externalEditor    string
	editID            string
	replyID           string

	actionList   list.Model
	draftList    list.Model
	drafts       []review.Draft
	draftNameBuf string
	pendingPath  string

	status         string
	loading        bool
	result         sendResultMsg
	pending        pendingSend
	publishPending pendingPublish
	sendCancel     context.CancelFunc
	sendSeq        int

	publishErr  error
	publishMode bool

	stream       *agent.Stream
	streamOutput string

	// sendThreads is the unresolved thread order used by the delivered prompt,
	// so [N] in agent output maps back to a comment ID. pendingResolve holds
	// the threads the agent marked done until the reviewer confirms.
	sendThreads    []review.Comment
	pendingResolve []review.Comment
}

// New builds the root model. A pre-set source skips the startup picker.
func New(root, draftPath string, saved review.Review, dryRun bool, preset gitx.Source, ref string) *model {
	m := &model{
		repoRoot:      root,
		draftPath:     draftPath,
		repoName:      filepath.Base(root),
		dryRun:        dryRun,
		keys:          config.DefaultKeyMap(),
		source:        preset,
		review:        saved,
		reviewed:      loadReviewed(draftPath),
		refBuf:        ref,
		watchInterval: defaultWatchInterval,
	}

	sourceItems := make([]list.Item, 0, len(gitx.Sources))
	for i, s := range gitx.Sources {
		desc := "Compare the current repository state"
		switch s {
		case gitx.WorkingTree:
			desc = "Staged and unstaged changes against HEAD"
		case gitx.Staged:
			desc = "Only what is staged in the index"
		case gitx.Ref:
			desc = "Type a ref such as main or develop"
		case gitx.PR:
			desc = "Type a PR number or URL, or leave blank for the current branch"
		}
		sourceItems = append(sourceItems, choice{title: fmt.Sprintf("%d. %s", i+1, s.Label()), desc: desc, id: string(s)})
	}
	m.sourceList = list.New(sourceItems, list.NewDefaultDelegate(), 70, 9)
	m.sourceList.Title = "Nitpick — what are you reviewing?"
	m.sourceList.SetShowStatusBar(false)

	m.sessionList = list.New(nil, list.NewDefaultDelegate(), 60, 10)
	m.sessionList.Title = "Choose a session"
	m.sessionList.SetShowStatusBar(false)
	m.worktreeList = list.New(nil, list.NewDefaultDelegate(), 70, 10)
	m.sessionList.SetFilteringEnabled(false)
	m.worktreeList.Title = "Which worktree are you reviewing?"

	m.worktreeList.SetShowStatusBar(false)
	actionItems := make([]list.Item, 0, len(gitx.FileActions))
	for _, a := range gitx.FileActions {
		desc := "Apply this change to the selected file"
		switch a {
		case gitx.StageFile:
			desc = "Stage all changes in this file"
		case gitx.UnstageFile:
			desc = "Move staged changes back to the working tree"
		case gitx.DiscardFile:
			desc = "Destructive: restore the file from HEAD"
		}
		actionItems = append(actionItems, choice{title: a.Label(), desc: desc, id: string(a)})
	}
	m.actionList = list.New(actionItems, list.NewDefaultDelegate(), 60, len(actionItems)+2)
	m.actionList.Title = "File actions"
	m.actionList.SetShowStatusBar(false)

	m.draftList = list.New(nil, list.NewDefaultDelegate(), 60, 10)
	m.draftList.Title = "Review drafts"
	m.draftList.SetShowStatusBar(false)

	m.vp = viewport.New(viewport.WithWidth(60), viewport.WithHeight(20))
	m.vp.LeftGutterFunc = viewport.NoGutter
	m.templates = review.Templates()
	m.editor = textarea.New()
	m.editor.Placeholder = "What should the agent change or explain?"
	m.editor.Prompt = "> "
	m.editor.SetWidth(60)
	m.editor.SetHeight(5)
	m.editor.SetValue("")

	m.worktrees, _ = gitx.Worktrees(root)
	if len(m.worktrees) > 1 {
		items := make([]list.Item, 0, len(m.worktrees))
		for _, wt := range m.worktrees {
			desc := wt.Branch
			if desc == "" {
				desc = "detached HEAD"
			}
			if wt.Main {
				desc += " · main checkout"
			}
			items = append(items, choice{title: wt.Path, desc: desc, id: wt.Path})
		}
		m.worktreeList.SetItems(items)
		m.initialRoot = root
		m.screen = screenWorktree
	} else if preset != "" {
		m.screen = screenReview
		m.loading = true
	}
	return m
}

// Init kicks off the diff load when the source was supplied on the command line.
func (m *model) Init() tea.Cmd {
	if m.source != "" && m.screen != screenWorktree {
		return loadDiffCmd(m.repoRoot, m.source, m.refBuf)
	}
	return nil
}

func loadDiffCmd(root string, source gitx.Source, ref string) tea.Cmd {
	return loadDiff(root, source, ref, false, 0)
}

// loadWatchDiffCmd fetches a diff for one polling cycle. seq is carried on
// every message so a load started before the user toggled watch off is ignored.
func loadWatchDiffCmd(root string, source gitx.Source, ref string, seq int) tea.Cmd {
	return loadDiff(root, source, ref, true, seq)
}

func loadDiff(root string, source gitx.Source, ref string, watch bool, seq int) tea.Cmd {
	return func() tea.Msg {
		raw, err := gitx.Diff(root, source, ref)
		if err != nil {
			return diffLoadedMsg{err: err, watch: watch, seq: seq}
		}
		return diffLoadedMsg{diff: diffx.Parse(raw), raw: raw, watch: watch, seq: seq}
	}
}

// watchTickCmd arms one poll. Each completed load arms the next one, so
// turning watch off leaves no in-flight chain behind.
func (m *model) watchTickCmd(seq int) tea.Cmd {
	return tea.Tick(m.watchInterval, func(time.Time) tea.Msg {
		return watchTickMsg{seq: seq}
	})
}

func fileActionCmd(root string, action gitx.FileAction, path string) tea.Cmd {
	return func() tea.Msg {
		return fileActionDoneMsg{action: action, path: path, err: action.Apply(root, path)}
	}
}

func loadAllSessionsCmd(root string) tea.Cmd {
	return func() tea.Msg {
		sessions := agent.AllSessions(root)
		return sessionsLoadedMsg{sessions: sessions}
	}
}

// startSendCmd begins a delivery with a context the UI can cancel.
func startSendCmd(ctx context.Context, h agent.Harness, root, sessionID, prompt string, seq int) tea.Cmd {
	return func() tea.Msg {
		stream, err := h.SendStream(ctx, root, sessionID, prompt)
		return sendStartedMsg{stream: stream, err: err, seq: seq}
	}
}

// publishCmd posts unresolved threads to the PR in the background so the TUI
// keeps rendering while gh is running.
func publishCmd(root, selector string, comments []gitx.InlineComment) tea.Cmd {
	return func() tea.Msg {
		err := gitx.PublishReview(root, selector, comments)
		return publishResultMsg{err: err, count: len(comments), selector: selector}
	}
}

// readLineCmd reads one line in a command so the terminal keeps rendering
// while a slow agent is still working.
func readLineCmd(s *agent.Stream, seq int) tea.Cmd {
	return func() tea.Msg {
		line, err := s.ReadLine()
		if err == io.EOF {
			return streamDoneMsg{err: s.Close(), seq: seq}
		}
		if err != nil {
			_ = s.Close()
			return streamDoneMsg{err: err, seq: seq}
		}
		return streamLineMsg{line: line, seq: seq}
	}
}

func sessionTitle(id string) string {
	if strings.TrimSpace(id) == "" {
		return "new session"
	}
	if len(id) > 16 {
		return displayText(id[:16]) + "…"
	}
	return displayText(id)
}

func (m *model) resize() {
	if m.width < 20 || m.height < 10 {
		return
	}
	listW := min(m.width-6, 76)
	listH := max(5, min(m.height-10, 14))
	m.sourceList.SetWidth(listW)
	m.sourceList.SetHeight(listH)
	m.worktreeList.SetWidth(listW)
	m.worktreeList.SetHeight(listH)
	m.sessionList.SetWidth(listW)
	m.sessionList.SetHeight(listH)
	m.draftList.SetWidth(listW)
	m.draftList.SetHeight(listH)

	sideW := min(28, max(16, m.width/5))
	commentW := min(34, max(20, m.width/4))
	centerW := m.width - sideW - commentW - 6
	if centerW < 20 {
		centerW = 20
	}
	m.vp.SetWidth(centerW)
	m.vp.SetHeight(m.innerHeight())
	m.editor.SetWidth(centerW)
	m.editor.SetHeight(min(6, max(3, m.height-12)))
	m.clampFileOffset()
	m.clampCommentOffset()
}

// innerHeight is the number of content rows inside a pane border.
func (m *model) innerHeight() int {
	return max(1, m.height-9)
}

// DefaultDraftPath is the draft location used when --review is not given.
func DefaultDraftPath(root string) string {
	return review.DefaultDraftPath(root)
}
