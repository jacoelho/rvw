package server

import (
	"context"
	"log/slog"
	"sync/atomic"
	"unicode/utf8"

	"github.com/jacoelho/h"
	"github.com/jacoelho/rvw/internal/language/go/packages"
	"github.com/jacoelho/rvw/internal/reviewapi"
	"github.com/jacoelho/rvw/internal/source"
)

// packageGraph holds the package graph of one generation (REQ-PKG-001).
type packageGraph struct {
	reply atomic.Pointer[reviewapi.PackageGraph]
}

func newPackageGraph(snap *source.Snapshot) *packageGraph {
	state := reviewapi.PackagesNone
	if packages.Eligible(snap) {
		state = reviewapi.PackagesRunning
	}
	p := &packageGraph{}
	p.reply.Store(&reviewapi.PackageGraph{State: state})
	return p
}

func (p *packageGraph) state() reviewapi.PackagesState { return p.reply.Load().State }

func (p *packageGraph) eligible() bool { return p.state() != reviewapi.PackagesNone }

func (p *packageGraph) run(ctx context.Context, snap *source.Snapshot, log *slog.Logger) {
	g, err := packages.Derive(ctx, snap)
	switch {
	case ctx.Err() != nil:
	case err != nil:
		log.Warn("derive the package graph", "err", err)
		p.reply.Store(&reviewapi.PackageGraph{State: reviewapi.PackagesFailed, Error: err.Error()})
	default:
		p.reply.Store(toPackageGraphJSON(g))
	}
}

func toPackageGraphJSON(g packages.Graph) *reviewapi.PackageGraph {
	out := &reviewapi.PackageGraph{
		State: reviewapi.PackagesComplete, Start: g.Start(),
		Packages: make([]reviewapi.GoPackage, len(g.Packages)), Imports: make([]reviewapi.PackageImport, len(g.Imports)),
	}
	for i, p := range g.Packages {
		out.Packages[i] = reviewapi.GoPackage{Path: validPath(p.Path), Dir: validPath(p.Dir), Change: reviewapi.PackageChange(p.Change), Files: p.Files}
	}
	for i, im := range g.Imports {
		out.Imports[i] = reviewapi.PackageImport{From: im.From, To: im.To, Change: reviewapi.PackageChange(im.Change)}
	}
	return out
}

// validPath returns p in a form that JSON can carry.
func validPath(p string) string {
	if utf8.ValidString(p) {
		return p
	}
	return escapedPath(p)
}

func (s *Server) getPackages(_ context.Context, g *generation, _ h.Request[h.Empty]) (*reviewapi.PackageGraph, error) {
	return g.reads.packages.reply.Load(), nil
}
