package server

import (
	"context"

	"github.com/jacoelho/h"
	"github.com/jacoelho/rvw/internal/arrangement"
	"github.com/jacoelho/rvw/internal/review"
	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/round"
	"github.com/jacoelho/rvw/internal/source"
)

// newGeneration returns the generation of snap numbered id. It fixes which files have a comment, so a
// comment made later moves no file.
func (s *Server) newGeneration(id uint64, snap *source.Snapshot, prior *round.Prior, rd *reads, moved []review.Moved) *generation {
	g := &generation{
		id: id, snap: snap, prior: prior, reads: rd, moved: moved, commented: make([]bool, snap.FileCount()),
	}
	for _, c := range s.cfg.Session.Draft().Comments {
		if c.File >= 0 {
			g.commented[c.File] = true
		}
	}
	for _, c := range g.prior.Earlier() {
		if c.File >= 0 {
			g.commented[c.File] = true
		}
	}
	return g
}

// newPrior fixes which viewed marks are outdated, so a mark set later changes no diff.
func (s *Server) newPrior(snap *source.Snapshot) *round.Prior {
	return round.NewPrior(snap, s.cfg.Ledger, s.cfg.Session.Draft().Outdated)
}

func (s *Server) getArrangement(_ context.Context, g *generation, r h.Request[h.Empty]) (reviewapi.Arrangement, error) {
	var order reviewapi.Order
	var filter string
	if err := r.Parse(func(p *h.Params) {
		order, filter = p.Query("order", orderNamed), p.QueryOr("filter", "", h.String)
	}); err != nil {
		return reviewapi.Arrangement{}, err
	}
	steps := s.orderSteps(order)
	// The version is read before the facts: a fact that lands in between is in the reply, and the
	// higher counter in the next status only makes the client ask again.
	out := reviewapi.Arrangement{Version: s.arranged.Load()}
	files := s.arrangementFiles(g)
	rows := arrangement.Arrange(files, steps, "")
	out.Order = arrangement.Order(rows)
	if filter != "" {
		rows = arrangement.Arrange(files, steps, filter)
	}
	out.Rows = make([]reviewapi.ArrangementRow, len(rows))
	for k, row := range rows {
		out.Rows[k] = toRowJSON(row)
	}
	return out, nil
}

var orderNamed = h.OneOf(reviewapi.OrderAgent, reviewapi.OrderTree)

// orderSteps returns the steps that order puts first.
func (s *Server) orderSteps(order reviewapi.Order) []arrangement.Step {
	if order == reviewapi.OrderTree {
		return nil
	}
	var steps []arrangement.Step
	for _, st := range s.cfg.Session.Steps() {
		steps = append(steps, arrangement.Step{Title: st.Title, Files: st.Files})
	}
	return steps
}

// rankLimit bounds the files of one file search.
const rankLimit = 50

// getFiles serves the file search. Equal matches keep the shown order; a request that names no
// order gets the agent's.
func (s *Server) getFiles(_ context.Context, g *generation, r h.Request[h.Empty]) (reviewapi.Files, error) {
	var order reviewapi.Order
	var query string
	if err := r.Parse(func(p *h.Params) {
		order, query = p.QueryOr("order", reviewapi.OrderAgent, orderNamed), p.QueryOr("q", "", h.String)
	}); err != nil {
		return reviewapi.Files{}, err
	}
	files := s.arrangementFiles(g)
	ranked := arrangement.Rank(files, arrangement.Order(arrangement.Arrange(files, s.orderSteps(order), "")), query, rankLimit)
	out := reviewapi.Files{Files: make([]reviewapi.RankedFile, len(ranked))}
	for k, m := range ranked {
		out.Files[k] = reviewapi.RankedFile{File: m.File, Old: m.OnOldPath, Ranges: m.Ranges}
	}
	return out, nil
}

func (s *Server) arrangementFiles(g *generation) []arrangement.File {
	hide := s.cfg.Session.HideWhitespace()
	generated, whitespace := g.reads.facts.marks()
	files := make([]arrangement.File, g.snap.FileCount())
	for i := range files {
		f := g.snap.File(i)
		display := displayPath(f)
		st, reviewed := g.prior.State(i)
		files[i] = arrangement.File{
			Path: display(f.Path()), OldPath: display(f.OldPath), VendoredDir: display(g.snap.VendoredDir(i)),
			ReviewedUnchanged: round.Unchanged(st, reviewed.Whitespace, hide),
			Commented:         g.commented[i],
		}
	}
	for _, i := range generated {
		files[i].Generated = true
	}
	for _, i := range whitespace {
		files[i].WhitespaceHidden = hide
	}
	return files
}

func toRowJSON(r arrangement.Row) reviewapi.ArrangementRow {
	out := reviewapi.ArrangementRow{
		Kind: reviewapi.ArrangementRowKind(r.Kind), Key: r.Key, Label: r.Label, Depth: r.Depth,
		Count: r.Count, Collapsed: r.Collapsed,
	}
	switch r.Kind {
	case arrangement.KindStep:
		out.Step = &r.Index
	case arrangement.KindFile:
		out.File = &r.Index
	default:
	}
	return out
}
