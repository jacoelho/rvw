package tui

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/reviewclient"
	"github.com/jacoelho/rvw/internal/tui/diffview"
	"github.com/jacoelho/rvw/internal/tui/filetree"
	"github.com/jacoelho/rvw/internal/tui/finish"
)

// The messages of finished changes to the review that are not about its comments.
type (
	viewedSaved struct {
		err        error
		files      []int
		generation uint64
		viewed     bool
		next       bool // go on to the next file
	}
	whitespaceSaved struct {
		err        error
		generation uint64
		hide       bool
	}
	refreshed struct {
		err   error
		reply reviewapi.Refresh
	}
	earlierCopied struct {
		err        error
		comment    reviewapi.Comment
		generation uint64
	}
)

// send queues a change, and says so when too many wait.
func (m *root) send(change func(context.Context) reply) tea.Cmd {
	cmd, ok := m.writes.add(change)
	if !ok {
		m.flash = tooBusy
	}
	return cmd
}

// toggleViewed marks the shown file viewed or not viewed, or every file of the group at the cursor of the list.
func (m *root) toggleViewed() tea.Cmd {
	msg := viewedSaved{generation: m.generation.ID(), next: true, files: []int{m.wanted}}
	if _, files, ok := m.tree.Group(); ok && m.focus == panelList {
		msg.files, msg.next = files, false
	}
	if len(msg.files) == 0 || msg.files[0] == none {
		return nil
	}
	msg.viewed = slices.ContainsFunc(msg.files, func(i int) bool { return !m.facts.Viewed[i] })
	g := m.generation
	return m.send(func(ctx context.Context) reply {
		msg.err = g.SetViewed(ctx, msg.files, msg.viewed)
		return msg
	})
}

func (m *root) viewedSaved(msg viewedSaved) tea.Cmd {
	if msg.err != nil {
		m.flash = "Not saved: " + msg.err.Error()
		return m.readFailed(msg.err)
	}
	if msg.generation != m.generation.ID() {
		return nil
	}
	viewed := maps.Clone(m.facts.Viewed)
	for _, i := range msg.files {
		if msg.viewed {
			viewed[i] = true
		} else {
			delete(viewed, i)
		}
	}
	m.setViewed(slices.Collect(maps.Keys(viewed)))
	if !msg.next || !msg.viewed || msg.files[0] != m.wanted {
		return nil
	}
	m.tree.MoveToNext(func(i int) bool { return !m.facts.Viewed[i] })
	return m.follow()
}

func (m *root) refresh() tea.Cmd {
	g := m.generation
	m.flash = "Refreshing…"
	return m.send(func(ctx context.Context) reply {
		reply, err := g.Refresh(ctx)
		return refreshed{err: err, reply: reply}
	})
}

func (m *root) refreshed(msg refreshed) tea.Cmd {
	m.flash = ""
	switch {
	case errors.Is(msg.err, reviewclient.ErrSuperseded):
	case msg.err != nil:
		m.flash = "Not refreshed: " + msg.err.Error()
		return m.readFailed(msg.err)
	case msg.reply.Unchanged:
		m.flash = "Nothing changed: the review already shows the current changes."
		return nil
	}
	return m.reload(m.loadReview)
}

func (m *root) toggleWhitespace() tea.Cmd {
	msg := whitespaceSaved{generation: m.generation.ID(), hide: !m.session.HideWhitespace}
	g := m.generation
	return m.send(func(ctx context.Context) reply {
		msg.err = g.SetHideWhitespace(ctx, msg.hide)
		return msg
	})
}

func (m *root) whitespaceSaved(msg whitespaceSaved) tea.Cmd {
	if msg.err != nil {
		m.flash = "Not saved: " + msg.err.Error()
		return m.readFailed(msg.err)
	}
	if msg.generation != m.generation.ID() {
		return nil
	}
	m.flash = "Whitespace changes are shown."
	if msg.hide {
		m.flash = "Whitespace-only changes are hidden."
	}
	return m.setWhitespace(msg.hide)
}

// setWhitespace follows the review's setting to hide whitespace changes.
func (m *root) setWhitespace(hidden bool) tea.Cmd {
	was := m.session.HideWhitespace
	m.session.HideWhitespace = hidden
	if was == m.session.HideWhitespace {
		return nil
	}
	m.setRounds()
	return m.reloadFile()
}

