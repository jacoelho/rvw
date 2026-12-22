package tui

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/reviewclient"
	"github.com/jacoelho/rvw/internal/tui/composer"
	"github.com/jacoelho/rvw/internal/tui/finish"
	"github.com/jacoelho/rvw/internal/tui/theme"
)

// goal is what a request of the Finish screen leads to. Each saves the summary first.
type goal uint8

const (
	goalClose goal = iota
	goalCopy
	goalCopyAndSend
	goalSend
)

func (g goal) sends() bool { return g == goalCopyAndSend || g == goalSend }

func (g goal) copies() bool { return g == goalCopy || g == goalCopyAndSend }

// The messages of finished requests of the Finish screen.
type (
	finishDone struct {
		err      error // of the step in failed
		copyErr  error // of the clipboard, after the review was sent
		failed   string
		delivery reviewapi.Delivery
		goal     goal
		saved    bool // the summary
		asked    bool // the server was asked to send the review
	}
	allDeleted struct{ err error }
	discarded  struct{ err error }
)

// finishing is the open Finish screen.
type finishing struct { //nolint:govet // fieldalignment: there is one
	view    finish.Model
	summary *composer.Model // nil when the terminal cannot edit the summary
	note    string          // about the last request, until the next key
	busy    bool            // a request runs, and keys wait for it
	sending bool            // and it sends the review
}

// lastWords tell how a review ended that did not end well.
type lastWords struct {
	text   string
	review string // what the agent did not get, as Markdown
	copied string // what became of copying it
}

type lastCopied struct{ err error }

// actInFinish does what the Finish screen's own keys stand for, and opens it.
func (m *root) actInFinish(a action) tea.Cmd {
	switch a {
	case actFinish:
		m.openFinish()
	case actCloseFinish:
		return m.settle(goalClose)
	case actSend:
		return m.settle(goalSend)
	case actNextControl:
		m.nextInFinish()
	case actPressButton:
		return m.pressButton()
	case actAgentOnly:
		m.finish.view.ToggleAgentOnly()
	case actCommentReview:
		m.edit(editor{id: "t-" + rand.Text(), review: true}, "New comment", "")
	case actAskDeleteAll:
		m.askDeleteAll()
	case actDeleteAll:
		m.dialog = dialogNone
		return m.deleteAll()
	case actDiscard:
		m.dialog = dialogNone
		return m.discard()
	case actCopyLast:
		text, copyText := m.lastWords.review, m.copyText
		return func() tea.Msg { return lastCopied{copyText(m.reads, text)} }
	default:
	}
	return nil
}

func (m *root) lastCopied(msg lastCopied) {
	m.lastWords.copied = "Copied the review as Markdown."
	if msg.err != nil {
		m.lastWords.copied = "Not copied: " + msg.err.Error()
	}
}

func (m *root) openFinish() {
	m.diff.EndSelection()
	m.finish = &finishing{}
	m.finish.view.SetComments(m.session.Comments)
	m.finish.view.SetEarlier(m.withoutFile())
	m.setSummary(m.session.Summary)
}

// setSummary shows the saved summary, unless the human has changed the one shown.
func (m *root) setSummary(saved string) {
	m.session.Summary = saved
	f := m.finish
	if f == nil || f.summary != nil && f.summary.Changed() {
		return
	}
	if text, err := composer.New("Summary (optional)", saved); err != nil {
		f.summary = nil
	} else if f.summary == nil || f.summary.Text() != text.Text() {
		f.summary = text
	}
}

// unsaved reports whether quitting would lose text.
func (m *root) unsaved() bool {
	return m.editor != nil && m.editor.text.Changed() || m.finish != nil && m.finish.summary != nil && m.finish.summary.Changed()
}

func (m *root) pressButton() tea.Cmd {
	switch m.finish.view.Button() {
	case finish.Discard:
		m.dialog = dialogDiscard
		return nil
	case finish.Copy:
		return m.settle(goalCopy)
	case finish.CopyAndSend:
		return m.settle(goalCopyAndSend)
	case finish.Send:
	}
	return m.settle(goalSend)
}

