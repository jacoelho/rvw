package interfaces

import (
	"context"
	"fmt"
	"go/types"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/exp/apidiff"
	"golang.org/x/tools/go/packages"

	"github.com/jacoelho/rvw/internal/iface"
	"github.com/jacoelho/rvw/internal/source"
)

type pair struct {
	old, nw        *packages.Package
	oldDir, newDir string
}

func compare(ctx context.Context, dir string, in input, scope string, toolErr error, emit func(string, []iface.Extracted) bool) iface.Outcome {
	oldDir, newDir := filepath.Join(dir, string(source.SideOld)), filepath.Join(dir, string(source.SideNew))
	old := load(ctx, oldDir, in.Dirs, in.Old, toolErr)
	nw := load(ctx, newDir, in.Dirs, in.New, toolErr)
	out := coverage{result: iface.Outcome{Scope: scope}}
	pairs := identify(in.Dirs, old, nw, &out)
	for i, pkg := range slices.Sorted(maps.Keys(pairs)) {
		p := pairs[pkg]
		report := apidiff.Changes(typesOf(p.old, p.nw), typesOf(p.nw, p.old))
		rows, status := group(pkg, report, index(p.old, oldDir), index(p.nw, newDir))
		switch status {
		case reportOverflow:
			out.result.Overflow = pkg
		case grouped:
			if emit(pkg, rows) {
				continue
			}
		case pageOverflow:
			out.skip(iface.ScopePackage, pkg, "a finding exceeds the 256 KiB page limit")
			continue
		}
		out.result.Remaining = len(pairs) - i - 1
		break
	}
	return out.result
}

type coverage struct {
	result iface.Outcome
	bytes  int64
}

func (c *coverage) keep(size int64) bool {
	if size > iface.MaxRowBytes || size > iface.MaxReportBytes-c.bytes {
		return false
	}
	c.bytes += size
	return true
}

func (c *coverage) skip(scope iface.ScopeKind, name, reason string) {
	if !c.keep(int64(len(name) + len(reason))) {
		c.result.OmittedUnchecked++
		return
	}
	c.result.Unchecked = append(c.result.Unchecked, iface.NotDerived{Scope: scope, Subject: name, Reason: reason})
}

func (c *coverage) exclude(reason string) {
	if !c.keep(int64(len(reason))) {
		c.result.OmittedExcluded++
		return
	}
	c.result.Excluded = append(c.result.Excluded, reason)
}

func identify(dirs []string, old, nw map[string]result, out *coverage) map[string]pair {
	pairs := map[string]pair{}
	blocked := map[string]string{}
	var unknownOld, unknownNew bool
	for _, d := range dirs {
		o, n := old[d], nw[d]
		unknownOld = unknownOld || o.state == unchecked && o.identity == ""
		unknownNew = unknownNew || n.state == unchecked && n.identity == ""
		exclude := o.state == command || n.state == command
		for _, r := range []result{o, n} {
			if r.identity != "" && (exclude || r.state == unchecked) {
				blocked[r.identity] = d
			}
		}
		switch {
		case exclude:
			out.exclude(d + ": package main")
			continue
		case o.state == unchecked || n.state == unchecked:
			var reasons []string
			if o.state == unchecked {
				reasons = append(reasons, "old: "+o.reason)
			}
			if n.state == unchecked {
				reasons = append(reasons, "new: "+n.reason)
			}
			out.skip(iface.ScopeDirectory, d, strings.Join(reasons, " · "))
		case o.state == absent && n.state == absent:
			out.exclude(d + ": no regular Go source")
		}
		if o.state == library {
			p := pairs[o.identity]
			p.old, p.oldDir = o.pkg, d
			pairs[o.identity] = p
		}
		if n.state == library {
			p := pairs[n.identity]
			p.nw, p.newDir = n.pkg, d
			pairs[n.identity] = p
		}
	}
	for _, pkg := range slices.Sorted(maps.Keys(pairs)) {
		p := pairs[pkg]
		d, side := p.newDir, source.SideOld
		if p.nw == nil {
			d, side = p.oldDir, source.SideNew
		}
		var reason string
		if excluded := blocked[pkg]; excluded != "" {
			reason = fmt.Sprintf("%s also occurs in excluded or unchecked directory %s", pkg, excluded)
		} else if p.old == nil && unknownOld || p.nw == nil && unknownNew {
			reason = fmt.Sprintf("%s: cannot establish absence of %s while a directory is unchecked", side, pkg)
		} else {
			continue
		}
		delete(pairs, pkg)
		if old[d].state != unchecked && nw[d].state != unchecked {
			out.skip(iface.ScopeDirectory, d, reason)
		}
	}
	return pairs
}

// typesOf is p's types, or an empty package standing in for a package absent on p's side.
func typesOf(p, other *packages.Package) *types.Package {
	if p != nil {
		return p.Types
	}
	return types.NewPackage(other.PkgPath, other.Name)
}
