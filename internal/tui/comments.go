package tui

import (
	"context"
	"crypto/rand"
	"errors"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/reviewclient"
	"github.com/jacoelho/rvw/internal/tui/composer"
	"github.com/jacoelho/rvw/internal/tui/diffview"
)

// The messages of finished writes and draft reads.
type (
	draftLoaded struct {
		err        error
		draft      reviewapi.Draft
		generation uint64
	}
	commentSaved struct {
		err        error
		comment    reviewapi.Comment
		generation uint64
	}
	commentDeleted struct {
		err error
		id  string
	}
)

// editor is an open editor and the comment that its text is for.
type editor struct {
	text    *composer.Model
	path    string // of the file
	id      string
	at      diffview.Lines
	version int64 // of the comment that the text replaces, 0 when the server has none
	review  bool  // the comment is about the whole review
	saving  bool
	stale   bool // the comment is not at version; the draft that is loading has the current one
}

const (
	noTarget = "This file's path cannot be named in a comment. Write about it in the summary (ctrl+s)."
	noLine   = "No line of code here to comment on. C comments on the file."
	fileLeft = "this file is no longer part of the change."
	tooBusy  = "Not done: rvw is still saving the changes before it."
)

// addComment opens an editor for a comment on the selected lines or the line at the cursor.
func (m *root) addComment() {
	at, ok := m.diff.Lines()
	if m.shown == none || !ok {
		m.flash = noLine
		return
	}
	m.commentOnFile(at)
}

func (m *root) addFileComment() {
	if m.shown != none {
		m.commentOnFile(diffview.Lines{})
	}
}

// commentOnFile opens an editor for a comment on lines of the shown file, or on the file when at is zero.
func (m *root) commentOnFile(at diffview.Lines) {
	f := &m.session.Files[m.shown]
	if !f.Commentable {
		m.flash = noTarget
		return
	}
	m.edit(editor{id: "t-" + rand.Text(), path: f.Path(), at: at}, "")
}

func (m *root) editComment() {
	c, ok := m.commentAtCursor()
	if !ok {
		return
	}
	e := editor{id: c.ID, version: c.Version}
	e.aim(&c)
	m.edit(e, c.Body)
}

func (m *root) commentAtCursor() (reviewapi.Comment, bool) {
	if m.finish != nil {
		return m.finish.view.Comment()
	}
	return m.diff.Comment()
}

// aim makes the editor's comment about what c is about.
func (e *editor) aim(c *reviewapi.Comment) {
	e.path, e.at, e.review = c.Target.Path, diffview.LinesOf(c), c.Target.Kind == reviewapi.TargetReview
}

func (e *editor) title() string {
	title := "New comment  "
	if e.version != 0 {
		title = "Edit comment  "
	}
	if e.review {
		return title + "the review"
	}
	return title + e.at.String()
}

// anchorEditor puts the open editor where the refreshed review has its comment. The lines of a comment that the
// server does not have may hold other code now, so that comment becomes one about the file.
func (m *root) anchorEditor() {
	e := m.editor
	if e == nil {
		return
	}
	i := slices.IndexFunc(m.session.Comments, func(c reviewapi.Comment) bool { return c.ID == e.id })
	switch {
	case i >= 0:
		e.aim(&m.session.Comments[i])
	case m.lostFile(e):
		e.at = diffview.Lines{}
		e.text.Notify("This comment cannot be saved: " + fileLeft)
	case e.at != diffview.Lines{}:
		e.at = diffview.Lines{}
		e.text.Notify("The review was refreshed and these lines may have changed. The comment is about the file now.")
	}
	e.text.Retitle(e.title())
}

// lostFile reports whether a new comment is about a file that is no longer part of the change.
func (m *root) lostFile(e *editor) bool {
	return e.version == 0 && !e.review && m.fileAt(e.path) == none
}

func (m *root) edit(e editor, body string) {
	e.text = composer.New(e.title(), body)
	m.editor = &e
}

