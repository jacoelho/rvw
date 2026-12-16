package review

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"
)

// Diagram limits (REQ-CMT-017).
const (
	MaxDiagrams                = 10
	MaxDiagramNodes            = 60
	MaxDiagramEdges            = 150
	MaxNodeIDBytes       int64 = 64
	MaxDiagramLabelBytes int64 = 100
	MaxNodeFiles               = 100
)

// Diagram is one of the agent's diagrams of the change (REQ-CMT-017).
type Diagram struct {
	Title string
	Note  string
	Nodes []DiagramNode
	Edges []DiagramEdge
}

// DiagramChange is the agent's claim of how a diagram node or edge changed (REQ-CMT-017); an edge
// is never ChangeModified.
type DiagramChange string

// Diagram changes; ChangeNone marks nothing.
const (
	ChangeNone     DiagramChange = ""
	ChangeAdded    DiagramChange = "added"
	ChangeRemoved  DiagramChange = "removed"
	ChangeModified DiagramChange = "modified"
)

// DiagramNode is a diagram's box. Files are file indexes of the session's snapshot in the seed's
// order; a node may have none.
type DiagramNode struct {
	ID     string
	Label  string
	Note   string
	Change DiagramChange
	Files  []int
}

// DiagramEdge joins two nodes of its diagram, From and To being indexes into the diagram's Nodes.
type DiagramEdge struct {
	Label  string
	Change DiagramChange
	From   int
	To     int
}

// seedDiagram is a diagram as the seed names it, before the snapshot resolves its node paths.
type seedDiagram struct {
	title string
	note  string
	nodes []seedNode
	edges []DiagramEdge
}

type seedNode struct {
	id     string
	label  string
	note   string
	change DiagramChange
	paths  []string
}

// diagramEntry is one diagram of the document: a well-formed diagram, or what is wrong with it,
// each problem naming its node or edge.
type diagramEntry struct {
	problems []string
	diagram  seedDiagram
}

func parseSeedDiagram(raw jsontext.Value) diagramEntry {
	var w struct {
		Title *string          `json:"title"`
		Note  *string          `json:"note"`
		Nodes []jsontext.Value `json:"nodes"`
		Edges []jsontext.Value `json:"edges"`
	}
	if err := decodeStrict(raw, &w); err != nil {
		return diagramEntry{problems: []string{err.Error()}}
	}
	var problems []string
	d := seedDiagram{}
	switch {
	case w.Title == nil:
		problems = append(problems, "missing title")
	case strings.TrimSpace(*w.Title) == "":
		problems = append(problems, "blank title")
	default:
		if err := checkStepText("title", *w.Title); err != nil {
			problems = append(problems, err.Error())
		}
		d.title = *w.Title
	}
	if w.Note != nil {
		if err := checkStepText("note", *w.Note); err != nil {
			problems = append(problems, err.Error())
		}
		d.note = *w.Note
	}
	if len(w.Nodes) == 0 {
		problems = append(problems, "no nodes")
	}
	if len(w.Nodes) > MaxDiagramNodes {
		problems = append(problems, fmt.Sprintf("%d nodes; the limit is %d", len(w.Nodes), MaxDiagramNodes))
	}
	if len(w.Edges) > MaxDiagramEdges {
		problems = append(problems, fmt.Sprintf("%d edges; the limit is %d", len(w.Edges), MaxDiagramEdges))
	}
	ids := map[string]int{}
	broken := map[string]bool{} // ids of nodes with a problem, so their edges add none of their own
	for k, raw := range w.Nodes {
		n, err := parseSeedNode(raw)
		if err == nil {
			if first, dup := ids[n.id]; dup {
				err = invalid("id %q is node %d's", n.id, first+1)
			}
		}
		if err != nil {
			problems = append(problems, fmt.Sprintf("node %d: %v", k+1, err))
			var named struct {
				ID string `json:"id"`
			}
			if json.Unmarshal(raw, &named) == nil && named.ID != "" {
				broken[named.ID] = true
			}
			continue
		}
		ids[n.id] = k
		d.nodes = append(d.nodes, n)
	}
	joined := map[[2]int]int{}
	for k, raw := range w.Edges {
		e, err := parseSeedEdge(raw, ids, broken)
		if errors.Is(err, errBrokenNode) {
			continue
		}
		if err == nil {
			if first, dup := joined[[2]int{e.From, e.To}]; dup {
				err = invalid("joins the nodes edge %d joins", first+1)
			}
		}
		if err != nil {
			problems = append(problems, fmt.Sprintf("edge %d: %v", k+1, err))
			continue
		}
		joined[[2]int{e.From, e.To}] = k
		d.edges = append(d.edges, e)
	}
	if problems != nil {
		return diagramEntry{problems: problems}
	}
	return diagramEntry{diagram: d}
}

