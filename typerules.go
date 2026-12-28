package main

import (
	"go/ast"
	"go/types"
	"regexp"
	"strings"
)

// A type's rule holds for every T an entry receives, so two things break it:
// a T that gets out by a way no entry answers for, and state two T share.

// boxed is what a package puts into interfaces, and what it panics with.
type boxed struct{ into, panics []types.Type }

// boxedTypes walks every place where Go turns a value into an interface.
func boxedTypes(ti *typeIndex) boxed {
	var out boxed
	if ti == nil || ti.goInfo == nil {
		return out
	}
	info := ti.goInfo
	put := func(dst types.Type, e ast.Expr) {
		if dst == nil || e == nil {
			return
		}
		src := info.TypeOf(e)
		if src != nil && types.IsInterface(dst) && !types.IsInterface(src) {
			out.into = append(out.into, src)
		}
	}
	// puts gives each expression, or each value of the one call, its place.
	puts := func(dst func(int) types.Type, es []ast.Expr) {
		if len(es) == 1 {
			if tup, ok := info.TypeOf(es[0]).(*types.Tuple); ok {
				for i := 0; i < tup.Len(); i++ {
					if d := dst(i); d != nil && types.IsInterface(d) && !types.IsInterface(tup.At(i).Type()) {
						out.into = append(out.into, tup.At(i).Type())
					}
				}
				return
			}
		}
		for i, e := range es {
			put(dst(i), e)
		}
	}
	var walk func(n ast.Node, res *types.Tuple)
	walk = func(n ast.Node, res *types.Tuple) {
		ast.Inspect(n, func(m ast.Node) bool {
			switch x := m.(type) {
			case *ast.FuncLit:
				if sig, ok := info.TypeOf(x).(*types.Signature); ok && m != n {
					walk(x.Body, sig.Results())
					return false
				}
			case *ast.ReturnStmt:
				if res != nil {
					puts(func(i int) types.Type { return tupleAt(res, i) }, x.Results)
				}
			case *ast.AssignStmt:
				puts(func(i int) types.Type { return typeOfAt(info, x.Lhs, i) }, x.Rhs)
				for _, l := range x.Lhs {
					if ix, ok := l.(*ast.IndexExpr); ok {
						if m, ok := underlying(info.TypeOf(ix.X)).(*types.Map); ok {
							put(m.Key(), ix.Index)
						}
					}
				}
			case *ast.ValueSpec:
				if x.Type != nil {
					puts(func(int) types.Type { return info.TypeOf(x.Type) }, x.Values)
				}
			case *ast.RangeStmt:
				out.into = append(out.into, rangedInto(info, x)...)
			case *ast.CompositeLit:
				putElems(info, x, put)
			case *ast.CallExpr:
				if len(x.Args) == 0 {
					return true
				}
				if tv := info.Types[x.Fun]; tv.IsType() {
					put(tv.Type, x.Args[0])
					return true
				}
				if id, ok := ast.Unparen(x.Fun).(*ast.Ident); ok {
					if b, ok := info.Uses[id].(*types.Builtin); ok {
						switch b.Name() {
						case "panic":
							out.panics = append(out.panics, info.TypeOf(x.Args[0]))
						case "append":
							if s, ok := underlying(info.TypeOf(x.Args[0])).(*types.Slice); ok && !x.Ellipsis.IsValid() {
								for _, a := range x.Args[1:] {
									put(s.Elem(), a)
								}
							}
						}
						return true
					}
				}
				sig, ok := underlying(info.TypeOf(x.Fun)).(*types.Signature)
				if !ok {
					return true
				}
				puts(func(i int) types.Type { return paramAt(sig, i, x.Ellipsis.IsValid()) }, x.Args)
			}
			return true
		})
	}
	for _, f := range ti.goFiles {
		for _, d := range f.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok && fd.Body != nil {
				if o := info.Defs[fd.Name]; o != nil {
					if sig, ok := o.Type().(*types.Signature); ok {
						walk(fd.Body, sig.Results())
						continue
					}
				}
			}
			walk(d, nil)
		}
	}
	return out
}

