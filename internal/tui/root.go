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
	countsNext  int
	loaded      bool
	reloading   bool // a review or arrangement request is running

	cancelFile context.CancelFunc
	request    int // number of the last file request
	wanted     int // file of the last request
	shown      int // file in the diff view, or none
	notice     string
	waiting    bool // the last request is running

	tree    filetree.Model
	diff    diffview.Model
	width   int
	height  int
	keysTop int
	focus   panel
	dialog  dialog
}

func newRoot(reads context.Context, client *reviewclient.Client) *root {
	return &root{
		reads: reads, client: client, theme: new(screen).theme(), order: reviewapi.OrderAgent,
		cancelFile: func() {}, wanted: none, shown: none, reloading: true,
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
		return m.act(resolve(m.mode(), msg.String()))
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

// end stops the program because the review is gone.
func (m *root) end(err error) tea.Cmd {
	if m.failure == nil {
		m.failure = err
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
	m.countsNext, m.wanted = 0, none
	m.facts = filetree.Facts{
		Files:  msg.session.Files,
		Counts: make(map[int]reviewapi.FileCount),
		Viewed: make(map[int]bool, len(msg.session.Viewed)),
	}
	for _, i := range msg.session.Viewed {
		m.facts.Viewed[i] = true
	}
	m.viewed = len(m.facts.Viewed)
	m.tree.SetRows(msg.arrangement.Rows)
	for i, f := range msg.session.Files {
		if was != "" && shownPath(f) == was {
			m.tree.Select(i)
			break
		}
	}
	m.arrangement = msg.arrangement.Version
	if first {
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
	m.waiting = false
	if msg.err != nil {
		m.shown, m.notice = none, "This file could not be loaded: "+msg.err.Error()
		return m.readFailed(msg.err)
	}
	m.shown = m.wanted
	m.diff.Show(m.session.Files[m.shown], msg.diff)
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
	if s.Arrangement > m.arrangement {
		return tea.Batch(m.statusAfter(wait), m.reload(m.loadArrangement))
	}
	return m.statusAfter(wait)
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
	case dialogNone:
	}
	return m.panelMode()
}

func (m *root) panelMode() mode {
	if m.focus == panelDiff {
		if !m.diff.Split() {
			return modeDiff
		}
		if m.diff.Side() == diffview.Old {
			return modeOldSide
		}
		return modeNewSide
	}
	if _, ok := m.tree.File(); !ok {
		return modeListGroup
	}
	return modeList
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
		m.tree.MoveFile(1)
		return m.follow()
	case actPreviousFile:
		m.tree.MoveFile(-1)
		return m.follow()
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
	}
	return nil
}

// nextPanel goes round the list, the old side when the diff is side by side, and the diff's new side.
func (m *root) nextPanel() {
	switch {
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
	if m.focus == panelDiff {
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
