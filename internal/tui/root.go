package tui

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/reviewclient"
	"github.com/jacoelho/rvw/internal/tui/diffview"
	"github.com/jacoelho/rvw/internal/tui/filetree"
	"github.com/jacoelho/rvw/internal/tui/ifaceview"
	"github.com/jacoelho/rvw/internal/tui/lineedit"
	"github.com/jacoelho/rvw/internal/tui/palette"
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
	dialogFiles
	dialogNeighbours
	dialogSearch
	dialogSymbols
	dialogDefinitions // the names on a line
	dialogCode        // where one of them is defined or implemented
	dialogMoved
	dialogEnded // the review is over, and the human has yet to read how
)

const loadingText = "Loading…"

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
	arrangement uint64                     // the counter of the rows shown, 0 to load them again
	all         []reviewapi.ArrangementRow // the last rows without a filter
	draft       uint64                     // the counter of the draft shown, 0 when that is the session's
	draftAsked  bool                       // a request for the draft is queued or running
	writes      writer
	countsNext  int
	countsDone  bool
	unread      []string // the facts that the server could not read, as told to the human
	loaded      bool
	reloading   bool // a review request is running

	fileRead        read
	contextRead     read
	rowsRead        read
	searchRead      read
	symbolsRead     read
	definitionsRead read // also for the code of their window
	pageRead        read
	quoteRead       read
	packagesRead    read
	drawingReads    [viewPackages + 1]read // by the view of the drawing
	wanted          int                    // file of the last request
	shown           int                    // file in the diff view, or none
	file            reviewapi.FileDiff     // of shown
	placeholder     string                 // in the place of the file while there is none
	seek            seek

	filter      string          // what the list is filtered by
	filtering   *lineedit.Model // nil when the filter does not have the keys
	unmatched   string          // the filter that matches no file
	search      *palette.Model  // of dialogSearch
	symbols     symbolsAt
	definitions definitionsAt

	outdated       bool                // the change moved on after this snapshot
	round          string              // what happened since the previous views, empty when nothing did
	scope          reviewapi.FileScope // what the human wants to see of files that changed since then
	sinceOffered   bool
	whitespace     []int // the files with only whitespace changes
	whitespaceDone bool
	movedClosed    bool // the notice with that name is closed
	renamesClosed  bool
	roundClosed    bool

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
	packages packagesView
	choice   fileChoice // of dialogFiles

	changes      ifaceview.Model
	changesFocus panel
	derivation   reviewapi.DerivationState // that of the page shown
	pageOf       ifaceview.Query           // the last request, if pageAsked
	pageAsked    bool
	pageFailed   bool
	quoteOf      ifaceview.QuoteOf // the last request, if quoteAsked
	quoteAsked   bool

	finish      *finishing          // nil when the Finish screen is closed
	deletingAll []reviewapi.Comment // what dialogDeleteAll asks about
	lastWords   lastWords           // what dialogEnded shows
	// copyText puts a text on the clipboard.
	copyText func(ctx context.Context, text string) error
}

func newRoot(reads context.Context, client *reviewclient.Client) *root {
	return &root{
		reads: reads, client: client, theme: new(screen).theme(), order: reviewapi.OrderAgent,
		wanted: none, shown: none, reloading: true, writes: writer{ctx: reads}, scope: reviewapi.ScopeSince,
		packages: newPackagesView(),
	}
}

func (m *root) Init() tea.Cmd {
	return tea.Batch(tea.RequestBackgroundColor, tea.RequestImageSupport, m.hold(), m.loadReview())
}

func (m *root) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := m.update(msg)
	m.resize()
	return m, tea.Batch(cmd, m.loadChanges(), m.loadPackages(), m.arrangeDrawing())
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
		return m.write(msg)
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
		return m.rowsLoaded(msg)
	case fileLoaded:
		return m.showFile(msg)
	case loadingShown:
		if m.fileRead.awaits(msg.request) {
			m.showNoFile(loadingText)
		}
	case contextLoaded:
		return m.contextLoaded(msg)
	case symbolsLoaded:
		return m.symbolsLoaded(msg)
	case definitionsLoaded, codeLoaded:
		return m.readInDefinitions(msg)
	case filesFound:
		return m.filesFound(msg)
	case matchesFound:
		return m.matchesFound(msg)
	case pageLoaded:
		return m.pageLoaded(msg)
	case quoteLoaded:
		return m.quoteLoaded(msg)
	case packagesLoaded:
		return m.packagesLoaded(msg)
	case drawingArranged, drawingLate:
		m.followDrawing(msg)
	case viewedSaved:
		return m.viewedSaved(msg)
	case whitespaceSaved:
		return m.whitespaceSaved(msg)
	case refreshed:
		return m.refreshed(msg)
	case earlierCopied:
		return m.earlierCopied(msg)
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
		if !m.finish.busy {
			m.finish.note = ""
		} else if a != actAskQuit && a != actNextControl {
			return nil
		}
	}
	if a == actNone {
		return m.write(msg)
	}
	return m.act(a)
}