func underlying(typ types.Type) types.Type {
	if typ == nil {
		return nil
	}
	return typ.Underlying()
}

func tupleAt(t *types.Tuple, i int) types.Type {
	if t == nil || i >= t.Len() {
		return nil
	}
	return t.At(i).Type()
}

func typeOfAt(info *types.Info, es []ast.Expr, i int) types.Type {
	if i >= len(es) {
		return nil
	}
	return info.TypeOf(es[i])
}

// paramAt is what argument i is taken as; spread is a call written f(xs...).
func paramAt(sig *types.Signature, i int, spread bool) types.Type {
	last := sig.Params().Len() - 1
	if sig.Variadic() && i >= last && !spread {
		if s, ok := sig.Params().At(last).Type().Underlying().(*types.Slice); ok {
			return s.Elem()
		}
	}
	return tupleAt(sig.Params(), i)
}

// rangedInto is what a range statement puts into variables declared before.
func rangedInto(info *types.Info, x *ast.RangeStmt) []types.Type {
	var k, v types.Type
	switch u := underlying(info.TypeOf(x.X)).(type) {
	case *types.Map:
		k, v = u.Key(), u.Elem()
	case *types.Slice:
		v = u.Elem()
	case *types.Array:
		v = u.Elem()
	case *types.Pointer:
		if a, ok := u.Elem().Underlying().(*types.Array); ok {
			v = a.Elem()
		}
	}
	var out []types.Type
	for _, p := range []struct {
		e   ast.Expr
		typ types.Type
	}{{x.Key, k}, {x.Value, v}} {
		if p.e == nil || p.typ == nil {
			continue
		}
		if d := info.TypeOf(p.e); d != nil && types.IsInterface(d) && !types.IsInterface(p.typ) {
			out = append(out, p.typ)
		}
	}
	return out
}

func putElems(info *types.Info, x *ast.CompositeLit, put func(types.Type, ast.Expr)) {
	typ := underlying(info.TypeOf(x))
	if p, ok := typ.(*types.Pointer); ok {
		typ = p.Elem().Underlying()
	}
	for i, e := range x.Elts {
		kv, keyed := e.(*ast.KeyValueExpr)
		switch u := typ.(type) {
		case *types.Struct:
			if !keyed {
				if i < u.NumFields() {
					put(u.Field(i).Type(), e)
				}
				continue
			}
			if id, ok := kv.Key.(*ast.Ident); ok {
				if f := fieldNamed(u, id.Name); f != nil {
					put(f.Type(), kv.Value)
				}
			}
		case *types.Map:
			if keyed {
				put(u.Key(), kv.Key)
				put(u.Elem(), kv.Value)
			}
		case *types.Slice, *types.Array:
			elem := typ.(interface{ Elem() types.Type }).Elem()
			if keyed {
				e = kv.Value
			}
			put(elem, e)
		}
	}
}

// boxes: the package puts a T, or something that reaches one, into an interface.
func (t *translator) boxes(typ string, cands []types.Type) bool {
	if t.tinv.boxed == nil {
		b := boxedTypes(t.ti)
		t.tinv.boxed = &b
	}
	for _, b := range t.tinv.boxed.into {
		if t.typeReaches(typ, b, cands, map[*types.Named]bool{}, map[*types.Interface]bool{}) {
			return true
		}
	}
	return false
}

// holdsForeign: outside code reads a T out of a value of typ through a type of
// another package that keeps it in an interface (an avl.Tree, a struct{ V any }).
func (t *translator) holdsForeign(typ string, h types.Type, cands []types.Type) bool {
	return typeReaches(h, t.ti.pkg, func(u types.Type) bool {
		n, ok := types.Unalias(u).(*types.Named)
		return ok && n.Obj().Pkg() != nil && n.Obj().Pkg() != t.ti.pkg &&
			!isRealmType(n) && !isRuntimeRealmType(n) && holdsType(n, func(v types.Type) bool {
			return types.IsInterface(v) && !isRealmType(v) && !isRuntimeRealmType(v)
		})
	}) && t.boxes(typ, cands)
}

