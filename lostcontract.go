package main

// A function value bound to a contract, by `// @ requires f is C` or by a
// `// @ slot C`, is checked against C where it is called. As a plain value it
// would be called with nothing checked, so it may only go where C goes too,
// unless a call through C has nothing to check and leaves our state alone.

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"maps"
	"slices"
	"strings"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
)

// refuseLostContracts refuses each use of a bound value as a plain one.
func (t *translator) refuseLostContracts() {
	if t.ti == nil || t.ti.goInfo == nil || t.ti.goFset == nil {
		return
	}
	bound := t.boundVars()
	if len(bound) == 0 {
		return
	}
	t.refuseBareTwins()
	for _, f := range t.ti.goFiles {
		var above []ast.Node
		ast.Inspect(f, func(n ast.Node) bool {
			if n == nil {
				above = above[:len(above)-1]
				return true
			}
			above = append(above, n)
			id, ok := n.(*ast.Ident)
			if !ok {
				return true
			}
			v, _ := t.ti.goInfo.Uses[id].(*types.Var)
			c := bound[v]
			if owed, known := t.contractOwed[c]; v == nil || c == "" || known && !owed || t.keepsContract(above, bound) {
				return true
			}
			p := t.ti.goFset.Position(id.Pos())
			at := gnolang.Pos{Line: p.Line, Column: p.Column}
			t.errorf(gnolang.Span{Pos: at, End: at}, "unsupported: %s is bound to %s, and here it becomes a plain value, whose calls nobody checks against %s: call it, or hand it on where %s is asked for", id.Name, c, c, c)
			return true
		})
	}
}

// refuseBareTwins refuses a struct type in use with the fields of one that has
// a slot, where that field has no slot: a value of the one becomes the other by
// raw(*s), or unwritten where one type has no name, and loses the contract.
func (t *translator) refuseBareTwins() {
	type slot struct {
		owner types.Type
		at    int
		c     string
	}
	var slots []slot
	for _, name := range t.ti.pkg.Scope().Names() {
		tn, ok := t.ti.pkg.Scope().Lookup(name).(*types.TypeName)
		if !ok || tn.IsAlias() {
			continue
		}
		if st, ok := typeUnder(tn.Type()).(*types.Struct); ok {
			for i := range st.NumFields() {
				c := t.slotFields[t.typeNameOf(tn.Type())+"_"+st.Field(i).Name()]
				if owed, known := t.contractOwed[c]; c != "" && (owed || !known) {
					slots = append(slots, slot{tn.Type(), i, c})
				}
			}
		}
	}
	if len(slots) == 0 {
		return
	}
	first := map[types.Type]token.Pos{} // each struct type, where it is first seen
	note := func(at token.Pos, typ types.Type) {
		eachTypeIn(typ, func(in types.Type) {
			if _, ok := typeUnder(in).(*types.Struct); ok && (first[in] == token.NoPos || at < first[in]) {
				first[in] = at
			}
		})
	}
	declared := map[ast.Expr]bool{} // the struct{...} of `type box struct{...}` is box itself
	for _, f := range t.ti.goFiles {
		ast.Inspect(f, func(n ast.Node) bool {
			if s, ok := n.(*ast.TypeSpec); ok {
				declared[s.Type] = true
			}
			return true
		})
	}
	for e, tv := range t.ti.goInfo.Types {
		if !declared[e] {
			note(e.Pos(), tv.Type)
		}
	}
	for id, o := range t.ti.goInfo.Defs {
		if o != nil {
			note(id.Pos(), o.Type())
		}
	}
	at := map[token.Pos]string{}
	for typ, pos := range first {
		st := typeUnder(typ).(*types.Struct)
		for _, s := range slots {
			f := st.NumFields() > s.at && types.IdenticalIgnoreTags(st, typeUnder(s.owner)) && !types.Identical(typ, s.owner)
			if f && t.slotFields[t.typeNameOf(typ)+"_"+st.Field(s.at).Name()] != s.c {
				at[pos] = fmt.Sprintf("unsupported: %s has the fields of %s, whose %s is bound to %s, and a value of the one can become the other, where nobody checks a call of %s against %s: write `// @ slot %s` above that field too, or let the types differ",
					t.shortType(typ), t.shortType(s.owner), st.Field(s.at).Name(), s.c, st.Field(s.at).Name(), s.c, s.c)
			}
		}
	}
	for _, pos := range slices.Sorted(maps.Keys(at)) {
		p := t.ti.goFset.Position(pos)
		g := gnolang.Pos{Line: p.Line, Column: p.Column}
		t.errorf(gnolang.Span{Pos: g, End: g}, "%s", at[pos])
	}
}

