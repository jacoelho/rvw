package interfaces

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"path/filepath"
	"slices"

	"golang.org/x/tools/go/packages"

	"github.com/jacoelho/rvw/internal/iface"
	"github.com/jacoelho/rvw/internal/source"
)

type declaration struct {
	obj  types.Object
	site *iface.Site
}

type declarations struct {
	named    map[string]declaration
	subjects map[string]string
	fields   map[*types.Var]string
	methods  map[*types.Func]string
}

func index(p *packages.Package, dir string) declarations {
	var ix declarations
	if p == nil {
		return ix
	}
	ix.named = map[string]declaration{}
	ix.subjects = map[string]string{}
	ix.fields = map[*types.Var]string{}
	ix.methods = map[*types.Func]string{}
	for _, f := range p.Syntax {
		for _, d := range f.Decls {
			switch decl := d.(type) {
			case *ast.FuncDecl:
				obj, ok := p.TypesInfo.Defs[decl.Name].(*types.Func)
				if !ok {
					continue
				}
				name := obj.Name()
				if recv := obj.Signature().Recv(); recv != nil {
					name = owner(recv.Type()) + "." + name
				}
				ix.add(name, obj, site(p, dir, decl.Pos(), decl.Type.End()))
			case *ast.GenDecl:
				for _, spec := range decl.Specs {
					span := site(p, dir, spec.Pos(), spec.End())
					if len(decl.Specs) == 1 && !decl.Lparen.IsValid() {
						span = site(p, dir, decl.Pos(), decl.End())
					}
					switch s := spec.(type) {
					case *ast.TypeSpec:
						ix.add(s.Name.Name, p.TypesInfo.Defs[s.Name], span)
						ix.members(p, s, dir)
					case *ast.ValueSpec:
						for _, name := range s.Names {
							ix.add(name.Name, p.TypesInfo.Defs[name], span)
						}
					}
				}
			}
		}
	}
	return ix
}

func owner(t types.Type) string {
	if ptr, ok := types.Unalias(t).(*types.Pointer); ok {
		t = ptr.Elem()
	}
	if n, ok := types.Unalias(t).(*types.Named); ok {
		return n.Obj().Name()
	}
	return ""
}

func (ix declarations) members(p *packages.Package, s *ast.TypeSpec, dir string) {
	var list *ast.FieldList
	switch t := s.Type.(type) {
	case *ast.StructType:
		list = t.Fields
	case *ast.InterfaceType:
		list = t.Methods
	default:
		return
	}
	for _, field := range list.List {
		span := site(p, dir, field.Pos(), field.End())
		for _, id := range field.Names {
			ix.add(s.Name.Name+"."+id.Name, p.TypesInfo.Defs[id], span)
		}
		if len(field.Names) == 0 {
			ast.Inspect(field.Type, func(n ast.Node) bool {
				id, ok := n.(*ast.Ident)
				if ok && p.TypesInfo.Defs[id] != nil {
					ix.add(s.Name.Name+"."+id.Name, p.TypesInfo.Defs[id], span)
				}
				return true
			})
		}
	}
}

func (ix declarations) add(name string, obj types.Object, span *iface.Site) {
	if obj == nil || obj.Name() == "_" || !obj.Exported() && !token.IsExported(name) {
		return
	}
	ix.named[name] = declaration{obj: obj, site: span}
	ix.subjects[name] = name
	if fn := method(obj); fn != nil {
		ix.methods[fn] = name
		ix.subjects[methodName(fn)] = name
	}
	if field, ok := obj.(*types.Var); ok && field.IsField() {
		ix.fields[field] = name
	}
}

func site(p *packages.Package, dir string, start, end token.Pos) *iface.Site {
	from, to := p.Fset.PositionFor(start, false), p.Fset.PositionFor(end, false)
	rel, err := filepath.Rel(dir, from.Filename)
	if err != nil || !filepath.IsLocal(rel) {
		return nil
	}
	return &iface.Site{Path: filepath.ToSlash(rel), Lines: source.LineRange{Start: from.Line, End: to.Line}}
}

type declarationKind string

const (
	functionDecl declarationKind = "function"
	methodDecl   declarationKind = "method"
	typeDecl     declarationKind = "type"
	aliasDecl    declarationKind = "alias"
	variableDecl declarationKind = "variable"
	fieldDecl    declarationKind = "field"
	constantDecl declarationKind = "constant"
)

type facts struct {
	kind                         declarationKind
	receiver, typ, value         string
	params, results, constraints []string
	variadic                     bool
}

func describe(obj types.Object) facts {
	printType := func(t types.Type) string {
		return types.TypeString(t, types.RelativeTo(obj.Pkg()))
	}
	var f facts
	var params *types.TypeParamList
	switch o := obj.(type) {
	case *types.Func:
		sig := o.Signature()
		f.kind = functionDecl
		if recv := sig.Recv(); recv != nil {
			f.kind = methodDecl
			f.receiver = printType(recv.Type())
		}
		params = sig.TypeParams()
		f.variadic = sig.Variadic()
		for v := range sig.Params().Variables() {
			f.params = append(f.params, printType(v.Type()))
		}
		for v := range sig.Results().Variables() {
			f.results = append(f.results, printType(v.Type()))
		}
	case *types.TypeName:
		f.kind = typeDecl
		switch typ := o.Type().(type) {
		case *types.Named:
			params = typ.TypeParams()
		case *types.Alias:
			f.kind = aliasDecl
			f.typ = printType(typ.Rhs())
			params = typ.TypeParams()
		}
	case *types.Var:
		f.kind = variableDecl
		if o.IsField() {
			f.kind = fieldDecl
		}
		f.typ = printType(o.Type())
	case *types.Const:
		f.kind = constantDecl
		f.typ = printType(o.Type())
		f.value = o.Val().ExactString()
	}
	for t := range params.TypeParams() {
		f.constraints = append(f.constraints, printType(t.Constraint()))
	}
	return f
}

func differences(a, b facts) []string {
	var changes []string
	if a.kind != b.kind {
		return []string{fmt.Sprintf("Declaration kind changed from %s to %s", a.kind, b.kind)}
	}
	if a.receiver != b.receiver {
		changes = append(changes, "Receiver changed from "+a.receiver+" to "+b.receiver)
	}
	if a.typ != b.typ {
		changes = append(changes, fmt.Sprintf("%s type changed from %s to %s", a.kind, a.typ, b.typ))
	}
	if a.value != b.value {
		changes = append(changes, "Constant value changed from "+a.value+" to "+b.value)
	}
	if a.variadic != b.variadic {
		changes = append(changes, "Variadic parameter changed")
	}
	changes = append(changes, tupleDiff(constraintPart, a.constraints, b.constraints)...)
	changes = append(changes, tupleDiff(parameterPart, a.params, b.params)...)
	return append(changes, tupleDiff(resultPart, a.results, b.results)...)
}

type signaturePart string

const (
	constraintPart signaturePart = "Type parameter constraint"
	parameterPart  signaturePart = "Parameter"
	resultPart     signaturePart = "Result"
)

func tupleDiff(label signaturePart, a, b []string) []string {
	if slices.Equal(a, b) {
		return nil
	}
	if len(a) != len(b) {
		return []string{fmt.Sprintf("%s count changed from %d to %d", label, len(a), len(b))}
	}
	var changes []string
	for i, v := range a {
		if v != b[i] {
			changes = append(changes, fmt.Sprintf("%s %d changed from %s to %s", label, i+1, v, b[i]))
		}
	}
	return changes
}
