package main

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"path/filepath"
)

// A type's rule holds for every T an entry receives, so two things break it:
// a T that gets out by a way no entry answers for, and state two T share.

// boxed is a value put into an interface, a panic's included, or handed to code
// only the run knows.
type boxed struct {
	typ types.Type
	at  ast.Expr
	in  *ast.FuncDecl
	arg bool // an argument of a call, which owes the rule
	loc bool // the start of a local variable
}

// boxedTypes walks every place where the package does either.
func boxedTypes(ti *typeIndex) []boxed {
	var out []boxed
	if ti == nil || ti.goInfo == nil {
		return out
	}
	info := ti.goInfo
	var in *ast.FuncDecl
	arg, loc := false, false
	called := map[ast.Expr]bool{}
	put := func(dst types.Type, e ast.Expr) {
		if dst == nil || e == nil {
			return
		}
		src := info.TypeOf(e)
		if src != nil && types.IsInterface(dst) && !types.IsInterface(src) {
			out = append(out, boxed{src, e, in, arg, loc})
		}
	}
	// puts gives each expression, or each value of the one call, its place.
	puts := func(dst func(int) types.Type, es []ast.Expr) {
		if len(es) == 1 {
			if tup, ok := info.TypeOf(es[0]).(*types.Tuple); ok {
				for i := 0; i < tup.Len(); i++ {
					if d := dst(i); d != nil && types.IsInterface(d) && !types.IsInterface(tup.At(i).Type()) {
						out = append(out, boxed{typ: tup.At(i).Type(), at: es[0]})
					}
				}
				return
			}
		}
		for i, e := range es {
			put(dst(i), e)
		}
	}
	// key gives k its place, for a write to m[k].
	key := func(l ast.Expr) {
		if ix, ok := ast.Unparen(l).(*ast.IndexExpr); ok {
			if m, ok := underlying(info.TypeOf(ix.X)).(*types.Map); ok {
				put(m.Key(), ix.Index)
			}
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
					key(l)
				}
			case *ast.IncDecStmt:
				key(x.X)
			case *ast.ValueSpec:
				if x.Type != nil {
					loc = in != nil
					puts(func(int) types.Type { return info.TypeOf(x.Type) }, x.Values)
					loc = false
				}
			case *ast.RangeStmt:
				for _, typ := range rangedInto(info, x) {
					out = append(out, boxed{typ: typ, at: x.X})
				}
				key(x.Key)
				key(x.Value)
			case *ast.CompositeLit:
				putElems(info, x, put)
			case *ast.SelectorExpr: // x.M as a value keeps x, and its call shows nobody that
				if s := info.Selections[x]; s != nil && s.Kind() == types.MethodVal && !called[x] {
					out = append(out, boxed{typ: info.TypeOf(x.X), at: x})
				}
			case *ast.CallExpr:
				called[ast.Unparen(x.Fun)] = true
				if len(x.Args) == 0 {
					return true
				}
				if tv := info.Types[x.Fun]; tv.IsType() {
					put(tv.Type, x.Args[0])
					return true
				}
				switch ti.builtinAST(x.Fun) {
				case "panic":
					put(types.Universe.Lookup("any").Type(), x.Args[0])
					return true
				case "append":
					if s, ok := underlying(info.TypeOf(x.Args[0])).(*types.Slice); ok && !x.Ellipsis.IsValid() {
						for _, a := range x.Args[1:] {
							put(s.Elem(), a)
						}
					}
					return true
				case "", "len", "cap", "copy", "delete", "print", "println", "make", "new", "recover", "min", "max", "cross", "istypednil", "revive":
				default: // one nobody has looked at keeps what it is given
					for _, a := range x.Args {
						out = append(out, boxed{typ: info.TypeOf(a), at: a})
					}
				}
				sig, ok := underlying(info.TypeOf(x.Fun)).(*types.Signature)
				if !ok || ti.builtinAST(x.Fun) != "" {
					return true
				}
				arg = true
				puts(func(i int) types.Type { return paramAt(sig, i, x.Ellipsis.IsValid()) }, x.Args)
				if ti.dynamicAST(x.Fun) {
					for _, a := range x.Args {
						if typ := info.TypeOf(a); typ != nil && !types.IsInterface(typ) {
							out = append(out, boxed{typ, a, in, true, false})
						}
					}
				}
				arg = false
			case *ast.KeyValueExpr, *ast.FuncDecl, *ast.TypeSwitchStmt:
				// its literal puts it; the call puts it; that takes out of an interface
			default:
				unlisted(x, kBuilds|kWrites|kBinds|kHands) // the parts are visited
			}
			return true
		})
	}
	for _, f := range ti.goFiles {
		for _, d := range f.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok && fd.Body != nil {
				if o := info.Defs[fd.Name]; o != nil {
					if sig, ok := o.Type().(*types.Signature); ok {
						in = fd
						walk(fd.Body, sig.Results())
						in = nil
						continue
					}
				}
			}
			walk(d, nil)
		}
		ast.PreorderStack(f, nil, func(n ast.Node, up []ast.Node) bool {
			e, ok := n.(ast.Expr)
			if !ok || len(up) == 0 || knownPlace(up[len(up)-1]) {
				return true
			}
			if tv := info.Types[e]; tv.IsValue() && !types.IsInterface(tv.Type) {
				out = append(out, boxed{typ: tv.Type, at: e})
			}
			return true
		})
	}
	return out
}