// panicsWith is a type the package panics with that may be or hold a T: whoever
// recovers has it, and no entry answers for it.
func (t *translator) panicsWith(typ string, cands []types.Type) string {
	t.boxes(typ, cands) // fills t.tinv.boxed
	for _, h := range t.tinv.boxed.panics {
		if h == nil {
			continue
		}
		held := t.typeReaches(typ, h, cands, map[*types.Named]bool{}, map[*types.Interface]bool{})
		if types.IsInterface(h) {
			held = held && t.boxes(typ, cands)
		}
		if held || t.holdsForeign(typ, h, cands) {
			return t.shortType(h)
		}
	}
	return ""
}

var binderPath = regexp.MustCompile(`^(?:\s*\.\s*[A-Za-z_]\w*)+`)
var nilTest = regexp.MustCompile(`^\s*[!=]=\s*nil\b`)

// sharedRead is the part of T that clause reads the inside of: outside code
// copies a T (`c := *x`), and the copy shares that and no other field.
func (t *translator) sharedRead(inv typeInv) string {
	o := t.ti.pkg.Scope().Lookup(inv.typ)
	if o == nil {
		return ""
	}
	s := blankStrings(inv.clause)
	for _, m := range reWord(inv.binder).FindAllStringIndex(s, -1) {
		if strings.HasSuffix(strings.TrimSpace(s[:m[0]]), ".") {
			continue // another value's field of that name
		}
		path := binderPath.FindString(s[m[1]:])
		rest, before := s[m[1]+len(path):], strings.TrimSpace(s[:m[0]])
		name := inv.binder + strings.Join(strings.Fields(path), "")
		typ, through := o.Type(), false
		for _, f := range strings.FieldsFunc(path, func(r rune) bool { return r == '.' || r == ' ' || r == '\t' }) {
			if p, ok := typ.Underlying().(*types.Pointer); ok {
				typ, through = p.Elem(), true
			}
			st, _ := typ.Underlying().(*types.Struct)
			if st == nil || fieldNamed(st, f) == nil {
				break // a method of the value so far, or a promoted field
			}
			v := fieldNamed(st, f)
			typ = v.Type()
		}
		_, isSlice := typ.Underlying().(*types.Slice)
		head := isSlice && strings.HasPrefix(strings.TrimSpace(rest), ")") &&
			(strings.HasSuffix(before, "len(") || strings.HasSuffix(before, "cap("))
		if through || pointsOut(typ) && !head && (!nilTest.MatchString(rest) || strings.HasSuffix(before, "*")) {
			if path == "" && nilTest.MatchString(rest) {
				continue
			}
			return name
		}
	}
	return ""
}

// pointsOut: copying a value of typ leaves two values sharing something that
// can change. An avl.Tree by value is not one: it copies a node to change it.
func pointsOut(typ types.Type) bool {
	typ = types.Unalias(typ)
	if n, ok := typ.(*types.Named); ok && isAvlTree(n) {
		return false
	}
	switch u := typ.Underlying().(type) {
	case *types.Basic:
		return false
	case *types.Array:
		return pointsOut(u.Elem())
	case *types.Struct:
		for i := 0; i < u.NumFields(); i++ {
			if pointsOut(u.Field(i).Type()) {
				return true
			}
		}
		return false
	}
	return true
}

// blankStrings replaces what quotes hold by spaces, so names in it are not read.
func blankStrings(s string) string {
	b := []byte(s)
	for i := 0; i < len(s); i++ {
		if c := s[i]; c == '"' || c == '\'' || c == '`' {
			end := scanQuoted(s, i)
			for j := i + 1; j < end-1; j++ {
				b[j] = ' '
			}
			i = end - 1
		}
	}
	return string(b)
}