// reloadFile loads the wanted file again and keeps the cursor on its line.
func (m *root) reloadFile() tea.Cmd {
	if m.wanted == none {
		return nil
	}
	at, _ := m.diff.Line()
	cmd := m.loadFile(m.wanted)
	m.seek = seek{at: at, quiet: true}
	return cmd
}

// changedSince reports whether the agent changed a file after the human viewed it, in this review or an earlier one.
func changedSince(r reviewapi.Round) bool {
	return r.State == reviewapi.RoundChanged || r.State == reviewapi.RoundChangedAndBase
}

// unchanged reports whether a file is as the human reviewed it, with all that was hidden then hidden now.
func (m *root) unchanged(r reviewapi.Round) bool {
	return r.State == reviewapi.RoundSame && (!r.ReviewedWs || m.session.HideWhitespace)
}

func (m *root) setRounds() {
	m.facts.Tags, m.round, m.sinceOffered = make(map[int]string), "", false
	changed, unseen, added, same, whitespace := 0, 0, 0, 0, 0
	for i, f := range m.session.Files {
		switch {
		case f.Round.State == "":
			added++
		case changedSince(f.Round):
			m.sinceOffered = true
			switch {
			case !f.Round.ReviewedAt.IsZero():
				changed++
			case !m.facts.Viewed[i]:
				unseen++
			}
			m.facts.Tags[i] = "Δ"
		case f.Round.State == reviewapi.RoundBaseChanged:
			m.facts.Tags[i] = "base"
		case m.unchanged(f.Round):
			same++
		default:
			m.facts.Tags[i] = "ws"
		}
	}
	if m.session.HideWhitespace {
		whitespace = len(m.whitespace)
	}
	them := "them"
	if unseen == 1 {
		them = "it"
	}
	if m.session.LastReviewAt.IsZero() {
		if unseen > 0 {
			m.round = fmt.Sprintf("%s changed since you viewed %s.", plural(unseen, "file"), them)
		}
		return
	}
	var counts []string
	for _, c := range []struct {
		text string
		n    int
	}{
		{"changed since", changed},
		{"changed since you viewed " + them + " in this review", unseen},
		{"new", added},
		{"reviewed unchanged", same},
		{"whitespace only", whitespace},
	} {
		if c.n > 0 {
			counts = append(counts, fmt.Sprintf("%d %s", c.n, c.text))
		}
	}
	m.round = "Your last review was at " + clock(m.session.LastReviewAt, time.Now())
	if len(counts) > 0 {
		m.round += ": " + strings.Join(counts, ", ")
	}
	m.round += "."
}

// scopeOf returns the changes to show of a file: those since its previous view where it has any.
func (m *root) scopeOf(file int) reviewapi.FileScope {
	if m.sinceOffered && m.scope == reviewapi.ScopeSince && changedSince(m.session.Files[file].Round) {
		return reviewapi.ScopeSince
	}
	return reviewapi.ScopeAll
}

func (m *root) toggleScope() tea.Cmd {
	m.scope, m.flash = reviewapi.ScopeSince, "Files changed since their previous view show those changes."
	if m.sinceOffered && m.file.Scope == reviewapi.ScopeSince && m.shown != none {
		m.scope, m.flash = reviewapi.ScopeAll, "Files show all changes."
	}
	return m.reloadFile()
}

// roundText says in the title of the diff how the file compares with the previously viewed one, and which changes show.
func (m *root) roundText(file int) string {
	r := m.session.Files[file].Round
	switch {
	case r.State == "" && m.session.LastReviewAt.IsZero():
		return ""
	case r.State == "":
		return "new since review"
	case r.State == reviewapi.RoundBaseChanged:
		return "base changed"
	case m.unchanged(r):
		return "reviewed, unchanged"
	case r.State == reviewapi.RoundSame:
		return "reviewed with whitespace hidden"
	case m.shown == file && m.file.Scope == reviewapi.ScopeSince:
		return "since previous view, " + scope.name + ": all"
	case m.scope == reviewapi.ScopeAll:
		return "all changes, " + scope.name + ": since previous view"
	}
	return "changed since previous view, all shown"
}

// countText puts the counts of the changes since the previous view before those of the file while only the former show.
func (m *root) countText(file int) string {
	c, counted := m.facts.Counts[file]
	if !counted {
		return ""
	}
	all := filetree.CountText(c)
	if m.shown != file || m.file.Scope != reviewapi.ScopeSince {
		return all
	}
	var since reviewapi.FileCount
	for _, h := range m.file.Hunks {
		for _, b := range h.Blocks {
			since.Added += len(b.Add)
			since.Deleted += len(b.Del)
		}
	}
	return filetree.CountText(since) + " of " + all
}