func (m *root) selectLines() {
	if m.shown == none || !m.diff.Select() {
		m.flash = noLine
	}
}

// leaveEditor closes the editor, after a question when text would be lost.
func (m *root) leaveEditor() {
	switch {
	case m.editor.saving:
	case m.editor.text.Changed():
		m.dialog = dialogDrop
	default:
		m.closeEditor()
	}
}

func (m *root) closeEditor() {
	m.editor = nil
	m.diff.SetInset(nil)
	m.diff.EndSelection()
}

func (m *root) save() tea.Cmd {
	e := m.editor
	if e.saving {
		return nil
	}
	body := e.text.Text()
	if strings.TrimSpace(body) == "" {
		e.text.Notify("Write some text first.")
		return nil
	}
	if e.version != 0 && !e.text.Changed() {
		m.closeEditor()
		return nil
	}
	if m.lostFile(e) {
		e.text.Notify("Not saved: " + fileLeft)
		return nil
	}
	at := reviewapi.Placement{Kind: reviewapi.TargetReview}
	if !e.review {
		at = placement(m.fileAt(e.path), e.at)
	}
	g, id, version := m.generation, e.id, e.version
	cmd, ok := m.writes.add(func(ctx context.Context) reply {
		out := commentSaved{generation: g.ID()}
		if version == 0 {
			out.comment, out.err = g.CreateComment(ctx, id, at, body)
		} else {
			out.comment, out.err = g.UpdateComment(ctx, id, version, body)
		}
		return out
	})
	if !ok {
		e.text.Notify(tooBusy)
		return nil
	}
	e.saving = true
	return cmd
}

func placement(file int, at diffview.Lines) reviewapi.Placement {
	p := reviewapi.Placement{File: &file, Kind: reviewapi.TargetFile}
	if at == (diffview.Lines{}) {
		return p
	}
	p.Side = reviewapi.New
	if at.Side == diffview.Old {
		p.Side = reviewapi.Old
	}
	if at.Start == at.End {
		p.Kind, p.Line = reviewapi.TargetLine, &at.End
		return p
	}
	p.Kind, p.Start, p.End = reviewapi.TargetRange, &at.Start, &at.End
	return p
}

func (m *root) commentSaved(msg commentSaved) tea.Cmd {
	e := m.editor
	e.saving = false
	switch {
	case errors.Is(msg.err, reviewclient.ErrEnded):
		return m.end(msg.err)
	case errors.Is(msg.err, reviewclient.ErrStaleEdit):
		e.saving, e.stale = true, true
		return m.readDraft()
	case errors.Is(msg.err, reviewclient.ErrSuperseded):
		e.text.Notify("Not saved: the change under review was refreshed. Save again.")
		return nil
	case msg.err != nil:
		e.text.Notify("Not saved: " + msg.err.Error())
		return nil
	}
	if msg.generation == m.generation.ID() {
		m.putComment(msg.comment)
	}
	edited := e.version != 0
	m.closeEditor()
	if m.finish != nil {
		m.finish.view.Select(msg.comment.ID)
	} else if edited {
		m.diff.GoToComment(msg.comment.ID)
	}
	return nil
}

// putComment adds a comment or replaces the one with its ID.
func (m *root) putComment(c reviewapi.Comment) {
	list := slices.DeleteFunc(slices.Clone(m.session.Comments), func(other reviewapi.Comment) bool { return other.ID == c.ID })
	list = append(list, c)
	slices.SortFunc(list, func(a, b reviewapi.Comment) int { return slices.Compare(a.Order[:], b.Order[:]) })
	m.setComments(list)
}

func (m *root) askDelete() {
	if c, ok := m.commentAtCursor(); ok {
		m.dialog, m.deleting = dialogDelete, c
	}
}