// write edits the text that has the keys, if one has.
func (m *root) write(msg tea.Msg) tea.Cmd {
	switch m.mode() {
	case modeEditor:
		if !m.editor.saving {
			m.editor.text.Update(msg)
		}
	case modeFinishSummary:
		if !m.finish.busy {
			m.finish.summary.Update(msg)
		}
	case modeFilter:
		if m.filtering.Update(msg) {
			return m.setFilter(m.filtering.Text())
		}
	case modeSearch:
		if m.search.Update(msg) {
			return m.find()
		}
	default:
	}
	return nil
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
		was = m.session.Files[m.wanted].Path()
	}
	first := !m.loaded
	m.loaded = true
	m.session = msg.session
	m.generation = m.client.At(msg.session.Generation)
	m.countsNext, m.countsDone, m.unread, m.wanted, m.draft = 0, false, nil, none, 0
	m.showNoFile(loadingText)
	m.outdated, m.movedClosed, m.roundClosed, m.scope = false, false, false, reviewapi.ScopeSince
	m.whitespace, m.whitespaceDone = nil, false
	for _, r := range []*read{&m.fileRead, &m.contextRead, &m.rowsRead, &m.searchRead, &m.symbolsRead, &m.definitionsRead, &m.pageRead, &m.quoteRead, &m.packagesRead} {
		r.stop()
	}
	for i := range m.drawingReads {
		m.drawingReads[i].stop()
	}
	m.packages = newPackagesView()
	m.changes.Reset(msg.session.Interface)
	m.derivation, m.pageAsked, m.pageFailed, m.quoteAsked = "", false, false, false
	m.facts = filetree.Facts{Files: msg.session.Files, Counts: make(map[int]reviewapi.FileCount)}
	m.setViewed(msg.session.Viewed)
	m.setComments(msg.session.Comments)
	m.setSummary(msg.session.Summary)
	m.all = msg.arrangement.Rows
	m.tree.SetRows(m.all)
	m.anchorEditor()
	if m.editor != nil && m.fileAt(m.editor.path) != none {
		was = m.editor.path
	}
	if at := m.fileAt(was); at != none {
		m.tree.Select(at)
	}
	m.arrangement = msg.arrangement.Version
	m.setDiagrams()
	if m.view == viewInterface && m.has()&hasInterface == 0 || m.view == viewPackages && m.has()&hasPackages == 0 {
		m.view = viewFiles
	}
	if m.finish != nil {
		m.finish.view.SetEarlier(m.withoutFile())
	}
	var next []tea.Cmd
	if m.filter != "" || m.order != msg.order {
		next = append(next, m.loadRows())
	}
	if first {
		if m.has()&hasDiagrams != 0 { // REQ-NAV-014
			m.view = viewDiagrams
		}
		next = append(next, m.loadStatus())
	}
	return tea.Batch(append(next, m.follow(), m.keepDialog())...)
}

// fileAt returns the file with a path, or none.
func (m *root) fileAt(path string) int {
	return slices.IndexFunc(m.session.Files, func(f reviewapi.File) bool { return f.Path() == path })
}

// keepDialog closes the windows about the files of the snapshot before, except the search, which starts again
// with its text.
func (m *root) keepDialog() tea.Cmd {
	switch m.dialog {
	case dialogSearch:
		text := m.search.Text()
		m.search = palette.New(m.session.Files, m.wanted, m.session.Search)
		m.search.Update(tea.PasteMsg{Content: text})
		return m.find()
	case dialogFiles, dialogNeighbours, dialogMoved:
		m.dialog = dialogNone
	default:
	}
	return nil
}

// follow loads the file at the list's cursor when it is not the one wanted already.
func (m *root) follow() tea.Cmd {
	file, ok := m.tree.File()
	if !ok || file == m.wanted {
		return nil
	}
	return m.loadFile(file)
}

// showNoFile puts a text where the file was, and closes the window about the file.
func (m *root) showNoFile(text string) {
	m.shown, m.placeholder = none, text
	if m.dialog == dialogSymbols || m.dialog == dialogDefinitions || m.dialog == dialogCode {
		m.closeDialog()
	}
}