// notice is the row above the bottom row.
type notice struct {
	closed     *bool // set by the key that closes it, nil when it stays
	text, keys string
}

// notice returns the most important notice, and false when there is none.
func (m *root) notice() (notice, bool) {
	renames := map[reviewapi.RenameDetection]string{
		reviewapi.RenameDetectionMissingBlobs:  "Renames were not detected: some blobs are missing locally, so renamed files show as a delete and an add.",
		reviewapi.RenameDetectionLimitExceeded: "Only exact renames were detected: too many files changed for Git's rename detection, so renamed files that were also edited show as a delete and an add.",
	}[m.session.RenameDetection]
	switch moved := len(m.session.Moved); {
	case !m.loaded:
	case m.outdated:
		return notice{text: "The changes under review have changed since this snapshot was taken.", keys: refreshKey.label()}, true
	case moved > 0 && !m.movedClosed:
		return notice{&m.movedClosed, "The refresh moved " + plural(moved, "comment") + ": the lines they were on changed or left the change.", showMoved.label() + "  " + closeNotice.label()}, true
	case renames != "" && !m.renamesClosed:
		return notice{&m.renamesClosed, renames, closeNotice.label()}, true
	case m.round != "" && !m.roundClosed:
		return notice{&m.roundClosed, m.round, closeNotice.label()}, true
	}
	return notice{}, false
}

func (m *root) drawNotice(n notice) string {
	left, keys := " ! "+n.text, "  "+n.keys
	room := max(0, m.width-m.theme.Meter.Width(keys))
	left = m.theme.Meter.Fit(left, min(room, m.theme.Meter.Width(left)))
	return m.theme.Strong.Render(m.theme.Meter.Fit(left+keys, m.width))
}

// back closes the notice, then goes to the list, then drops the filter.
func (m *root) back() tea.Cmd {
	n, ok := m.notice()
	switch {
	case ok && n.closed != nil:
		*n.closed = true
	case m.focus == panelDiff:
		m.focus = panelList
	case m.filter != "":
		return m.clearFilter()
	}
	return nil
}

// target names what a comment is about.
func target(t reviewapi.Target) string {
	switch t.Kind {
	case reviewapi.TargetReview:
		return "the review"
	case reviewapi.TargetLine:
		return fmt.Sprintf("%s · line %d (%s)", t.Path, t.Line, t.Side)
	case reviewapi.TargetRange:
		return fmt.Sprintf("%s · lines %d–%d (%s)", t.Path, t.Start, t.End, t.Side)
	case reviewapi.TargetFile:
	}
	return t.Path
}

func (m *root) movedLines() []string {
	var out []string
	for _, c := range m.session.Moved {
		out = append(out, m.theme.Meter.Wrap(target(c.From)+" → "+target(c.To), m.width-4)...)
	}
	return out
}

// showEarlier shows the comments of earlier reviews on the shown file.
func (m *root) showEarlier() {
	if m.shown == none {
		return
	}
	var list []diffview.Earlier
	for i := range m.session.Earlier {
		if c := &m.session.Earlier[i]; c.File != nil && *c.File == m.shown {
			list = append(list, m.earlier(c))
		}
	}
	m.diff.SetEarlier(list)
}

func (m *root) earlier(c *reviewapi.EarlierComment) diffview.Earlier {
	out := diffview.Earlier{ID: c.ID, Text: c.Body}
	status, about := c.Status, "file"
	switch c.Target.Kind {
	case reviewapi.TargetLine:
		about = fmt.Sprintf("line %d (%s) of the reviewed version", c.Target.Line, c.Target.Side)
	case reviewapi.TargetRange:
		about = fmt.Sprintf("lines %d–%d (%s) of the reviewed version", c.Target.Start, c.Target.End, c.Target.Side)
	case reviewapi.TargetFile, reviewapi.TargetReview:
	}
	i := slices.IndexFunc(m.file.Earlier, func(p reviewapi.EarlierPlacement) bool { return p.ID == c.ID })
	if i >= 0 {
		p := &m.file.Earlier[i]
		status = p.Status
		if p.Status == reviewapi.EarlierCurrent {
			out.At = diffview.Lines{Start: p.Start, End: p.End}
			if p.Side == reviewapi.Old {
				out.At.Side = diffview.Old
			}
			about = out.At.String()
		} else if len(p.Quote) > 0 {
			out.Text = "> " + strings.Join(p.Quote, "\n> ") + "\n" + p.QuoteNote + "\n" + c.Body
		}
	}
	state := "unplaced"
	switch status {
	case reviewapi.EarlierCurrent:
		state = "current"
	case reviewapi.EarlierOutdated:
		state = "outdated"
	case reviewapi.EarlierUnplaced:
	}
	if m.copied(c.ID) {
		state += ", copied"
	}
	out.Title = earlierTitle(c) + "  " + state + "  " + about
	return out
}

