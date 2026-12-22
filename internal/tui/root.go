package tui

import (
	"context"
	"errors"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/reviewclient"
	"github.com/jacoelho/rvw/internal/tui/diffview"
	"github.com/jacoelho/rvw/internal/tui/filetree"
	"github.com/jacoelho/rvw/internal/tui/rows"
	"github.com/jacoelho/rvw/internal/tui/theme"
)

type panel uint8

const (
	panelList panel = iota
	panelDiff
)

type dialog uint8

const (
	dialogNone dialog = iota
	dialogQuit
	dialogKeys
	dialogDrop
	dialogDelete
	dialogDeleteAll
	dialogDiscard
	dialogNodeFiles
	dialogEnded // the review is over, and the human has yet to read how
)

// none is the file index of no file.
const none = -1

// root is the program's model. Only Update, which Bubble Tea calls one message at a time, changes it;
// commands get copies of what they need.
type root struct { //nolint:govet // fieldalignment: grouped by what the fields are about; there is one root
	reads  context.Context // ends every request when Run returns
	client *reviewclient.Client
	// failure is why the program ends: reviewclient.ErrEnded when the review does. Nil when the user quits.
	failure error
	screen  screen
	theme   theme.Theme // made from screen

	session     reviewapi.Session
	generation  reviewclient.Generation
	order       reviewapi.Order
	facts       filetree.Facts
	viewed      int
	arrangement uint64 // the counter of the rows shown
	draft       uint64 // the counter of the draft shown, 0 when that is the session's
	draftAsked  bool   // a request for the draft is queued or running
	writes      writer
	countsNext  int
	loaded      bool
	reloading   bool // a review or arrangement request is running

	cancelFile context.CancelFunc
	request    int // number of the last file request
	wanted     int // file of the last request
	shown      int // file in the diff view, or none
	notice     string
	waiting    bool // the last request is running
	seek       int  // the way to go to a comment when the file has loaded, or 0

	tree     filetree.Model
	diff     diffview.Model
	editor   *editor           // nil when none is open
	deleting reviewapi.Comment // what dialogDelete asks about
	flash    string            // in the bottom row until the next key
	dragging bool              // the mouse button went down on a line number
	width    int
	height   int
	keysTop  int
	focus    panel
	dialog   dialog
	view     view
	diagrams diagramsView

	finish      *finishing          // nil when the Finish screen is closed
	deletingAll []reviewapi.Comment // what dialogDeleteAll asks about
	lastWords   lastWords           // what dialogEnded shows
	// copyText puts a text on the clipboard.
	copyText func(ctx context.Context, text string) error
}

func newRoot(reads context.Context, client *reviewclient.Client) *root {
	return &root{
		reads: reads, client: client, theme: new(screen).theme(), order: reviewapi.OrderAgent,
		cancelFile: func() {}, wanted: none, shown: none, reloading: true, writes: writer{ctx: reads},
	}
}

func (m *root) Init() tea.Cmd { return tea.Batch(tea.RequestBackgroundColor, m.hold(), m.loadReview()) }

func (m *root) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := m.update(msg)
	m.resize()
	return m, cmd
}

func (m *root) update(msg tea.Msg) tea.Cmd {
	if m.screen.learn(msg) {
		m.theme = m.screen.theme()
		return nil
	}
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tea.KeyPressMsg:
		return m.press(msg)
	case tea.PasteMsg:
		m.write(msg)
	case tea.MouseMsg:
		return m.mouse(msg)
	case written:
		return tea.Batch(m.writes.next(), m.update(msg.msg))
	case draftLoaded:
		return m.showDraft(msg)
	case commentSaved:
		return m.commentSaved(msg)
	case commentDeleted:
		return m.commentDeleted(msg)
	case finishDone:
		return m.finishDone(msg)
	case allDeleted:
		return m.allDeleted(msg)
	case discarded:
		return m.discarded(msg)
	case lastCopied:
		m.lastCopied(msg)
	case holdEnded:
		return m.end(msg.err)
	case reviewLoaded:
		return m.showReview(msg)
	case arrangementLoaded:
		m.reloading = false
		if msg.err != nil {
			return m.readFailed(msg.err)
		}
		if msg.generation == m.generation.ID() {
			return m.arrange(msg.arrangement)
		}
	case fileLoaded:
		return m.showFile(msg)
	case loadingShown:
		if m.waiting && msg.request == m.request {
			m.shown, m.notice = none, "Loading…"
		}
	case statusDue:
		return m.loadStatus()
	case statusLoaded:
		return m.applyStatus(msg)
	}
	return nil
}

