package interfaces

import (
	"go/token"
	"go/types"
	"maps"
	"slices"
	"strings"

	"golang.org/x/exp/apidiff"

	"github.com/jacoelho/rvw/internal/iface"
)

type subject struct {
	name, cause, observation string
}

type finding struct {
	cause      string
	row        iface.Extracted
	bytes      int64
	unresolved bool
}

type groupStatus uint8

const (
	grouped groupStatus = iota
	pageOverflow
	reportOverflow
)

func located(name string, old, nw declarations) bool {
	a, b := old.named[name], nw.named[name]
	return (a.site != nil || b.site != nil) && (a.obj == nil || a.site != nil) && (b.obj == nil || b.site != nil)
}

func group(pkg string, report apidiff.Report, old, nw declarations) ([]iface.Extracted, groupStatus) {
	named := map[string]*finding{}
	var diagnostics []iface.Extracted
	var total int64
	for _, change := range report.Changes {
		raw, msg, ok := strings.Cut(change.Message, ": ")
		if int64(len(change.Message)) > iface.MaxRowBytes {
			return nil, pageOverflow
		}
		verdict := iface.VerdictCompatible
		if !change.Compatible {
			verdict = iface.VerdictBreaking
		}
		s := resolve(raw, msg, verdict, old, nw)
		if !ok || !located(s.name, old, nw) {
			total += int64(len(pkg) + len(change.Message))
			diagnostics = append(diagnostics, iface.Extracted{Package: pkg, Verdict: verdict, Messages: []string{change.Message}})
		} else {
			f := named[s.name]
			if f == nil {
				before, after := old.named[s.name], nw.named[s.name]
				row := iface.Extracted{Package: pkg, Name: s.name, Old: before.site, New: after.site, Verdict: verdict, Status: iface.StatusOf(before.obj != nil, after.obj != nil)}
				f = &finding{row: row, bytes: int64(len(pkg) + len(s.name))}
				if row.Status == iface.Modified {
					f.row.Messages = differences(describe(before.obj), describe(after.obj))
					for _, m := range f.row.Messages {
						f.bytes += int64(len(m))
					}
				}
				total += f.bytes
				named[s.name] = f
			}
			f.add(s, change, msg, old, nw)
			n := int64(len(f.row.Messages[len(f.row.Messages)-1]))
			f.bytes += n
			total += n
			if f.bytes > iface.MaxRowBytes {
				return nil, pageOverflow
			}
		}
		if total > iface.MaxReportBytes {
			return nil, reportOverflow
		}
		if len(named)+len(diagnostics) > iface.MaxDerived {
			break
		}
	}
	rows := make([]iface.Extracted, 0, len(named)+len(diagnostics))
	for _, name := range slices.Sorted(maps.Keys(named)) {
		rows = append(rows, named[name].row)
	}
	return append(rows, diagnostics...), grouped
}

func (f *finding) add(s subject, c apidiff.Change, msg string, old, nw declarations) {
	if !c.Compatible {
		f.row.Verdict = iface.VerdictBreaking
	}
	if s.observation != "" {
		msg = s.observation + " · " + c.Message
		if f.unresolved || !located(s.cause, old, nw) || f.cause != "" && f.cause != s.cause {
			f.unresolved = true
			f.row.OldCause, f.row.NewCause = nil, nil
			msg += " · cause unresolved"
		} else {
			f.cause = s.cause
			f.row.OldCause = old.named[s.cause].site
			f.row.NewCause = nw.named[s.cause].site
		}
	}
	f.row.Messages = append(f.row.Messages, msg)
}

func resolve(raw, reason string, verdict iface.Verdict, old, nw declarations) subject {
	base, host, explicit := strings.Cut(raw, ", method set of ")
	name := old.subjects[base]
	if name == "" {
		name = nw.subjects[base]
	} else if other := nw.subjects[base]; other != "" && other != name {
		return subject{}
	}
	if !explicit && name == "" && !strings.Contains(base, "[") {
		return promotedField(base, old, nw)
	}
	a, b := method(old.named[name].obj), method(nw.named[name].obj)
	change := methodChange{base, reason, verdict}
	if !explicit && token.IsExported(name) && (a == nil && b == nil || change.direct(a, b, old, nw)) {
		return subject{name: name}
	}
	if explicit {
		host = strings.TrimPrefix(host, "*")
		if old.named[host].obj == nil || nw.named[host].obj == nil || !token.IsExported(host) {
			return subject{}
		}
		if promoted := change.promotion(host, old, nw); promoted.name != "" {
			return promoted
		}
		return subject{name: host, observation: "Method set changed"}
	}
	if name != "" && a == nil && b == nil {
		return subject{}
	}
	var match subject
	for candidate, decl := range old.named {
		if _, ok := decl.obj.(*types.TypeName); !ok || !decl.obj.Exported() {
			continue
		}
		if promoted := change.promotion(candidate, old, nw); promoted.name != "" {
			if match.name != "" {
				return subject{}
			}
			match = promoted
		}
	}
	return match
}

// apidiff names a selectable field on its host, including when no field with
// that name is declared there. Resolve the selector separately in each load.
func promotedField(raw string, old, nw declarations) subject {
	host, member, ok := strings.Cut(raw, ".")
	if !ok || !token.IsExported(host) || !token.IsExported(member) {
		return subject{}
	}
	a, wasType := old.named[host].obj.(*types.TypeName)
	b, isType := nw.named[host].obj.(*types.TypeName)
	if !wasType || !isType {
		return subject{}
	}
	before := promotedFieldOrigin(a, member)
	after := promotedFieldOrigin(b, member)
	s := subject{name: host}
	switch {
	case before == nil && after == nil:
		return subject{}
	case after == nil:
		s.observation = host + " lost " + member
		if key := old.fields[before]; nw.named[key].obj == nil {
			s.cause = key
		}
	case before == nil:
		s.observation = host + " gained " + member
		if key := nw.fields[after]; old.named[key].obj == nil {
			s.cause = key
		}
	default:
		s.observation = raw + " changed"
		key := old.fields[before]
		if key == nw.fields[after] && describe(before).typ != describe(after).typ {
			s.cause = key
		}
	}
	return s
}

func promotedFieldOrigin(host *types.TypeName, member string) *types.Var {
	obj, path, _ := types.LookupFieldOrMethod(host.Type(), false, nil, member)
	if v, ok := obj.(*types.Var); ok && v.IsField() && len(path) > 1 {
		return v.Origin()
	}
	return nil
}