func earlierTitle(c *reviewapi.EarlierComment) string {
	return diffview.AuthorName(c.Author) + "  " + clock(c.At, time.Now()) + " review"
}

// copied reports whether a comment of this review says again what an earlier one said.
func (m *root) copied(earlier string) bool {
	return slices.ContainsFunc(m.session.Comments, func(c reviewapi.Comment) bool { return c.CopiedFrom == earlier })
}

func (m *root) copyEarlier() tea.Cmd {
	earlier, ok := m.diff.Earlier()
	if !ok {
		return nil
	}
	if m.copied(earlier) {
		m.flash = "This comment is in your review already."
		return nil
	}
	g, id := m.generation, "t-"+rand.Text()
	return m.send(func(ctx context.Context) reply {
		c, err := g.CopyEarlier(ctx, earlier, id)
		return earlierCopied{err: err, comment: c, generation: g.ID()}
	})
}

func (m *root) earlierCopied(msg earlierCopied) tea.Cmd {
	if msg.err != nil {
		m.flash = "Not copied: " + msg.err.Error()
		return m.readFailed(msg.err)
	}
	if msg.generation == m.generation.ID() {
		m.putComment(msg.comment)
		m.flash = "Copied the comment into your review."
	}
	return nil
}

// withoutFile returns the earlier comments that no changed file has, for the Finish screen.
func (m *root) withoutFile() []finish.Earlier {
	var out []finish.Earlier
	for i := range m.session.Earlier {
		if c := &m.session.Earlier[i]; c.File == nil {
			out = append(out, finish.Earlier{Title: earlierTitle(c) + "  " + target(c.Target), Text: c.Body})
		}
	}
	return out
}

// groupPanel describes the group at the cursor of the list.
func (m *root) groupPanel(width int, group reviewapi.ArrangementRow, files []int) string {
	left, note := " "+group.Label, ""
	if group.Step != nil {
		s := m.session.Steps[*group.Step]
		left = fmt.Sprintf(" Step %d of %d  %s", *group.Step+1, len(m.session.Steps), s.Title)
		note = s.Note
	}
	viewed, longest := 0, 0
	for _, i := range files {
		if m.facts.Viewed[i] {
			viewed++
		}
		longest = max(longest, m.theme.Meter.Width(m.session.Files[i].Path()))
	}
	var lines []string
	if note != "" {
		lines = append(m.theme.Meter.Wrap(note, max(1, width-2)), "")
	}
	for _, i := range files {
		f, counts := m.session.Files[i], ""
		if c, ok := m.facts.Counts[i]; ok {
			counts = filetree.CountText(c)
		}
		lines = append(lines, string(f.Status)+" "+m.theme.Meter.Fit(f.Path(), min(longest, max(1, width-20)))+"  "+counts)
	}
	height := m.body()
	if len(lines) > height && height > 0 {
		lines = append(lines[:height-1:height-1], "…")
	}
	out := []string{m.title(panelDiff, left, fmt.Sprintf("%d/%d viewed", viewed, len(files)), width)}
	for _, l := range lines {
		out = append(out, m.theme.Text.Render(m.theme.Meter.Fit(" "+l, width)))
	}
	if rest := height - len(lines); rest > 0 {
		out = append(out, blank(width, rest))
	}
	return strings.Join(out, "\n")
}

// group returns the group that the right panel describes, which it does while the cursor of the list is on one.
func (m *root) group() (reviewapi.ArrangementRow, []int, bool) {
	group, files, ok := m.tree.Group()
	return group, files, ok && m.view == viewFiles && m.focus == panelList && m.width >= twoPanels
}
