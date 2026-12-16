package interfaces

import (
	"cmp"
	"go/token"
	"go/types"
	"strings"

	"github.com/jacoelho/rvw/internal/iface"
)

func method(obj types.Object) *types.Func {
	if f, ok := obj.(*types.Func); ok && f.Signature().Recv() != nil {
		return f
	}
	return nil
}

func pointerReceiver(f *types.Func) bool {
	_, ok := types.Unalias(f.Signature().Recv().Type()).(*types.Pointer)
	return ok
}

type methodChange struct {
	selector, reason string
	verdict          iface.Verdict
}

const methodAdded = "added"

// apidiff can report the same added selector twice. Only additions to an
// interface that callers could implement carry the breaking verdict.
func (c methodChange) matchesHost(before types.Type) bool {
	if c.reason != methodAdded {
		return true
	}
	if inter, ok := before.Underlying().(*types.Interface); ok {
		for fn := range inter.Methods() {
			if !fn.Exported() {
				return c.verdict == iface.VerdictCompatible
			}
		}
		return c.verdict == iface.VerdictBreaking
	}
	return c.verdict == iface.VerdictCompatible
}

func (c methodChange) direct(a, b *types.Func, old, nw declarations) bool {
	host := owner(cmp.Or(a, b).Signature().Recv().Type())
	before, was := old.named[host].obj.(*types.TypeName)
	_, now := nw.named[host].obj.(*types.TypeName)
	if !was || !now || !c.matchesHost(before.Type()) {
		return false
	}
	switch c.reason {
	case methodAdded, "added unexported method":
		return b != nil && (a == nil || pointerReceiver(a) && !pointerReceiver(b))
	case "removed":
		return a != nil && (b == nil || !pointerReceiver(a) && pointerReceiver(b))
	default:
		return signatureChange(a, b, c.reason)
	}
}

// apidiff reports method signatures without parameter names. Alias targets
// can change even when both printed signatures are identical.
func signatureChange(a, b *types.Func, reason string) bool {
	return a != nil && b != nil && reason == "changed from "+methodSignature(a)+" to "+methodSignature(b)
}

func methodSignature(fn *types.Func) string {
	unnamed := func(tuple *types.Tuple) *types.Tuple {
		var vars []*types.Var
		for v := range tuple.Variables() {
			vars = append(vars, types.NewVar(token.NoPos, nil, "", v.Type()))
		}
		return types.NewTuple(vars...)
	}
	sig := fn.Signature()
	var params []*types.TypeParam
	for p := range sig.TypeParams().TypeParams() {
		params = append(params, types.NewTypeParam(p.Obj(), p.Constraint()))
	}
	typ := types.NewSignatureType(nil, nil, params, unnamed(sig.Params()), unnamed(sig.Results()), sig.Variadic())
	return types.TypeString(typ, types.RelativeTo(fn.Pkg()))
}

func methodName(fn *types.Func) string {
	recv := types.TypeString(fn.Signature().Recv().Type(), types.RelativeTo(fn.Pkg()))
	if strings.HasPrefix(recv, "*") {
		recv = "(" + recv + ")"
	}
	return recv + "." + fn.Name()
}

type selectedMethod struct {
	fn       *types.Func
	key      string
	promoted bool
}

func (ix declarations) selectMethod(typ types.Type, member string) selectedMethod {
	obj, index, _ := types.LookupFieldOrMethod(typ, false, nil, member)
	fn := method(obj)
	if fn == nil {
		return selectedMethod{}
	}
	key := ix.methods[fn.Origin()]
	// Embedded interface methods have a single index even when the declaring
	// receiver is different from the interface whose method set we queried.
	return selectedMethod{fn: fn, key: key, promoted: len(index) > 1 || key != owner(typ)+"."+member}
}

func (s selectedMethod) named(raw string) bool {
	return s.key != "" && methodName(s.fn) == raw
}

func (ix declarations) aliasTarget(n *types.TypeName) string {
	if n.IsAlias() {
		t := types.Unalias(n.Type())
		if p, ok := t.(*types.Pointer); ok {
			t = types.Unalias(p.Elem())
		}
		if named, ok := t.(*types.Named); ok && named.TypeArgs().Len() == 0 && ix.named[named.Obj().Name()].obj == named.Obj() {
			return named.Obj().Name()
		}
	}
	return ""
}

func (c methodChange) promotion(host string, old, nw declarations) subject {
	raw, reason := c.selector, c.reason
	dot := strings.LastIndexByte(raw, '.')
	o, was := old.named[host].obj.(*types.TypeName)
	n, now := nw.named[host].obj.(*types.TypeName)
	if dot < 0 || !was || !now || !c.matchesHost(o.Type()) {
		return subject{}
	}
	if target := old.aliasTarget(o); target != "" && target == nw.aliasTarget(n) {
		return subject{}
	}
	member := raw[dot+1:]
	before, after := o.Type(), n.Type()
	for _, pair := range [][2]types.Type{{before, after}, {types.NewPointer(before), types.NewPointer(after)}} {
		a := old.selectMethod(pair[0], member)
		b := nw.selectMethod(pair[1], member)
		if !a.promoted && !b.promoted && !o.IsAlias() && !n.IsAlias() {
			continue
		}
		s := subject{name: host}
		switch {
		case reason == "removed" && a.named(raw) && b.fn == nil:
			s.observation = host + " lost " + member
			s.cause = changedOrigin(host, member, a.key, old, nw)
		case reason == methodAdded && b.named(raw) && a.fn == nil:
			s.observation = host + " gained " + member
			s.cause = changedOrigin(host, member, b.key, nw, old)
		case matchesSignature(a, b, raw, reason):
			s.observation = host + "." + member + " changed"
			s.cause = signatureCause(a, b)
		default:
			continue
		}
		return s
	}
	return subject{}
}

func matchesSignature(a, b selectedMethod, raw, reason string) bool {
	if a.fn == nil || b.fn == nil {
		return false
	}
	// apidiff identifies a replacement by the old selector, except when
	// a pointer receiver replaces a value receiver.
	reported := a
	if !pointerReceiver(a.fn) && pointerReceiver(b.fn) {
		reported = b
	}
	return reported.named(raw) && signatureChange(a.fn, b.fn, reason)
}

func changedOrigin(host, member, key string, present, missing declarations) string {
	a, b := method(present.named[key].obj), method(missing.named[key].obj)
	if b == nil || pointerReceiver(a) != pointerReceiver(b) {
		return key
	}
	override := host + "." + member
	if method(missing.named[override].obj) != nil && present.named[override].obj == nil {
		return override
	}
	return ""
}

func signatureCause(a, b selectedMethod) string {
	switch {
	case !a.promoted:
		return a.key
	case !b.promoted:
		return b.key
	case a.key != "" && a.key == b.key && methodName(a.fn) == methodName(b.fn) && methodSignature(a.fn.Origin()) != methodSignature(b.fn.Origin()):
		return a.key
	default:
		return ""
	}
}