func parseSeedNode(raw jsontext.Value) (seedNode, error) {
	var w struct {
		ID     *string  `json:"id"`
		Label  *string  `json:"label"`
		Note   *string  `json:"note"`
		Change *string  `json:"change"`
		Files  []string `json:"files"`
	}
	if err := decodeStrict(raw, &w); err != nil {
		return seedNode{}, err
	}
	if w.ID == nil {
		return seedNode{}, invalid("missing id")
	}
	if err := checkNodeID(*w.ID); err != nil {
		return seedNode{}, err
	}
	if w.Label == nil {
		return seedNode{}, invalid("missing label")
	}
	if err := checkDiagramLabel(*w.Label); err != nil {
		return seedNode{}, err
	}
	change, err := parseChange(w.Change, ChangeAdded, ChangeRemoved, ChangeModified)
	if err != nil {
		return seedNode{}, err
	}
	n := seedNode{id: *w.ID, label: *w.Label, change: change, paths: w.Files}
	if w.Note != nil {
		if err := checkStepText("note", *w.Note); err != nil {
			return seedNode{}, err
		}
		n.note = *w.Note
	}
	if len(w.Files) > MaxNodeFiles {
		return seedNode{}, invalid("%d files; the limit is %d", len(w.Files), MaxNodeFiles)
	}
	seen := map[string]bool{}
	for _, p := range w.Files {
		if seen[p] {
			return seedNode{}, invalid("%q is named twice", p)
		}
		seen[p] = true
	}
	return n, nil
}

// errBrokenNode is an edge naming a node whose own problem is already reported.
var errBrokenNode = errors.New("names a node with a problem")

func parseSeedEdge(raw jsontext.Value, ids map[string]int, broken map[string]bool) (DiagramEdge, error) {
	var w struct {
		From   *string `json:"from"`
		To     *string `json:"to"`
		Label  *string `json:"label"`
		Change *string `json:"change"`
	}
	if err := decodeStrict(raw, &w); err != nil {
		return DiagramEdge{}, err
	}
	if w.From == nil || w.To == nil {
		return DiagramEdge{}, invalid("missing from or to")
	}
	from, fromOK := ids[*w.From]
	to, toOK := ids[*w.To]
	if (!fromOK && broken[*w.From]) || (!toOK && broken[*w.To]) {
		return DiagramEdge{}, errBrokenNode
	}
	if !fromOK {
		return DiagramEdge{}, invalid("from %q names no node", *w.From)
	}
	if !toOK {
		return DiagramEdge{}, invalid("to %q names no node", *w.To)
	}
	if from == to {
		return DiagramEdge{}, invalid("joins node %q to itself", *w.From)
	}
	change, err := parseChange(w.Change, ChangeAdded, ChangeRemoved)
	if err != nil {
		return DiagramEdge{}, err
	}
	e := DiagramEdge{From: from, To: to, Change: change}
	if w.Label != nil {
		if err := checkDiagramLabel(*w.Label); err != nil {
			return DiagramEdge{}, err
		}
		e.Label = *w.Label
	}
	return e, nil
}

// parseChange reads an optional change mark that must be one of allowed.
func parseChange(s *string, allowed ...DiagramChange) (DiagramChange, error) {
	if s == nil {
		return ChangeNone, nil
	}
	if c := DiagramChange(*s); slices.Contains(allowed, c) {
		return c, nil
	}
	words := make([]string, len(allowed))
	for k, c := range allowed {
		words[k] = string(c)
	}
	return ChangeNone, invalid("change %q is not %s", *s, strings.Join(words, ", "))
}