func (m *root) press(msg tea.KeyPressMsg) tea.Cmd {
	m.flash, m.dragging = "", false
	a := resolve(m.mode(), m.has(), msg.String())
	switch {
	case msg.IsRepeat && msg.String() == keyCtrlS:
		return nil
	case m.finish != nil && m.dialog == dialogNone && m.editor == nil:
		if m.finish.busy && a != actAskQuit {
			return nil
		}
		m.finish.note = ""
	}
	if a == actNone {
		m.write(msg)
	}
	return m.act(a)
}

// write edits the text of the editor or of the summary, when that has the keys.
func (m *root) write(msg tea.Msg) {
	switch m.mode() {
	case modeEditor:
		if !m.editor.saving {
			m.editor.text.Update(msg)
		}
	case modeFinishSummary:
		if !m.finish.busy {
			m.finish.summary.Update(msg)
		}
	default:
	}
}

// end stops the program because the review is gone, unless the human has yet to learn whether the agent
// got it.
func (m *root) end(err error) tea.Cmd {
	if m.failure == nil {
		m.failure = err
	}
	if m.finish != nil && m.finish.sending || m.dialog == dialogEnded {
		return nil
	}
	return tea.Quit
}

// readFailed handles an error that any read may return. A lost connection is left to hold, which knows
// whether rvw still answers, and a new snapshot to the next status.
func (m *root) readFailed(err error) tea.Cmd {
	if errors.Is(err, reviewclient.ErrEnded) {
		return m.end(err)
	}
	return nil
}

func (m *root) showReview(msg reviewLoaded) tea.Cmd {
	m.reloading = false
	if msg.err != nil {
		if !m.loaded && !errors.Is(msg.err, context.Canceled) {
			return m.end(msg.err)
		}
		return m.readFailed(msg.err)
	}
	was := ""
	if m.loaded && m.wanted != none {
		was = shownPath(m.session.Files[m.wanted])
	}
	first := !m.loaded
	m.loaded = true
	m.session = msg.session
	m.generation = m.client.At(msg.session.Generation)
	m.countsNext, m.wanted, m.draft = 0, none, 0
	m.shown, m.notice = none, "Loading…"
	m.facts = filetree.Facts{Files: msg.session.Files, Counts: make(map[int]reviewapi.FileCount)}
	m.setViewed(msg.session.Viewed)
	m.setComments(msg.session.Comments)
	m.setSummary(msg.session.Summary)
	m.tree.SetRows(msg.arrangement.Rows)
	for i, f := range msg.session.Files {
		if was != "" && shownPath(f) == was {
			m.tree.Select(i)
			break
		}
	}
	m.arrangement = msg.arrangement.Version
	m.setDiagrams()
	if first {
		if m.has()&hasDiagrams != 0 { // REQ-NAV-014
			m.view = viewDiagrams
		}
		return tea.Batch(m.loadStatus(), m.follow())
	}
	return m.follow()
}

func shownPath(f reviewapi.File) string {
	if f.NewPath != "" {
		return f.NewPath
	}
	return f.OldPath
}

func (m *root) arrange(a reviewapi.Arrangement) tea.Cmd {
	m.arrangement = a.Version
	m.tree.SetRows(a.Rows)
	return m.follow()
}

// follow loads the file at the list's cursor when it is not the one wanted already.
func (m *root) follow() tea.Cmd {
	file, ok := m.tree.File()
	if !ok || file == m.wanted {
		return nil
	}
	return m.loadFile(file)
}