// knownPlace: boxedTypes knows what p does with a value in it. It looks at the
// first row above; what stands in the second does not keep a value as another type.
func knownPlace(p ast.Node) bool {
	switch p.(type) {
	case *ast.ReturnStmt, *ast.AssignStmt, *ast.ValueSpec, *ast.RangeStmt, *ast.CompositeLit, *ast.KeyValueExpr, *ast.CallExpr,
		*ast.ParenExpr, *ast.SelectorExpr, *ast.StarExpr, *ast.UnaryExpr, *ast.BinaryExpr, *ast.IndexExpr, *ast.SliceExpr, *ast.TypeAssertExpr,
		*ast.ExprStmt, *ast.IncDecStmt, *ast.IfStmt, *ast.ForStmt, *ast.SwitchStmt, *ast.CaseClause, *ast.DeferStmt, *ast.ArrayType:
		return true
	default:
		unlisted(p, 0) // false: a value there counts as handed on
	}
	return false
}

// dynamicAST: which function fun is, only the run knows.
func (ti *typeIndex) dynamicAST(fun ast.Expr) bool {
	fun = ast.Unparen(fun)
	if sel, ok := fun.(*ast.SelectorExpr); ok {
		if s := ti.goInfo.Selections[sel]; s != nil {
			return s.Kind() == types.FieldVal || types.IsInterface(s.Recv())
		}
		fun = sel.Sel
	}
	id, ok := fun.(*ast.Ident)
	if !ok {
		return true
	}
	_, static := ti.goInfo.Uses[id].(*types.Func)
	return !static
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

// rangeTypes are the types of a range statement's key and value, nil where the
// key is an int of its own.
func rangeTypes(t types.Type) (k, v types.Type) {
	switch u := underlying(t).(type) {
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
	return k, v
}

// rangedInto is what a range statement puts into interface variables declared
// before it.
func rangedInto(info *types.Info, x *ast.RangeStmt) []types.Type {
	k, v := rangeTypes(info.TypeOf(x.X))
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

// getsOut says how code outside the package may come to hold a T no entry
// answers for, or a value it can turn into one. Outside code is given a T by a
// signature that names it (holderOf) or inside an interface.
func (t *translator) getsOut(inv typeInv, cands []types.Type) string {
	if t.tinv.boxed == nil {
		t.tinv.boxed = append(boxedTypes(t.ti), boxed{})
	}
	for _, b := range t.tinv.boxed {
		if b.typ != nil && t.typeReaches(inv.typ, b.typ, cands, map[*types.Named]bool{}, map[*types.Interface]bool{}) && !t.ti.staysGood(b, inv.typ) {
			return fmt.Sprintf("%s hands on a %s, and the package may write to that %s with no entry answering for it", t.ti.lineOf(b.at), t.shortType(b.typ), inv.typ)
		}
	}
	o := t.ti.pkg.Scope().Lookup(inv.typ)
	if o == nil {
		return ""
	}
	if at := t.ti.twinOf(o); at != nil {
		return fmt.Sprintf("the type at %s has the same fields, and outside code may convert a value of it to a %s", t.ti.lineOf(at), inv.typ)
	}
	if at := t.ti.addressOf(o.Type(), t.ruleReads(o.Type(), inv.binder, inv.clause, true)); at != nil {
		return fmt.Sprintf("%s takes the address of what it reads, and a write there owes nothing", t.ti.lineOf(at))
	}
	return ""
}

// staysGood: the call that takes b owes the rule, and after it the package does
// not write to the T: b is a copy, a parameter only an entry has, or a local
// object nothing else names and nothing mentions again.
func (ti *typeIndex) staysGood(b boxed, name string) bool {
	if !b.arg && !b.loc || b.in == nil {
		return false
	}
	info := ti.goInfo
	inside := func(typ types.Type) bool { return ti.onlyInside(typ, name) }
	if b.arg && inside(b.typ) {
		return true
	}
	id, ok := ast.Unparen(b.at).(*ast.Ident)
	ptr, isPtr := types.Unalias(b.typ).(*types.Pointer)
	if !ok || !isPtr || !inside(ptr.Elem()) {
		return false
	}
	v, _ := info.Uses[id].(*types.Var)
	param := false
	for _, fl := range []*ast.FieldList{b.in.Recv, b.in.Type.Params} {
		for i := 0; fl != nil && i < len(fl.List); i++ {
			for _, n := range fl.List[i].Names {
				param = param || v != nil && info.Defs[n] == v
			}
		}
	}
	if v == nil || param && (b.loc || !b.in.Name.IsExported() || ti.usedHere(info.Defs[b.in.Name])) {
		return false
	}
	good, defined := true, param
	ast.PreorderStack(b.in.Body, nil, func(n ast.Node, up []ast.Node) bool {
		switch x := n.(type) {
		case *ast.TypeAssertExpr:
			good = good && !b.loc
		case *ast.Ident:
			if info.Defs[x] == v {
				as, ok := up[len(up)-1].(*ast.AssignStmt)
				defined = ok && len(as.Lhs) == 1 && len(as.Rhs) == 1 && newObject(as.Rhs[0])
				return true
			}
			if info.Uses[x] != v || x == id {
				good = good && !(x == id && !param && ti.runsAgain(up, v))
				return true
			}
			good = good && ti.fieldOnly(x, up) && (param || x.Pos() < id.Pos() && !ti.runsAgain(up, v))
		case *ast.BranchStmt: // a line above may run again
			good = good && (param || x.Tok != token.GOTO)
		default:
			unlisted(x, 0) // v is met by its name alone, and the parts are visited
		}
		return true
	})
	return good && defined
}

// onlyInside: a value of typ holds each T it has inside itself, not behind a
// pointer, so a copy of it shares none.
func (ti *typeIndex) onlyInside(typ types.Type, name string) bool {
	isT := func(h types.Type) bool { return isDirectNamedType(h, ti.pkg, name) }
	switch u := typ.Underlying().(type) {
	case *types.Struct:
		for i := 0; i < u.NumFields(); i++ {
			if !ti.onlyInside(u.Field(i).Type(), name) {
				return false
			}
		}
		return true
	case *types.Array:
		return ti.onlyInside(u.Elem(), name)
	case *types.Basic:
		return true
	case *types.Interface, *types.Signature:
		return false
	}
	return !holdsType(typ, func(h types.Type) bool {
		switch h.Underlying().(type) {
		case *types.Interface, *types.Signature:
			return true
		}
		return isT(h)
	})
}

// newObject is `&T{…}`.
func newObject(e ast.Expr) bool {
	u, ok := ast.Unparen(e).(*ast.UnaryExpr)
	if !ok || u.Op != token.AND {
		return false
	}
	_, ok = ast.Unparen(u.X).(*ast.CompositeLit)
	return ok
}

// runsAgain: a loop, a label, a defer or a function literal that began after v
// was declared runs what is under up later, or more than once.
func (ti *typeIndex) runsAgain(up []ast.Node, v *types.Var) bool {
	for _, n := range up {
		switch n.(type) {
		case *ast.ForStmt, *ast.RangeStmt, *ast.LabeledStmt, *ast.DeferStmt, *ast.FuncLit:
			if n.Pos() > v.Pos() {
				return true
			}
		case *ast.ReturnStmt: // it ends the body
		default:
			unlisted(n, kLoops|kJumps) // staysGood looks for a goto
		}
	}
	return false
}

// fieldOnly: the mention x reads or writes a field, and gives no address away.
func (ti *typeIndex) fieldOnly(x ast.Expr, up []ast.Node) bool {
	fields := 0
	for i := len(up) - 1; i >= 0; i-- {
		switch p := up[i].(type) {
		case *ast.ParenExpr:
		case *ast.SelectorExpr:
			if s := ti.goInfo.Selections[p]; s == nil || s.Kind() != types.FieldVal {
				return false
			}
			fields++
		case *ast.IndexExpr:
			if p.X != x {
				return fields > 0
			}
		case *ast.UnaryExpr:
			return fields > 0 && p.Op != token.AND
		case *ast.SliceExpr:
			return false
		default:
			return fields > 0
		}
		x = up[i].(ast.Expr)
	}
	return false
}

// usedHere: the package itself names o.
func (ti *typeIndex) usedHere(o types.Object) bool {
	for _, u := range ti.goInfo.Uses {
		if u == o {
			return true
		}
	}
	return false
}

func (ti *typeIndex) lineOf(n ast.Node) string {
	p := ti.goFset.Position(n.Pos())
	return fmt.Sprintf("%s:%d", filepath.Base(p.Filename), p.Line)
}

// twinOf is another type of the package a T converts to and from.
func (ti *typeIndex) twinOf(o types.Object) ast.Node {
	var out ast.Node
	for _, f := range ti.goFiles {
		ast.Inspect(f, func(n ast.Node) bool {
			var typ types.Type
			switch x := n.(type) {
			case *ast.TypeSpec:
				// Outside code cannot get at a type local to a function.
				if d := ti.goInfo.Defs[x.Name]; d == nil || d.Name() == o.Name() || d.Parent() != o.Parent() {
					return false
				}
				typ = ti.goInfo.TypeOf(x.Name)
			case *ast.StructType:
				typ = ti.goInfo.TypeOf(x)
			default:
				unlisted(x, 0) // only a struct of this package has the same hidden fields
			}
			if out == nil && typ != nil && !types.Identical(typ, o.Type()) && types.IdenticalIgnoreTags(typ.Underlying(), o.Type().Underlying()) {
				out = n
			}
			return out == nil
		})
	}
	return out
}

// ruleReads is every field a rule on typ reads through binder: those it names,
// what lies by value inside them, and all of T where the binder stands alone.
// What a function it calls reads is all of T with calls, else left out.
func (t *translator) ruleReads(typ types.Type, binder, clause string, calls bool) map[*types.Var]bool {
	out := map[*types.Var]bool{}
	whole := func(typ types.Type) { allFields(typ, out) }
	isBinder := func(e ast.Expr) *ast.Ident {
		for {
			switch x := e.(type) {
			case *ast.ParenExpr:
				e = x.X
			case *ast.StarExpr:
				e = x.X
			case *ast.Ident:
				if x.Name == binder {
					return x
				}
				return nil
			default:
				return nil
			}
		}
	}
	done := map[*ast.Ident]bool{} // a binder whose use is accounted for
	err := visitPromise(clause, func(n ast.Node, _ map[string]bool) bool {
		switch x := n.(type) {
		case *ast.SelectorExpr:
			id := isBinder(x.X)
			if id == nil {
				return true
			}
			f, index, _ := types.LookupFieldOrMethod(typ, true, t.ti.pkg, x.Sel.Name)
			if _, isField := f.(*types.Var); !isField {
				done[id] = done[id] || f != nil && !calls // a method reads what it likes
				return true
			}
			done[id] = true
			at := typ
			for _, i := range index {
				if p, ok := underlying(at).(*types.Pointer); ok {
					at = p.Elem()
				}
				st := at.Underlying().(*types.Struct)
				out[st.Field(i)], at = true, st.Field(i).Type()
			}
			whole(at)
		case *ast.BinaryExpr:
			for _, e := range [][2]ast.Expr{{x.X, x.Y}, {x.Y, x.X}} {
				if t.ti.packageWord(e[1]) == "nil" {
					if b, ok := ast.Unparen(e[0]).(*ast.Ident); ok && b.Name == binder {
						done[b] = true
					}
				}
			}
		case *ast.CallExpr:
			for _, a := range x.Args {
				if id, ok := ast.Unparen(a).(*ast.Ident); ok && !calls {
					done[id] = true
				}
			}
		case *ast.Ident:
			if x.Name == binder && !done[x] {
				whole(typ)
			}
		default:
			unlisted(x, 0) // a binder in any other use is an Ident left over: all of T
		}
		return true
	})
	if err != nil {
		whole(typ)
	}
	return out
}

// allFields adds to out the fields a value of typ holds by value, at any depth.
func allFields(typ types.Type, out map[*types.Var]bool) {
	switch u := underlying(typ).(type) {
	case *types.Struct:
		for i := range u.NumFields() {
			out[u.Field(i)] = true
			allFields(u.Field(i).Type(), out)
		}
	case *types.Array:
		allFields(u.Elem(), out)
	}
}

// openRead is the name of a field in reads that outside code may write through
// a T: exported, and with every step to it exported or embedded.
func openRead(typ types.Type, reads map[*types.Var]bool) string {
	st, ok := underlying(typ).(*types.Struct)
	if !ok {
		return ""
	}
	for i := range st.NumFields() {
		f := st.Field(i)
		if f.Exported() && reads[f] {
			return f.Name()
		}
		if f.Exported() || f.Embedded() {
			if name := openRead(f.Type(), reads); name != "" {
				return name
			}
		}
	}
	return ""
}

// addressOf finds where the package takes, and may keep, the address of one of
// those fields of a T, or of a part of one. A method called on the field
// takes it too, and is let through while it keeps no receiver.
func (ti *typeIndex) addressOf(typ types.Type, fields map[*types.Var]bool) ast.Node {
	info := ti.goInfo
	// along follows fields from a value of type at; in says it lies inside.
	along := func(at types.Type, in bool, index []int) bool {
		for _, i := range index {
			if p, ok := at.Underlying().(*types.Pointer); ok {
				at, in = p.Elem(), false
			}
			st, ok := at.Underlying().(*types.Struct)
			if !ok {
				return false
			}
			in = in || types.Identical(at, typ) && fields[st.Field(i)]
			at = st.Field(i).Type()
		}
		return in
	}
	var part func(e ast.Expr) bool // e lies inside such a field, no pointer between
	part = func(e ast.Expr) bool {
		switch x := ast.Unparen(e).(type) {
		case *ast.IndexExpr:
			_, isArr := underlying(info.TypeOf(x.X)).(*types.Array)
			return isArr && part(x.X)
		case *ast.SelectorExpr:
			sel := info.Selections[x]
			if sel == nil || sel.Kind() != types.FieldVal {
				return false
			}
			return along(sel.Recv(), part(x.X), sel.Index())
		case *ast.Ident, *ast.StarExpr, *ast.SliceExpr, *ast.CallExpr, *ast.TypeAssertExpr, *ast.CompositeLit, *ast.UnaryExpr:
			// a whole value, or what a reference leads to: no field is inline in one of T's
		default:
			unlisted(x, kValue) // nothing else is a place
		}
		return false
	}
	var out ast.Node
	for _, f := range ti.goFiles {
		ast.Inspect(f, func(n ast.Node) bool {
			var e ast.Expr
			promoted := false // the receiver is a field the call does not name
			switch x := n.(type) {
			case *ast.UnaryExpr:
				if x.Op == token.AND {
					e = x.X
				}
			case *ast.SliceExpr:
				if _, isArr := underlying(info.TypeOf(x.X)).(*types.Array); isArr {
					e = x.X
				}
			case *ast.SelectorExpr:
				if sel := info.Selections[x]; sel != nil && sel.Kind() == types.MethodVal && ti.keepsReceiver(sel) {
					e = x.X
					promoted = along(sel.Recv(), part(e), sel.Index()[:len(sel.Index())-1])
				}
			case *ast.Ident, *ast.IndexExpr, *ast.StarExpr, *ast.ParenExpr, *ast.TypeAssertExpr, *ast.CallExpr:
				// these read a value or follow a reference; a call's method is its selector
			default:
				unlisted(x, kLeads) // the parts are visited
			}
			if out == nil && e != nil && (promoted || part(e)) {
				out = n
			}
			return out == nil
		})
	}
	return out
}

// keepsReceiver: the method takes a pointer, and may return it, a part of it,
// or, written in this package, use it as a value.
func (ti *typeIndex) keepsReceiver(sel *types.Selection) bool {
	fn := sel.Obj().(*types.Func)
	sig := fn.Type().(*types.Signature)
	if _, ptr := types.Unalias(sig.Recv().Type()).(*types.Pointer); !ptr {
		return false
	}
	if givesReceiver(sig) {
		return true
	}
	kept := false
	for _, f := range ti.goFiles {
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Body == nil || ti.goInfo.Defs[fd.Name] != fn || len(fd.Recv.List[0].Names) == 0 {
				continue
			}
			recv := ti.goInfo.Defs[fd.Recv.List[0].Names[0]]
			whole := map[*ast.Ident]bool{}
			ast.Inspect(fd.Body, func(n ast.Node) bool {
				switch x := n.(type) {
				case *ast.SelectorExpr:
					s := ti.goInfo.Selections[x]
					if id, ok := ast.Unparen(x.X).(*ast.Ident); ok {
						whole[id] = s != nil && s.Kind() == types.FieldVal
					} else if s != nil && s.Kind() == types.MethodVal { // of a part, by its address
						_, ptr := types.Unalias(s.Obj().(*types.Func).Signature().Recv().Type()).(*types.Pointer)
						kept = kept || ptr && !isPointer(s.Recv())
					}
				case *ast.UnaryExpr:
					kept = kept || x.Op == token.AND
				case *ast.SliceExpr:
					_, isArr := underlying(ti.goInfo.TypeOf(x.X)).(*types.Array)
					kept = kept || isArr
				case *ast.Ident:
					kept = kept || ti.goInfo.Uses[x] == recv && !whole[x]
				case *ast.FuncLit: // it may run later, with what it names
					ast.Inspect(x.Body, func(n ast.Node) bool {
						id, ok := n.(*ast.Ident)
						kept = kept || ok && ti.goInfo.Uses[id] == recv
						return !kept
					})
				case *ast.IndexExpr, *ast.StarExpr, *ast.ParenExpr, *ast.TypeAssertExpr, *ast.CallExpr, *ast.CompositeLit, *ast.KeyValueExpr:
					// the receiver in one is an Ident, asked on its own
				default:
					unlisted(x, kValue) // nothing else can hold the receiver
				}
				return true
			})
		}
	}
	return kept
}

// promotedWriter is an exported method that T gets from a field held by value
// which inv reads, and that takes the address of the field, or "".
func (t *translator) promotedWriter(inv typeInv) string {
	o := t.ti.pkg.Scope().Lookup(inv.typ)
	if o == nil {
		return ""
	}
	st, ok := o.Type().Underlying().(*types.Struct)
	if !ok {
		return ""
	}
	reads := t.ruleReads(o.Type(), inv.binder, inv.clause, true)
	ms := types.NewMethodSet(types.NewPointer(o.Type()))
	for i := range ms.Len() {
		sel := ms.At(i)
		fn, ok := sel.Obj().(*types.Func)
		if !ok || !fn.Exported() || len(sel.Index()) < 2 || !reads[st.Field(sel.Index()[0])] {
			continue
		}
		if _, ptr := types.Unalias(fn.Signature().Recv().Type()).(*types.Pointer); ptr && !isPointerType(st.Field(sel.Index()[0]).Type()) {
			return fn.Name()
		}
	}
	return ""
}

// sharedRead is the part of T that clause reads the inside of: outside code
// copies a T (`c := *x`), and the copy shares that and no other field.
func (t *translator) sharedRead(inv typeInv) string {
	o := t.ti.pkg.Scope().Lookup(inv.typ)
	if o == nil {
		return ""
	}
	part := ""
	reads := func(e ast.Expr, bound map[string]bool, only bool) {
		name, typ, through := sharedPath(e, inv.binder, bound, o.Type())
		if name != "" && part == "" && (through || !only && pointsOut(typ)) {
			part = name
		}
	}
	err := visitPromise(inv.clause, func(n ast.Node, bound map[string]bool) bool {
		only := func(e ast.Expr) { reads(e, bound, true) }
		switch x := n.(type) {
		case *ast.BinaryExpr: // comparing with nil reads the reference alone
			if (x.Op == token.EQL || x.Op == token.NEQ) && (isNilName(x.X) || isNilName(x.Y)) {
				if isNilName(x.X) {
					x.X, x.Y = x.Y, x.X
				}
				if name, _, _ := sharedPath(x.X, inv.binder, bound, o.Type()); name != "" {
					only(x.X)
					return false
				}
			}
		case *ast.CallExpr: // the length lies in the slice value, a map's does not
			if fn, ok := x.Fun.(*ast.Ident); ok && (fn.Name == "len" || fn.Name == "cap") && len(x.Args) == 1 && !t.declared[fn.Name] {
				if _, typ, _ := sharedPath(x.Args[0], inv.binder, bound, o.Type()); typ != nil {
					if _, ok := typ.Underlying().(*types.Slice); ok {
						only(x.Args[0])
						return false
					}
				}
			}
		case *ast.SelectorExpr, *ast.Ident:
			if name, _, _ := sharedPath(x.(ast.Expr), inv.binder, bound, o.Type()); name != "" {
				reads(x.(ast.Expr), bound, false)
				return false
			}
		default:
			unlisted(x, 0) // the parts are visited, down to the binder's own name
		}
		return true
	})
	if err != nil {
		return inv.binder // unread: it may reach anything
	}
	return part
}

func isNilName(e ast.Expr) bool {
	id, ok := ast.Unparen(e).(*ast.Ident)
	return ok && id.Name == "nil"
}

// sharedPath is e as a path of fields from the binder, with the type there and
// whether it goes through a pointer; "" when e is none. A method or a promoted
// field ends the path at the value it is selected from.
func sharedPath(e ast.Expr, binder string, bound map[string]bool, typ types.Type) (name string, at types.Type, through bool) {
	switch x := e.(type) {
	case *ast.ParenExpr:
		return sharedPath(x.X, binder, bound, typ)
	case *ast.Ident:
		if x.Name == binder && !bound[x.Name] {
			return x.Name, typ, false
		}
	case *ast.SelectorExpr:
		name, at, through = sharedPath(x.X, binder, bound, typ)
		if name == "" {
			return "", nil, false
		}
		in := at
		if p, ok := in.Underlying().(*types.Pointer); ok {
			in, through = p.Elem(), true
		}
		if st, ok := in.Underlying().(*types.Struct); ok {
			if f := fieldNamed(st, x.Sel.Name); f != nil {
				return name + "." + x.Sel.Name, f.Type(), through
			}
		}
		return name + "." + x.Sel.Name, at, through || pointsOut(at)
	default:
		unlisted(x, 0) // no path: sharedRead goes on into it, and counts a bare binder whole
	}
	return "", nil, false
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