func (m *root) showFile(msg fileLoaded) tea.Cmd {
	if !m.fileRead.ends(msg.request) {
		return nil
	}
	m.dragging = false
	if msg.err != nil {
		m.showNoFile("This file could not be loaded: " + msg.err.Error())
		return m.readFailed(msg.err)
	}
	m.shown, m.file = m.wanted, msg.diff
	m.diff.Show(m.session.Files[m.shown], msg.diff)
	m.showComments()
	arrived := m.arrive()
	switch m.dialog {
	case dialogSymbols:
		return tea.Batch(arrived, m.loadSymbols())
	case dialogDefinitions, dialogCode:
		m.closeDialog()
	default:
	}
	return arrived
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
	m.countsNext, m.countsDone = s.Next, s.CountsDone
	m.reportUnread(&s)
	m.outdated = m.outdated || s.Changed
	if s.WhitespaceDone && !m.whitespaceDone {
		m.whitespace, m.whitespaceDone = s.Whitespace, true
		m.setRounds()
	}
	running := reviewapi.DerivationRunning
	if m.pageFailed || m.derivation == running && s.Derivation != running {
		m.pageAsked = false
	}
	if m.packages.again && s.Packages != reviewapi.PackagesRunning {
		m.packages.asked, m.packages.again = false, false
	}
	switch {
	case !s.CountsDone || !s.GeneratedDone:
		wait = min(wait, pendingInterval)
	case s.Derivation == running || s.Packages == reviewapi.PackagesRunning:
		wait = min(wait, derivingInterval)
	}
	next := []tea.Cmd{m.statusAfter(wait)}
	if s.Arrangement > m.arrangement && !m.rowsRead.waiting && !m.reloading {
		next = append(next, m.loadRows())
	}
	if s.Draft != m.draft && !m.draftAsked {
		next = append(next, m.readDraft())
	}
	return tea.Batch(next...)
}

