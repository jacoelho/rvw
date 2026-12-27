// Package outline compares the declarations of one file pair. A parser supplies each side's symbols;
// the rules for pairing and comparing them are the same for every language.
package outline

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"sync"
)

// Span is an inclusive physical line range.
type Span struct{ Start, End int }

// Location is where a declaration is on one side of the file.
type Location struct {
	// Look lists where to look for the declaration's own changes, in order of preference.
	Look []Span
	Line int // of its name
}

// Symbol is one declaration. Source is only compared, so a digest may stand for a part of it.
// Qualifier tells apart declarations of one name, such as two impl blocks of a type.
type Symbol struct {
	Name, Kind, Qualifier string
	Source                []byte
	Location
}

// Side is one version of the file. Only a nil Data means the file is absent.
type Side struct {
	// Parse returns the declarations in source order.
	Parse func(data []byte) ([]Symbol, error)
	Data  []byte
}

// Change is an edited declaration, or an unpaired one when only one side is set.
type Change struct {
	Old, New *Location
	Name     string
}

const (
	// maxChanges is the most entries a Diff retains.
	maxChanges = 500
	// maxNamesBytes is the most text that all names in a Diff have together. It leaves 128 bytes for the
	// rest of each entry within the 256 KiB that REQ-PERF-002 lets a Diff retain.
	maxNamesBytes = 256<<10 - 128*maxChanges
)

// Diff retains at most maxChanges entries and maxNamesBytes of names, in source order.
type Diff struct {
	Changes []Change
	Omitted int
}

// Compare parses each present side once and compares their symbols.
func Compare(ctx context.Context, old, head Side) (Diff, error) {
	if err := ctx.Err(); err != nil {
		return Diff{}, err
	}
	var before, after []Symbol
	var oldErr, newErr error
	var parsing sync.WaitGroup
	if old.Data != nil {
		parsing.Go(func() { before, oldErr = old.Parse(old.Data) })
	}
	if head.Data != nil && ctx.Err() == nil {
		after, newErr = head.Parse(head.Data)
	}
	parsing.Wait()
	if err := ctx.Err(); err != nil {
		return Diff{}, err
	}
	if oldErr != nil {
		return Diff{}, fmt.Errorf("old side: %w", oldErr)
	}
	if newErr != nil {
		return Diff{}, fmt.Errorf("new side: %w", newErr)
	}
	return compare(before, after), nil
}

// Unpaired old locations merge by physical line with the new file's declarations.
func compare(before, after []Symbol) Diff {
	var out Diff
	names := 0
	p := pair(before, after)
	for i, j := 0, 0; i < len(before) || j < len(after); {
		var change Change
		if j == len(after) || i < len(before) && before[i].Line <= after[j].Line {
			if s := &before[i]; p.old[i] == unpaired {
				change = Change{Name: s.Name, Old: &s.Location}
			}
			i++
		} else {
			s := &after[j]
			if p.head[j] == unpaired {
				change = Change{Name: s.Name, New: &s.Location}
			} else if old := &before[p.head[j]]; old.Kind != s.Kind || !bytes.Equal(old.Source, s.Source) {
				change = Change{Name: s.Name, Old: &old.Location, New: &s.Location}
			}
			j++
		}
		if change.Name == "" {
			continue
		}
		if len(out.Changes) == maxChanges || names+len(change.Name) > maxNamesBytes {
			out.Omitted++
			continue
		}
		names += len(change.Name)
		out.Changes = append(out.Changes, change)
	}
	return out
}

const unpaired = -1

// pairing holds, for each symbol of a side, the index of its partner on the other side.
type pairing struct{ old, head []int }

func pair(before, after []Symbol) pairing {
	p := pairing{
		old:  slices.Repeat([]int{unpaired}, len(before)),
		head: slices.Repeat([]int{unpaired}, len(after)),
	}
	byName := func(s *Symbol) string { return s.Name }
	byQualifier := func(s *Symbol) string { return s.Name + "\x00" + s.Qualifier }
	p.unique(before, after, byName)
	p.unique(before, after, byQualifier)
	p.copies(before, after, byQualifier)
	p.copies(before, after, byName)
	return p
}

// unique pairs the symbols whose key occurs once on each side.
func (p pairing) unique(before, after []Symbol, key func(*Symbol) string) {
	old, head := index(before, key), index(after, key)
	for k, j := range head {
		if i, ok := old[k]; ok && i != repeated && j != repeated && p.old[i] == unpaired && p.head[j] == unpaired {
			p.old[i], p.head[j] = j, i
		}
	}
}

const repeated = -1

// index maps each key to its symbol, or to repeated when it does not name one symbol.
func index(symbols []Symbol, key func(*Symbol) string) map[string]int {
	at := make(map[string]int, len(symbols))
	for i := range symbols {
		k := key(&symbols[i])
		if _, exists := at[k]; exists {
			at[k] = repeated
		} else {
			at[k] = i
		}
	}
	return at
}

// copies pairs the remaining identical symbols by count. Source order selects a representative of
// indistinguishable copies, never a partner for an edit.
func (p pairing) copies(before, after []Symbol, key func(*Symbol) string) {
	type identity struct{ key, kind, source string }
	of := func(s *Symbol) identity { return identity{key(s), s.Kind, string(s.Source)} }
	left := make(map[identity][]int)
	for i := range before {
		if p.old[i] == unpaired {
			id := of(&before[i])
			left[id] = append(left[id], i)
		}
	}
	for j := range after {
		if p.head[j] != unpaired {
			continue
		}
		id := of(&after[j])
		if same := left[id]; len(same) > 0 {
			p.old[same[0]], p.head[j] = j, same[0]
			left[id] = same[1:]
		}
	}
}