func (m *root) deleteComment() tea.Cmd {
	g, id, version := m.generation, m.deleting.ID, m.deleting.Version
	return m.send(func(ctx context.Context) reply {
		return commentDeleted{id: id, err: g.DeleteComment(ctx, id, version)}
	})
}

func (m *root) commentDeleted(msg commentDeleted) tea.Cmd {
	switch {
	case msg.err == nil:
		m.setComments(slices.DeleteFunc(slices.Clone(m.session.Comments), func(c reviewapi.Comment) bool { return c.ID == msg.id }))
	case errors.Is(msg.err, reviewclient.ErrStaleEdit), errors.Is(msg.err, reviewclient.ErrSuperseded):
		m.flash = "Not deleted: the comment has changed. Read it again first."
		return m.readDraft()
	default:
		m.flash = "Not deleted: " + msg.err.Error()
		return m.readFailed(msg.err)
	}
	return nil
}

// readDraft loads the draft after the writes that are queued. When too many are, the next status asks again.
func (m *root) readDraft() tea.Cmd {
	g := m.generation
	cmd, ok := m.writes.add(func(ctx context.Context) reply {
		d, err := g.Draft(ctx)
		return draftLoaded{err: err, draft: d, generation: g.ID()}
	})
	m.draftAsked = ok
	return cmd
}

func (m *root) showDraft(msg draftLoaded) tea.Cmd {
	m.draftAsked = false
	e := m.editor
	stale := e != nil && e.stale
	if stale {
		e.saving, e.stale = false, false
	}
	if msg.err != nil || msg.generation != m.generation.ID() {
		if stale {
			e.text.Notify("Not saved: the comment has changed elsewhere. Save again.")
		}
		return m.readFailed(msg.err)
	}
	m.draft = msg.draft.Draft
	m.setViewed(msg.draft.Viewed)
	m.setSummary(msg.draft.Summary)
	m.setComments(msg.draft.Comments)
	reload := m.setWhitespace(msg.draft.HideWhitespace)
	if !stale {
		return reload
	}
	i := slices.IndexFunc(msg.draft.Comments, func(c reviewapi.Comment) bool { return c.ID == e.id })
	if i < 0 {
		e.id, e.version = "t-"+rand.Text(), 0
		e.text.Retitle(e.title())
		e.text.Notify("Not saved: the comment was deleted elsewhere. Save again to add it.")
		return reload
	}
	e.version = msg.draft.Comments[i].Version
	e.text.Notify("Not saved: the comment was changed elsewhere. Save again to replace it.")
	return reload
}

// setComments replaces every comment, in the order of the result.
func (m *root) setComments(list []reviewapi.Comment) {
	m.session.Comments = list
	if m.finish != nil {
		m.finish.view.SetComments(list)
	}
	m.facts.Comments = make(map[int]int)
	for _, c := range list {
		if c.File != nil {
			m.facts.Comments[*c.File]++
		}
	}
	m.showComments()
}

func (m *root) showComments() {
	if m.shown == none {
		return
	}
	var list []reviewapi.Comment
	for _, c := range m.session.Comments {
		if c.File != nil && *c.File == m.shown {
			list = append(list, c)
		}
	}
	m.diff.SetComments(list)
	m.showEarlier()
}

func (m *root) setViewed(files []int) {
	m.facts.Viewed = make(map[int]bool, len(files))
	for _, i := range files {
		m.facts.Viewed[i] = true
	}
	m.setRounds()
}

// moveComment goes to the next comment of the change, or to the previous one when step is negative.
func (m *root) moveComment(step int) tea.Cmd {
	if m.shown == none || m.shown != m.wanted || !m.diff.MoveComment(step) {
		if !m.tree.MoveToFile(step, func(file int) bool { return m.facts.Comments[file] > 0 }) {
			m.flash = "No more comments in this review."
			return nil
		}
		m.focus = panelDiff
		return m.seekTo(seek{comment: step})
	}
	m.focus = panelDiff
	return m.allForOldComment()
}