func (m *root) showFile(msg fileLoaded) tea.Cmd {
	if msg.request != m.request {
		return nil
	}
	m.waiting, m.dragging = false, false
	if msg.err != nil {
		m.shown, m.notice = none, "This file could not be loaded: "+msg.err.Error()
		return m.readFailed(msg.err)
	}
	m.shown = m.wanted
	m.diff.Show(m.session.Files[m.shown], msg.diff)
	m.showComments()
	m.enterComments()
	return nil
}

func (m *root) applyStatus(msg statusLoaded) tea.Cmd {
	s := msg.status
	if errors.Is(msg.err, reviewclient.ErrEnded) {
		return m.end(msg.err)
	}
	wait := time.Duration(m.session.StatusIntervalMs) * time.Millisecond
	if msg.err != nil {
		return m.statusAfter(wait)
	}
	if s.Generation != m.generation.ID() {
		return tea.Batch(m.statusAfter(min(wait, pendingInterval)), m.reload(m.loadReview))
	}
	for _, c := range s.Counts {
		m.facts.Counts[c.I] = c
	}
	m.countsNext = s.Next
	if !s.CountsDone || !s.GeneratedDone {
		wait = min(wait, pendingInterval)
	}
	next := []tea.Cmd{m.statusAfter(wait)}
	if s.Arrangement > m.arrangement {
		next = append(next, m.reload(m.loadArrangement))
	}
	if s.Draft != m.draft && !m.draftAsked {
		next = append(next, m.readDraft())
	}
	return tea.Batch(next...)
}

func (m *root) statusAfter(wait time.Duration) tea.Cmd {
	return tea.Tick(wait, func(time.Time) tea.Msg { return statusDue{} })
}

func (m *root) reload(load func() tea.Cmd) tea.Cmd {
	if m.reloading {
		return nil
	}
	m.reloading = true
	return load()
}

func (m *root) mode() mode {
	switch m.dialog {
	case dialogQuit:
		return modeQuitQuestion
	case dialogKeys:
		return modeKeysWindow
	case dialogDrop:
		return modeDropQuestion
	case dialogDelete:
		return modeDeleteQuestion
	case dialogDeleteAll:
		return modeDeleteAllQuestion
	case dialogDiscard:
		return modeDiscardQuestion
	case dialogNodeFiles:
		return modeNodeFiles
	case dialogEnded:
		if m.lastWords.review != "" {
			return modeNotDelivered
		}
		return modeLastWords
	case dialogNone:
	}
	return m.panelMode()
}

func (m *root) panelMode() mode {
	if m.editor != nil {
		return modeEditor
	}
	if m.finish != nil {
		return m.finishMode()
	}
	if m.view == viewDiagrams {
		switch {
		case m.diagrams.focus == panelDiff:
			return modeDrawing
		case len(m.diagrams.nodes.Node().Files) == 0:
			return modeNodeWithoutFiles
		}
		return modeNode
	}
	if m.focus == panelDiff {
		return m.diffMode()
	}
	if _, ok := m.tree.File(); !ok {
		return modeListGroup
	}
	return modeList
}

func (m *root) diffMode() mode {
	_, onCard := m.diff.Comment()
	switch old := m.diff.Split() && m.diff.Side() == diffview.Old; {
	case m.diff.Selecting():
		return modeSelecting
	case onCard && old:
		return modeOldCard
	case onCard:
		return modeCard
	case old:
		return modeOldSide
	case m.diff.Split():
		return modeNewSide
	}
	return modeDiff
}

