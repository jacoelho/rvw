package reviewapi

import (
	"encoding/json/jsontext"
	"encoding/json/v2"

	"github.com/jacoelho/rvw/internal/highlight"
	"github.com/jacoelho/rvw/internal/worddiff"
)

// FileDiff is the reply of GET /api/file.
type FileDiff struct { //nolint:govet // fieldalignment: field order is the JSON member order.
	Kind        FileKind `json:"kind"`
	Large       bool     `json:"large"`
	Highlighted bool     `json:"highlighted"`
	Old         FileSide `json:"old"`
	New         FileSide `json:"new"`
	Hunks       []Hunk   `json:"hunks"`
	GapAfter    *Gap     `json:"gap_after,omitzero"`
	// Scope is ScopeSince when Hunks are the interdiff, else ScopeAll.
	Scope            FileScope        `json:"scope"`
	SinceUnavailable SinceUnavailable `json:"since_unavailable,omitzero"`
	// WsOnly has one entry per hunk; present only when asked for and computed.
	WsOnly     []bool             `json:"ws_only,omitzero"`
	SinceAdded [][2]int           `json:"since_added,omitzero"`
	Symbols    *Symbols           `json:"symbols,omitzero"`
	Earlier    []EarlierPlacement `json:"earlier"`
}

// FileKind says how a file's change can be shown.
type FileKind string

// The file kinds.
const (
	KindText        FileKind = "text"
	KindBinary      FileKind = "binary"
	KindSubmodule   FileKind = "submodule"
	KindModeOnly    FileKind = "mode"
	KindUnavailable FileKind = "unavailable"
)

// FileScope is which diff of a file is asked for or shown.
type FileScope string

// The file scopes: the snapshot diff, or the interdiff since the previously viewed version.
const (
	ScopeAll   FileScope = "all"
	ScopeSince FileScope = "since"
)

// SinceUnavailable says why a file shows all its changes instead of its interdiff.
type SinceUnavailable string

// The reasons.
const (
	SinceMissing SinceUnavailable = "missing"
	SinceNotText SinceUnavailable = "not_text"
)

// FileSide is one side of a file.
type FileSide struct {
	Present bool  `json:"present"`
	Lines   int   `json:"lines"`
	Size    int64 `json:"size"`
}

// Hunk is a hunk of the diff with the gap before it.
type Hunk struct {
	Header    string  `json:"header"`
	GapBefore *Gap    `json:"gap_before,omitzero"`
	Blocks    []Block `json:"blocks"`
}

// Gap is a run of unchanged lines not in any hunk: new-side lines From..To, which are old-side
// lines OldFrom onwards.
type Gap struct {
	From    int `json:"from"`
	To      int `json:"to"`
	OldFrom int `json:"old_from"`
}

// Block is a run of context lines, or a change: deleted lines followed by added lines, where
// Del[k] pairs with Add[k] for word changes and the split view.
type Block struct {
	Context []Line `json:"ctx,omitzero"`
	Del     []Line `json:"del,omitzero"`
	Add     []Line `json:"add,omitzero"`
}

// Line is one shown line. Old or New is zero when the line has no number on that side.
type Line struct { //nolint:govet // fieldalignment: field order is the JSON member order.
	Old   int              `json:"old,omitzero"`
	New   int              `json:"new,omitzero"`
	Text  string           `json:"t"`
	NoEOL bool             `json:"n,omitzero"`
	Spans Spans            `json:"s,omitzero"`
	Words []worddiff.Range `json:"w,omitzero"`
}

// Spans is a line's highlight spans on the wire: [{"c":class,"t":text}], with c omitted for
// plain text. A conversion from []highlight.Span copies nothing.
type Spans []highlight.Span //nolint:recvcheck // decoding needs a pointer; encoding a value must work too

// MarshalJSONTo writes the spans token by token, with no intermediate values.
func (sp Spans) MarshalJSONTo(enc *jsontext.Encoder) error {
	var err error
	write := func(t jsontext.Token) {
		if err == nil {
			err = enc.WriteToken(t)
		}
	}
	write(jsontext.BeginArray)
	for _, x := range sp {
		write(jsontext.BeginObject)
		if x.Class != highlight.ClassPlain {
			write(jsontext.String("c"))
			write(jsontext.String(string(x.Class)))
		}
		write(jsontext.String("t"))
		write(jsontext.String(x.Text))
		write(jsontext.EndObject)
	}
	write(jsontext.EndArray)
	return err
}

// UnmarshalJSONFrom reads what MarshalJSONTo writes.
func (sp *Spans) UnmarshalJSONFrom(dec *jsontext.Decoder) error {
	var spans []struct {
		Class highlight.Class `json:"c"`
		Text  string          `json:"t"`
	}
	if err := json.UnmarshalDecode(dec, &spans); err != nil {
		return err
	}
	*sp = make(Spans, len(spans))
	for i, x := range spans {
		(*sp)[i] = highlight.Span{Class: x.Class, Text: x.Text}
	}
	return nil
}

// ContextLines is the reply of GET /api/file/context.
type ContextLines struct {
	Lines       []Line `json:"lines"`
	Highlighted bool   `json:"highlighted"`
}

// Symbols lists a Go file's changed declarations, or says why there are none.
type Symbols struct {
	Unavailable string   `json:"unavailable,omitzero"`
	Entries     []Symbol `json:"entries"`
	Omitted     int      `json:"omitted"`
}

// Symbol is one changed declaration. Header, Body and Doc say which parts changed.
type Symbol struct {
	Old    *SymbolSite `json:"old,omitzero"`
	New    *SymbolSite `json:"new,omitzero"`
	Name   string      `json:"name"`
	Header bool        `json:"header"`
	Body   bool        `json:"body"`
	Doc    bool        `json:"doc"`
}

// SymbolSite is a declaration's first and last lines on one side. First is the first changed line
// of the body, 0 when none changed there.
type SymbolSite struct {
	Header [2]int `json:"header"`
	Body   [2]int `json:"body,omitzero"`
	Doc    [2]int `json:"doc,omitzero"`
	First  int    `json:"first,omitzero"`
}