// settle saves the summary and goes on to the goal, after the changes that are queued.
func (m *root) settle(to goal) tea.Cmd {
	f := m.finish
	changed := f.summary != nil && f.summary.Changed()
	if to == goalClose && !changed {
		m.finish = nil
		return nil
	}
	summary := ""
	if changed {
		summary = f.summary.Text()
	}
	g, copyText := m.generation, m.copyText
	note := map[goal]string{goalClose: "Saving…", goalCopy: "Copying…", goalCopyAndSend: "Sending…", goalSend: "Sending…"}[to]
	cmd, ok := m.request(note, func(ctx context.Context) tea.Msg {
		out := finishDone{goal: to}
		if changed {
			if err := g.SetSummary(ctx, summary); err != nil {
				out.failed, out.err = "The summary is not saved", err
				return out
			}
			out.saved = true
		}
		copied := ""
		if to.copies() {
			text, err := g.Result(ctx)
			if err == nil {
				err = copyText(ctx, text)
			}
			if err != nil {
				out.failed, out.err = "Not copied", err
				return out
			}
			copied = text
		}
		if to.sends() {
			out.failed, out.asked = "Not sent", true
			out.delivery, out.err = g.Finish(ctx)
			if out.delivery.Delivered && to.copies() && copied != out.delivery.Markdown {
				out.copyErr = copyText(ctx, out.delivery.Markdown)
			}
		}
		return out
	})
	f.sending = ok && to.sends()
	return cmd
}

// request queues what the human asked for on the Finish screen, which shows note until the reply. It returns false
// when too many changes wait.
func (m *root) request(note string, change func(context.Context) tea.Msg) (tea.Cmd, bool) {
	cmd, ok := m.writes.add(change)
	if !ok {
		m.finish.note = tooBusy
		return nil, false
	}
	m.finish.busy, m.finish.note = true, note
	return cmd, true
}

func (m *root) finishDone(msg finishDone) tea.Cmd {
	f := m.finish
	f.busy, f.sending, f.note = false, false, ""
	if msg.saved {
		m.session.Summary = f.summary.Text()
		f.summary.Saved()
	}
	_, refused := errors.AsType[*reviewclient.RefusedError](msg.err)
	switch {
	case errors.Is(msg.err, reviewclient.ErrEnded):
		return m.end(msg.err)
	case errors.Is(msg.err, reviewclient.ErrSuperseded):
		f.note = msg.failed + ": the change under review was refreshed. Look at it, then try again."
	case msg.err != nil && msg.asked && !refused:
		m.farewell("rvw stopped before it said whether the agent got the review.\n\n"+msg.err.Error(), "")
	case msg.err != nil:
		f.note = msg.failed + ": " + msg.err.Error()
	case !msg.goal.sends():
		if msg.goal == goalClose {
			m.finish = nil
		} else {
			f.note = "Copied the review as Markdown."
		}
	case !msg.delivery.Delivered:
		m.farewell(msg.delivery.Error+".\n\nThe draft is kept. Run rvw again on the same change to go on with it.", msg.delivery.Markdown)
	case msg.copyErr != nil:
		m.farewell("The agent got the review. It changed after it was copied, and the clipboard has the older text: "+msg.copyErr.Error(), msg.delivery.Markdown)
	default:
		return m.end(reviewclient.ErrEnded)
	}
	if m.failure != nil {
		return m.end(m.failure)
	}
	return nil
}

// farewell shows why the review ended. The program stays open until the human has read it.
func (m *root) farewell(text, review string) {
	m.failure = reviewclient.ErrEnded
	m.dialog, m.lastWords = dialogEnded, lastWords{text: text, review: review}
}

func (m *root) endedTitle() string {
	if m.lastWords.review == "" {
		return "rvw stopped"
	}
	return "Review not delivered"
}

func (m *root) discard() tea.Cmd {
	cmd, _ := m.request("Discarding…", func(ctx context.Context) tea.Msg { return discarded{m.client.Cancel(ctx)} })
	return cmd
}

func (m *root) discarded(msg discarded) tea.Cmd {
	if msg.err == nil || errors.Is(msg.err, reviewclient.ErrEnded) {
		return m.end(reviewclient.ErrEnded)
	}
	m.finish.busy, m.finish.note = false, "Not discarded: "+msg.err.Error()
	return nil
}

func (m *root) askDeleteAll() {
	if m.deletingAll = slices.Clone(m.finish.view.Shown()); len(m.deletingAll) > 0 {
		m.dialog = dialogDeleteAll
	}
}