// eachTypeIn runs f on typ and on every type written in it.
func eachTypeIn(typ types.Type, f func(types.Type)) {
	seen := map[types.Type]bool{}
	var in func(types.Type)
	in = func(typ types.Type) {
		if typ == nil || seen[typ] {
			return
		}
		seen[typ] = true
		f(typ)
		switch x := typ.(type) {
		case *types.Named:
			if st, ok := x.Underlying().(*types.Struct); ok { // its fields: the struct itself is x
				for i := range st.NumFields() {
					in(st.Field(i).Type())
				}
				return
			}
			in(x.Underlying())
		case *types.Alias:
			in(types.Unalias(x))
		case *types.Pointer:
			in(x.Elem())
		case *types.Slice:
			in(x.Elem())
		case *types.Array:
			in(x.Elem())
		case *types.Map:
			in(x.Key())
			in(x.Elem())
		case *types.Struct:
			for i := range x.NumFields() {
				in(x.Field(i).Type())
			}
		case *types.Tuple:
			for i := range x.Len() {
				in(x.At(i).Type())
			}
		case *types.Signature:
			in(x.Params())
			in(x.Results())
		case *types.Interface:
			for i := range x.NumMethods() {
				in(x.Method(i).Type())
			}
		}
	}
	in(typ)
}

// boundVars is each parameter, field and package variable with a contract.
func (t *translator) boundVars() map[*types.Var]string {
	out := map[*types.Var]string{}
	for fn, u := range t.ti.codeIndexOf().decls {
		if fn.Pkg() != t.ti.pkg || u.sig == nil {
			continue
		}
		for i, c := range t.paramContract[t.viperNameOf(fn)] {
			if i < u.sig.Params().Len() {
				c, _, _ = strings.Cut(c, "(")
				out[u.sig.Params().At(i)] = c
			}
		}
	}
	for g, c := range t.slotGlobals {
		if v, ok := t.ti.pkg.Scope().Lookup(g).(*types.Var); ok {
			out[v] = c
		}
	}
	for _, o := range t.ti.goInfo.Defs {
		tn, ok := o.(*types.TypeName)
		if !ok {
			continue
		}
		if st, ok := typeUnder(tn.Type()).(*types.Struct); ok {
			for i := range st.NumFields() {
				if c := t.slotFields[t.typeNameOf(tn.Type())+"_"+st.Field(i).Name()]; c != "" {
					out[st.Field(i)] = c
				}
			}
		}
	}
	return out
}

// keepsContract: the place of the last node of above, a use of a bound value,
// is a call of it, a test against nil, or one that has a contract itself.
func (t *translator) keepsContract(above []ast.Node, bound map[*types.Var]string) bool {
	i := len(above) - 1
	e := above[i].(ast.Expr)
	for i--; i >= 0; i-- { // out to the whole of x.f and its brackets
		if sel, ok := above[i].(*ast.SelectorExpr); ok && sel.Sel == e {
			e = sel
		} else if p, ok := above[i].(*ast.ParenExpr); ok {
			e = p
		} else {
			break
		}
	}
	if i < 0 {
		return false
	}
	switch x := above[i].(type) {
	case *ast.CallExpr:
		if x.Fun == e {
			return true
		}
		for at, a := range x.Args {
			if a == e {
				return t.asksContract(x, at)
			}
		}
	case *ast.UnaryExpr: // the address of a slot is refused by name
		v := t.varIn(e)
		return v != nil && (v.IsField() || isPkgLevel(v))
	case *ast.BinaryExpr:
		return x.Op == token.EQL || x.Op == token.NEQ // Gno compares a function with nil only
	case *ast.AssignStmt:
		for at, r := range x.Rhs {
			if r == e && len(x.Lhs) == len(x.Rhs) {
				id, ok := x.Lhs[at].(*ast.Ident)
				return ok && id.Name == "_" || bound[t.varIn(x.Lhs[at])] != ""
			}
		}
		return true // what it is set to is checked against the contract
	case *ast.KeyValueExpr:
		if x.Key == e {
			return true // the name of the field
		}
		key, ok := x.Key.(*ast.Ident)
		return ok && bound[t.varIn(key)] != ""
	case *ast.CompositeLit:
		if st, ok := typeUnder(t.ti.typeOfAST(x)).(*types.Struct); ok {
			for at, el := range x.Elts {
				if el == e && at < st.NumFields() {
					return bound[st.Field(at)] != ""
				}
			}
		}
	default:
		unlisted(x, 0) // false: the use is refused
	}
	return false
}

// varIn is the variable or field that e names, or nil.
func (t *translator) varIn(e ast.Expr) *types.Var {
	e = ast.Unparen(e)
	if sel, ok := e.(*ast.SelectorExpr); ok {
		e = sel.Sel
	}
	id, ok := e.(*ast.Ident)
	if !ok {
		return nil
	}
	v, _ := t.ti.objectOf(id).(*types.Var)
	return v
}

// asksContract: the function that call names wants a contract of argument at.
func (t *translator) asksContract(call *ast.CallExpr, at int) bool {
	fn := staticCallee(t.ti.goInfo, call)
	if fn == nil {
		return false
	}
	if t.boundArg[fn.FullName()][at] {
		return true
	}
	return t.paramContract[t.viperNameOf(fn)][at] != ""
}
