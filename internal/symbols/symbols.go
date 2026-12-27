// Package symbols answers what a reviewed file's code declares and means, with the user's language servers:
// which declarations a change touches, and where the names on a line are defined and implemented. It decides
// when an answer is not available and says why in a sentence for the human.
package symbols

import (
	"context"
	"sort"

	"github.com/jacoelho/rvw/internal/language"
	"github.com/jacoelho/rvw/internal/lsp"
	"github.com/jacoelho/rvw/internal/outline"
	"github.com/jacoelho/rvw/internal/source"
)

// Asker asks the language servers, unless the user turned them off.
type Asker struct {
	NoLanguageServers bool
}

// Site is where a declaration is on one side. Line has its name. First is the first changed line of its own,
// not of a declaration listed inside it, or Line when there is none.
type Site struct{ Line, First int }

// Change is one changed declaration. Only one side is set when the other has no declaration to pair it with.
type Change struct {
	Old, New *Site
	Name     string
}

// Changes are a file's changed declarations, or why they are not known.
type Changes struct {
	Unavailable string
	Entries     []Change
	Omitted     int // entries over the limits of an outline.Diff
}

// Changes compares the declarations of both sides of the snapshot's file i. The diff d is the one the human
// sees. It is refused when since says that it starts at the version they reviewed before.
func (a Asker) Changes(ctx context.Context, snap *source.Snapshot, i int, d source.FileDiff, since bool) Changes {
	f := snap.File(i)
	old, hasOld := lsp.For(language.Of(f.OldPath))
	head, hasHead := lsp.For(language.Of(f.NewPath))
	switch {
	case snap.VendoredDir(i) != "":
		return Changes{Unavailable: "Vendored files are not compared."}
	case !hasOld && !hasHead:
		return Changes{Unavailable: "Changed symbols are known only for Go, Rust and TypeScript files."}
	case f.OldPath != "" && f.NewPath != "" && old.Name() != head.Name():
		return Changes{Unavailable: "This rename changes the file's language."}
	case a.NoLanguageServers:
		return Changes{Unavailable: "This needs a language server, and rvw was started with --no-lsp."}
	case d.Facts.Kind == source.KindUnavailable:
		return Changes{Unavailable: "A source blob is missing."}
	case !f.Regular():
		return Changes{Unavailable: "Only regular files can be compared."}
	case since:
		return Changes{Unavailable: "Show all changes to compare the snapshot."}
	case d.Facts.Kind != source.KindText:
		return Changes{Unavailable: "This file has no text diff."}
	case d.Facts.Large:
		return Changes{Unavailable: "A side exceeds " + source.LargeLimits + "."}
	}
	side := func(server lsp.Server, data []byte) outline.Side {
		return outline.Side{Data: data, Parse: func(data []byte) ([]outline.Symbol, error) { return server.Symbols(ctx, data) }}
	}
	diff, err := outline.Compare(ctx, side(old, d.Old), side(head, d.New))
	if err != nil {
		return Changes{Unavailable: "Changed symbols are not available: " + err.Error() + "."}
	}
	out := Changes{Omitted: diff.Omitted, Entries: make([]Change, len(diff.Changes))}
	for i, c := range diff.Changes {
		out.Entries[i] = Change{Name: c.Name, Old: siteOf(c.Old, d.Facts.Removed), New: siteOf(c.New, d.Facts.Added)}
	}
	return out
}

func siteOf(loc *outline.Location, runs []source.LineRange) *Site {
	if loc == nil {
		return nil
	}
	for _, in := range loc.Look {
		i := sort.Search(len(runs), func(i int) bool { return runs[i].End >= in.Start })
		if i < len(runs) && runs[i].Start <= in.End {
			return &Site{Line: loc.Line, First: max(in.Start, runs[i].Start)}
		}
	}
	return &Site{Line: loc.Line, First: loc.Line}
}