// reportUnread says once which facts the server could not read, because the screen shows only that they are missing.
func (m *root) reportUnread(s *reviewapi.Status) {
	told := len(m.unread)
	for _, f := range []struct{ err, text string }{
		{s.CountsError, "line counts unavailable"},
		{s.GeneratedError, "generated files not grouped"},
		{s.WhitespaceError, "whitespace-only files not grouped"},
	} {
		if f.err != "" && !slices.Contains(m.unread, f.text) {
			m.unread = append(m.unread, f.text)
		}
	}
	if len(m.unread) > told {
		m.flash = "Could not read the whole change: " + strings.Join(m.unread, ", ") + "."
	}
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
	case dialogFiles:
		return modeFiles
	case dialogNeighbours:
		return modeNeighbours
	case dialogSearch:
		return modeSearch
	case dialogSymbols:
		return modeSymbols
	case dialogDefinitions:
		return modeDefinitions
	case dialogCode:
		return modeCode
	case dialogMoved:
		return modeMoved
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
	if m.filtering != nil {
		return modeFilter
	}
	if m.view == viewInterface {
		if m.changesFocus == panelDiff {
			return modeDetails
		}
		return modeChanges
	}
	if m.view == viewPackages {
		switch {
		case m.packages.focus == panelDiff:
			return modePackageDrawing
		case len(m.packages.nodes.Node().Files) == 0:
			return modePackageWithoutFiles
		}
		return modePackage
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
	_, onEarlier := m.diff.Earlier()
	onGap := m.diff.CanUnfold()
	switch old := m.diff.Split() && m.diff.Side() == diffview.Old; {
	case m.diff.Selecting():
		return modeSelecting
	case onCard && old:
		return modeOldCard
	case onCard:
		return modeCard
	case onEarlier && old:
		return modeOldEarlier
	case onEarlier:
		return modeEarlier
	case onGap && old:
		return modeOldGap
	case onGap:
		return modeGap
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
	case actAskQuit:
		m.askQuit()
	case actClose:
		m.closeDialog()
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
	case actLeft, actRight:
		m.sideways(a)
	case actShowFiles, actShowDiagrams, actNextDiagram, actPreviousDiagram, actOpenNode:
		return m.actInDiagrams(a)
	case actShowPackages, actOpenPackage, actNeighbours, actOtherNeighbours, actOpenNeighbour:
		return m.actInPackages(a)
	case actShowInterface, actNextChanges, actNextBreaking, actPreviousBreaking, actOpenChange, actOpenPart:
		return m.actInInterface(a)
	case actFinish, actCloseFinish, actSend, actNextControl, actPressButton, actAgentOnly, actCommentReview, actAskDeleteAll,
		actDeleteAll, actDiscard, actCopyLast:
		return m.actInFinish(a)
	default:
		return m.actOnReview(a)
	}
	return nil
}

// actOnReview does what is about the files, wherever the focus is.
func (m *root) actOnReview(a action) tea.Cmd {
	switch a {
	case actKeys:
		m.dialog, m.keysTop = dialogKeys, 0
	case actShowMoved:
		m.dialog, m.keysTop = dialogMoved, 0
	case actBack:
		return m.back()
	case actViewed:
		return m.toggleViewed()
	case actRefresh:
		return m.refresh()
	case actWhitespace:
		return m.toggleWhitespace()
	case actOrder:
		m.order = map[reviewapi.Order]reviewapi.Order{reviewapi.OrderAgent: reviewapi.OrderTree, reviewapi.OrderTree: reviewapi.OrderAgent}[m.order]
		return m.loadRows()
	case actOpenFile:
		return m.openChosenFile()
	case actScope:
		return m.toggleScope()
	case actWrap:
		m.diff.ToggleWrap()
	case actUnfold:
		return m.unfold()
	case actCopyEarlier:
		return m.copyEarlier()
	case actFilter:
		m.openFilter()
	case actKeepFilter:
		m.filtering = nil
	case actClearFilter:
		return m.clearFilter()
	case actSearch:
		return m.openSearch()
	case actOpenFound:
		return m.chooseFound()
	case actSymbols:
		return m.openSymbols()
	case actOpenSymbol:
		return m.openSymbol()
	case actOtherSide:
		m.symbols.old = !m.symbols.old
	case actDefinitions, actOpenName, actOtherPlaces, actNextPlace, actPreviousPlace, actOpenPlace:
		return m.actInDefinitions(a)
	default:
	}
	return nil
}

func (m *root) sideways(a action) {
	step := sidewaysStep
	if a == actLeft {
		step = -step
	}
	if m.dialog == dialogCode {
		m.codeSideways(step)
		return
	}
	if charts := m.charts(); charts != nil {
		charts.drawing.Sideways(step)
		return
	}
	m.diff.Sideways(step)
}

func (m *root) nextFile(step int) tea.Cmd {
	m.view = viewFiles
	m.tree.MoveFile(step)
	return m.follow()
}

// focused returns the panel of the shown view that has the keys.
func (m *root) focused() panel {
	if charts := m.charts(); charts != nil {
		return charts.focus
	}
	if m.view == viewInterface {
		return m.changesFocus
	}
	return m.focus
}

// nextPanel goes round the list, the old side when the diff is side by side, and the diff's new side.
func (m *root) nextPanel() {
	charts := m.charts()
	switch {
	case charts != nil:
		charts.focus = panelDiff - charts.focus
	case m.view == viewInterface:
		m.changesFocus = panelDiff - m.changesFocus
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
	switch m.dialog {
	case dialogKeys, dialogMoved:
		m.keysTop += n
	case dialogSearch:
		m.search.Move(n)
	case dialogSymbols:
		m.symbols.row = rows.Clamp(m.symbols.row+n, len(m.symbols.list.Entries))
	case dialogDefinitions:
		m.definitions.name = rows.Clamp(m.definitions.name+n, len(m.definitions.found.Names))
	case dialogCode:
		m.scrollCode(n)
	case dialogFiles:
		m.choice.at = rows.Clamp(m.choice.at+n, len(m.choice.files))
	case dialogNeighbours:
		m.packages.at = rows.Clamp(m.packages.at+n, len(m.packages.neighbours()))
	case dialogNone:
		switch r := m.region(); {
		case r == region(&m.diff) && m.diff.Selecting():
			m.diff.Extend(n)
		case r == region(&m.tree):
			m.tree.Move(n)
			return m.follow()
		default:
			r.Move(n)
		}
	default:
	}
	return nil
}

// region is what the movement keys move in.
type region interface {
	Move(n int)
	Page(n int)
	Home()
	End()
}

func (m *root) region() region { //nolint:ireturn // the movement keys need nothing else of the panels
	inDiff, charts := m.focused() == panelDiff, m.charts()
	switch {
	case m.finish != nil:
		return &m.finish.view
	case charts != nil && inDiff:
		return &charts.drawing
	case charts != nil:
		return &charts.nodes
	case m.view == viewInterface && inDiff:
		return m.changes.Details()
	case m.view == viewInterface:
		return &m.changes
	case inDiff:
		return &m.diff
	}
	return &m.tree
}

func (m *root) jump(a action) tea.Cmd {
	if m.dialog != dialogNone {
		const all = 1 << 20
		return m.move(map[action]int{actPageUp: -m.dialogHeight(), actPageDown: m.dialogHeight(), actHome: -all, actEnd: all}[a])
	}
	r := m.region()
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