func checkNodeID(id string) error {
	if id == "" || int64(len(id)) > MaxNodeIDBytes {
		return invalid("id must be 1 to %d bytes", MaxNodeIDBytes)
	}
	for _, r := range id {
		if !nodeIDRune(r) {
			return invalid("id %q holds %q; use ASCII letters, digits, - and _", id, r)
		}
	}
	return nil
}

func nodeIDRune(r rune) bool {
	return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_'
}

func checkDiagramLabel(s string) error {
	if strings.TrimSpace(s) == "" {
		return invalid("blank label")
	}
	if int64(len(s)) > MaxDiagramLabelBytes {
		return invalid("label is %d bytes; the limit is %d", len(s), MaxDiagramLabelBytes)
	}
	if strings.ContainsFunc(s, unicode.IsControl) {
		return invalid("label holds a control character")
	}
	return nil
}

// diagramProblems reports what is wrong with the seed's diagrams whatever the snapshot.
func diagramProblems(diagrams []diagramEntry) []string {
	var problems []string
	for k, e := range diagrams {
		for _, p := range e.problems {
			problems = append(problems, fmt.Sprintf("diagram %d: %s", k+1, p))
		}
	}
	if len(diagrams) > MaxDiagrams {
		problems = append(problems, fmt.Sprintf("seed has %d diagrams; the limit is %d", len(diagrams), MaxDiagrams))
	}
	return problems
}

// resolveDiagrams names each well-formed diagram's node files in v as resolveSteps names a step's
// (REQ-CMT-017), reporting every path that names no file a file comment can take.
func resolveDiagrams(diagrams []diagramEntry, v *view) ([]Diagram, []string) {
	var problems []string
	out := mapDiagrams(diagrams, func(k, n int, p string) (int, bool) {
		i, err := v.stepFile(p)
		if err != nil {
			problems = append(problems, fmt.Sprintf("diagram %d: node %d: %v", k+1, n+1, err))
			return 0, false
		}
		return i, true
	})
	return out, problems
}

// placeSeedDiagrams places each well-formed diagram's node paths in v as placeSeedSteps places a
// step's, returning the diagrams and the paths that placed nowhere.
func placeSeedDiagrams(diagrams []diagramEntry, v *view) ([]Diagram, []string) {
	var dropped []string
	out := mapDiagrams(diagrams, func(_, _ int, p string) (int, bool) {
		i, ok := v.paths.place(p, p, p)
		if !ok {
			dropped = append(dropped, p)
		}
		return i, ok
	})
	return out, dropped
}

func mapDiagrams(diagrams []diagramEntry, file func(diagram, node int, path string) (int, bool)) []Diagram {
	var out []Diagram
	for k, e := range diagrams {
		if e.problems != nil {
			continue
		}
		d := e.diagram
		nodes := make([]DiagramNode, len(d.nodes))
		for n, sn := range d.nodes {
			var files []int
			for _, p := range sn.paths {
				if i, ok := file(k, n, p); ok {
					files = appendNew(files, i)
				}
			}
			nodes[n] = DiagramNode{ID: sn.id, Label: sn.label, Note: sn.note, Change: sn.change, Files: files}
		}
		out = append(out, Diagram{Title: d.title, Note: d.note, Nodes: nodes, Edges: d.edges})
	}
	return out
}

// carryDiagrams places from's diagram node files in to (REQ-SES-017), keeping every diagram, node
// and edge.
func carryDiagrams(from, to *view) []Diagram {
	out := make([]Diagram, len(from.diagrams))
	for k, d := range from.diagrams {
		nodes := make([]DiagramNode, len(d.Nodes))
		for n, node := range d.Nodes {
			var files []int
			for _, i := range node.Files {
				f := from.snap.File(i)
				if j, ok := to.paths.place(f.Path(), f.NewPath, f.OldPath); ok {
					files = appendNew(files, j)
				}
			}
			node.Files = files
			nodes[n] = node
		}
		d.Nodes = nodes
		out[k] = d
	}
	return out
}

// appendNew appends i unless files holds it: two paths can place on one file.
func appendNew(files []int, i int) []int {
	if slices.Contains(files, i) {
		return files
	}
	return append(files, i)
}