func (m *root) deleteAll() tea.Cmd {
	g, list := m.generation, make([]reviewapi.CommentVersion, len(m.deletingAll))
	for i, c := range m.deletingAll {
		list[i] = reviewapi.CommentVersion{ID: c.ID, Version: c.Version}
	}
	cmd, _ := m.request("Deleting…", func(ctx context.Context) tea.Msg { return allDeleted{g.DeleteComments(ctx, list)} })
	return cmd
}

func (m *root) allDeleted(msg allDeleted) tea.Cmd {
	m.finish.busy, m.finish.note = false, ""
	switch {
	case msg.err == nil:
		m.setComments(slices.DeleteFunc(slices.Clone(m.session.Comments), func(c reviewapi.Comment) bool {
			return slices.ContainsFunc(m.deletingAll, func(gone reviewapi.Comment) bool { return gone.ID == c.ID })
		}))
	case errors.Is(msg.err, reviewclient.ErrStaleEdit), errors.Is(msg.err, reviewclient.ErrSuperseded):
		m.finish.note = "Nothing is deleted: a comment has changed elsewhere. Look at the list, then try again."
		return m.readDraft()
	default:
		m.finish.note = "Nothing is deleted: " + msg.err.Error()
		return m.readFailed(msg.err)
	}
	return nil
}

func (m *root) finishMode() mode {
	switch m.finish.view.Focus() {
	case finish.Summary:
		return modeFinishSummary
	case finish.Comments:
		return modeFinishComments
	case finish.Buttons:
	}
	return modeFinishButtons
}

func (m *root) nextInFinish() {
	m.finish.view.Next()
	if m.finish.summary == nil && m.finish.view.Focus() == finish.Summary {
		m.finish.view.Next()
	}
}

const (
	finishTitle = "Finish review"
	// finishWidth and finishHeight are the most cells and lines inside the Finish screen's border.
	finishWidth, finishHeight = 96, 30
)

func (m *root) finishSize() (width, height int) {
	return min(finishWidth, m.width-4), min(finishHeight, m.height-3)
}

func (m *root) resizeFinish() {
	f := m.finish
	width, height := m.finishSize()
	f.view.Resize(width, height)
	if f.summary != nil {
		f.summary.Resize(m.theme.Meter, width, f.view.SummaryHeight())
	}
	if m.editor != nil {
		m.editor.text.Resize(m.theme.Meter, width, f.view.EditorHeight())
	}
}

// drawnSummary is the summary's box, or one line where that has no room.
func (m *root) drawnSummary() string {
	f := m.finish
	width, _ := m.finishSize()
	line := func(text string) string { return m.theme.Quiet.Render(m.theme.Meter.Fit(text, width)) }
	switch {
	case f.summary == nil:
		return line("The summary has text that only the browser can edit.")
	case f.view.SummaryHeight() > 0:
		cursor := theme.CursorResting
		if m.mode() == modeFinishSummary {
			cursor = theme.CursorActive
		}
		return f.summary.View(m.theme, cursor)
	case f.summary.Text() == "":
		return line("Summary (optional)")
	}
	return line("Summary: " + strings.ReplaceAll(f.summary.Text(), "\n", " "))
}

func (m *root) finishBox(screen string) string {
	f := m.finish
	parts := finish.Parts{Summary: m.drawnSummary(), Note: f.note}
	if m.editor != nil {
		parts.Editor = m.editor.text.View(m.theme, theme.CursorActive)
	}
	if parts.Note == "" {
		files, viewed := len(m.session.Files), len(m.facts.Viewed)
		parts.Note = fmt.Sprintf("%d of %d files not viewed", files-viewed, files)
		if viewed == files {
			parts.Note = "All files are viewed"
		}
	}
	width, _ := m.finishSize()
	return m.box(screen, finishTitle, strings.Split(f.view.View(m.theme, parts), "\n"), width)
}

// finishCursor returns the cell of the text cursor in the Finish screen.
func (m *root) finishCursor() (x, y int) {
	width, height := m.finishSize()
	text := m.finish.summary
	if m.editor != nil {
		text = m.editor.text
		y = strings.Count(m.drawnSummary(), "\n") + 1 + m.finish.view.Space()
	}
	left, top := m.boxAt(width, height)
	column, row := text.Cursor()
	return left + 2 + column, top + 1 + y + row
}