func (m *root) act(a action) tea.Cmd {
	switch a {
	case actNone, actChoose:
	case actUp:
		return m.move(-1)
	case actDown:
		return m.move(1)
	case actPageUp, actPageDown, actHome, actEnd:
		return m.jump(a)
	case actNextFile:
		return m.nextFile(1)
	case actPreviousFile:
		return m.nextFile(-1)
	case actNextHunk:
		m.diff.MoveHunk(1)
	case actPreviousHunk:
		m.diff.MoveHunk(-1)
	case actFold:
		m.tree.Fold()
	case actNextPanel:
		m.nextPanel()
	case actGoToDiff:
		m.focus = panelDiff
		m.diff.SetSide(diffview.New)
	case actSplit:
		m.diff.ToggleSplit()
	case actKeys:
		m.dialog, m.keysTop = dialogKeys, 0
	case actAskQuit:
		m.dialog = dialogQuit
	case actClose:
		m.dialog = dialogNone
	case actQuit:
		return tea.Quit
	case actNextComment:
		return m.moveComment(1)
	case actPreviousComment:
		return m.moveComment(-1)
	case actComment:
		m.addComment()
	case actCommentFile:
		m.addFileComment()
	case actEditComment:
		m.editComment()
	case actAskDelete:
		m.askDelete()
	case actDelete:
		m.dialog = dialogNone
		return m.deleteComment()
	case actSelect:
		m.selectLines()
	case actEndSelection:
		m.diff.EndSelection()
	case actSave:
		return m.save()
	case actLeaveEditor:
		m.leaveEditor()
	case actDropText:
		m.dialog = dialogNone
		m.closeEditor()
	case actShowFiles, actShowDiagrams, actNextDiagram, actPreviousDiagram, actLeft, actRight, actOpenNode, actOpenNodeFile:
		return m.actInDiagrams(a)
	default:
		return m.actInFinish(a)
	}
	return nil
}

func (m *root) nextFile(step int) tea.Cmd {
	m.view = viewFiles
	m.tree.MoveFile(step)
	return m.follow()
}

// focused returns the panel of the shown view that has the keys.
func (m *root) focused() panel {
	if m.view == viewDiagrams {
		return m.diagrams.focus
	}
	return m.focus
}

// nextPanel goes round the list, the old side when the diff is side by side, and the diff's new side.
func (m *root) nextPanel() {
	switch {
	case m.view == viewDiagrams:
		m.diagrams.focus = panelDiff - m.diagrams.focus
	case m.focus == panelList:
		m.focus = panelDiff
		m.diff.SetSide(diffview.New)
		if m.diff.Split() {
			m.diff.SetSide(diffview.Old)
		}
	case m.diff.Split() && m.diff.Side() == diffview.Old:
		m.diff.SetSide(diffview.New)
	default:
		m.focus = panelList
	}
}

func (m *root) move(n int) tea.Cmd {
	switch {
	case m.dialog == dialogKeys:
		m.keysTop += n
	case m.dialog == dialogNodeFiles:
		m.diagrams.at = rows.Clamp(m.diagrams.at+n, len(m.diagrams.files))
	case m.finish != nil:
		m.finish.view.Move(n)
	case m.view == viewDiagrams && m.diagrams.focus == panelDiff:
		m.diagrams.drawing.Move(n)
	case m.view == viewDiagrams:
		m.diagrams.nodes.Move(n)
	case m.focus == panelDiff && m.diff.Selecting():
		m.diff.Extend(n)
	case m.focus == panelDiff:
		m.diff.Move(n)
	default:
		m.tree.Move(n)
		return m.follow()
	}
	return nil
}

// region is what the movement keys move in.
type region interface {
	Page(n int)
	Home()
	End()
}

func (m *root) jump(a action) tea.Cmd {
	var r region = &m.tree
	switch {
	case m.finish != nil:
		r = &m.finish.view
	case m.view == viewDiagrams && m.diagrams.focus == panelDiff:
		r = &m.diagrams.drawing
	case m.view == viewDiagrams:
		r = &m.diagrams.nodes
	case m.focus == panelDiff:
		r = &m.diff
	}
	switch a {
	case actPageUp:
		r.Page(-1)
	case actPageDown:
		r.Page(1)
	case actHome:
		r.Home()
	default:
		r.End()
	}
	return m.follow()
}
