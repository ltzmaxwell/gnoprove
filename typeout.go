package main

// What may leave the realm, by type alone (gnoprove-realms.md §3). An object
// of type T is out when T can be reached from the type of a place an outsider
// reads or writes. No value is followed, so no expression shape can lose one:
// Go's typing already says a T is only ever found where a T fits. An interface
// place leads to the types this program's code ever puts in an interface.

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"path/filepath"
	"sort"
	"strings"
)

// innerRef is an address taken inside an object or a variable.
type innerRef struct {
	elem types.Type // what the address points to; for arr[:], the slice type
	typ  types.Type // the object it lies in, or
	v    *types.Var // the variable it lies in
}

func typeKey(t types.Type) string { return identityTypeString(t) }

type typeOut struct {
	ti     *typeIndex
	ix     *codeIndex
	own    func(*types.Package) bool
	how    map[string]string                // type key -> the place that leads to it
	list   []types.Type                     // the pointer, slice, map and func types among them
	ifaces []types.Type                     // the interfaces, with how in how
	puts   map[string]map[string]types.Type // interface type key -> what is put there: types, or other interfaces
	calls  []outCall
	panics []types.Type // what the code panics with
	inner  []innerRef
	closed map[string]bool // confined.go
	libs   map[*types.Func]*typeOut
	asked  map[string][]types.Type // interface type key -> the interfaces its values are asserted to
	inside bool                    // library code is the holder: it calls methods through interfaces
	// unknown is set where the types do not say: everything may be out then
	unknown string
	vars    map[types.Object]string // variables whose address may be out
	objs    []types.Type            // objects an inner address is out of
	objHow  []string
	cache   map[string]string
}

func (t *translator) typeOutOf(p *pointsTo) *typeOut {
	o := &typeOut{ti: t.ti, ix: t.ti.codeIndexOf(), own: p.own, how: map[string]string{}, puts: map[string]map[string]types.Type{}, vars: map[types.Object]string{}, cache: map[string]string{}}
	o.scan()
	o.closed, o.libs = map[string]bool{}, map[*types.Func]*typeOut{}
	used, own := map[types.Object]bool{}, map[types.Object]bool{}
	for _, u := range t.ti.goInfo.Uses {
		used[u] = true
	}
	for fn := range o.ix.decls {
		own[fn] = true
	}
	for _, u := range sortedObjects(used) { // what another realm's names bring in, and may take
		if u.Pkg() == nil || o.own(u.Pkg()) || !isRealmPath(u.Pkg().Path()) {
			continue
		}
		switch u := u.(type) {
		case *types.Var, *types.Func:
			o.reach(u.Type(), "the type of "+u.Pkg().Name()+"."+u.Name())
		case *types.TypeName:
			o.reach(types.NewPointer(u.Type()), "the type of "+u.Pkg().Name()+"."+u.Name())
		}
	}
	scope := t.ti.pkg.Scope()
	for _, n := range scope.Names() {
		if v, ok := scope.Lookup(n).(*types.Var); ok && v.Exported() {
			o.reach(v.Type(), "the exported variable "+n)
		}
	}
	for _, fn := range sortedObjects(own) {
		if fn.Pkg() != nil && o.own(fn.Pkg()) && fn.Exported() {
			o.reach(fn.Type(), "the parameter or result types of "+fn.Name())
		}
	}
	o.settle()
	return o
}

// reach adds what typ leads to for a holder outside.
func (o *typeOut) reach(typ types.Type, how string) {
	if typ == nil || isRealmValueType(typ) {
		return
	}
	k := typeKey(typ)
	if o.how[k] != "" {
		return
	}
	o.how[k] = how
	if typ == types.Typ[types.Invalid] && o.unknown == "" {
		o.unknown = "a type that is not here, in " + how
	}
	switch u := typ.Underlying().(type) {
	case *types.Pointer:
		o.list = append(o.list, typ)
		o.reach(u.Elem(), how)
	case *types.Slice:
		o.list = append(o.list, typ)
		o.reach(u.Elem(), how)
	case *types.Array:
		o.reach(u.Elem(), how)
	case *types.Map:
		o.list = append(o.list, typ)
		o.reach(u.Key(), how)
		o.reach(u.Elem(), how)
	case *types.Struct:
		n, named := types.Unalias(typ).(*types.Named)
		mine := named && n.Obj().Pkg() != nil && o.own(n.Obj().Pkg())
		for i := range u.NumFields() {
			// outside code cannot name an own type's unexported field; methods are entries
			if f := u.Field(i); !mine || f.Exported() || f.Embedded() {
				o.reach(f.Type(), how)
			}
		}
	case *types.Signature: // a holder calls it
		o.list = append(o.list, typ)
		o.reach(u.Params(), how)
		o.reach(u.Results(), how)
	case *types.Tuple:
		for i := range u.Len() {
			o.reach(u.At(i).Type(), how)
		}
	case *types.Interface:
		o.ifaces = append(o.ifaces, typ)
		for i := range u.NumMethods() {
			o.reach(u.Method(i).Type(), how)
		}
	}
}

// settle runs the interfaces and the inner addresses to a fixpoint.
func (o *typeOut) settle() {
	for grew := true; grew; {
		n := len(o.how) + len(o.vars) + len(o.objs)
		for i := 0; i < len(o.ifaces); i++ {
			how := o.how[typeKey(o.ifaces[i])] + ", an interface there"
			for _, b := range o.putIn(o.ifaces[i]) {
				o.reach(b, how)
			}
			if o.inside { // it calls the methods of what it asserts a value to
				for _, to := range o.asked[typeKey(o.ifaces[i])] {
					o.reach(to, how)
				}
			}
		}
		for i := range o.calls {
			if c := &o.calls[i]; c.sig != nil && o.foreignIn(c.through) {
				for _, a := range c.args {
					o.reach(a, c.how)
				}
				o.reach(c.sig.Params(), c.how)
				o.reach(c.sig.Results(), c.how)
				c.sig = nil
			}
		}
		for i, in := range o.inner {
			if in.elem == nil {
				continue
			}
			if how := o.outRef(in.elem); how != "" {
				o.inner[i].elem = nil
				if in.v != nil {
					o.vars[in.v] = how
				} else {
					o.objs, o.objHow = append(o.objs, in.typ), append(o.objHow, how)
				}
			}
		}
		grew = len(o.how)+len(o.vars)+len(o.objs) > n
	}
}

// outRef: a reference of type typ (pointer, slice, map) may be out, and how.
// Types that convert to each other count as one.
func (o *typeOut) outRef(typ types.Type) string {
	if how := o.how[typeKey(typ)]; how != "" {
		return how
	}
	for _, e := range o.list {
		if sameRef(e, typ) {
			return o.how[typeKey(e)]
		}
	}
	return ""
}

func sameRef(a, b types.Type) bool {
	pa, ok := a.Underlying().(*types.Pointer)
	pb, ok2 := b.Underlying().(*types.Pointer)
	if ok && ok2 {
		return types.IdenticalIgnoreTags(pa.Elem().Underlying(), pb.Elem().Underlying())
	}
	return ok == ok2 && types.IdenticalIgnoreTags(a.Underlying(), b.Underlying())
}

// object: an object made with type typ (a pointer stands for what it points
// to) may be out, and how.
func (o *typeOut) object(typ types.Type) string {
	if o.unknown != "" {
		return o.unknown
	}
	switch typ.Underlying().(type) {
	case *types.Struct, *types.Array, *types.Basic:
		typ = types.NewPointer(typ)
	}
	k := typeKey(typ)
	how, ok := o.cache[k]
	if !ok {
		how = o.outRef(typ)
		for i, e := range o.objs {
			if how == "" && sameRef(e, typ) {
				how = o.objHow[i]
			}
		}
		o.cache[k] = how
	}
	return how
}

// scan walks this package's code and the library code it may run.
func (o *typeOut) scan(roots ...*codeUnit) {
	done := map[ast.Node]bool{}
	var queue []*codeUnit
	add := func(u *codeUnit) {
		if u != nil && !done[u.node] {
			done[u.node] = true
			queue = append(queue, u)
		}
	}
	if o.inside {
		add(roots[0])
	} else {
		for _, f := range o.ti.goFiles {
			if f.Name.Name != o.ti.pkg.Name() { // not of this package; its names have no types
				ast.Inspect(f, func(n ast.Node) bool { done[n] = true; return true })
			}
		}
		for _, u := range o.ix.own {
			add(u)
		}
	}
	for _, files := range o.ti.impAST { // a library's function variables
		for _, f := range files {
			for _, d := range f.Decls {
				if gd, ok := d.(*ast.GenDecl); ok && gd.Tok == token.VAR {
					add(&codeUnit{node: gd, typ: &ast.FuncType{}, body: &ast.BlockStmt{List: []ast.Stmt{&ast.DeclStmt{Decl: gd}}}})
				}
			}
		}
	}
	byName := map[string][]*codeUnit{}
	for fn, u := range o.ix.decls {
		if fn.Type().(*types.Signature).Recv() != nil && !(o.inside && o.own(fn.Pkg())) {
			byName[fn.Name()] = append(byName[fn.Name()], u)
		}
	}
	for _, us := range byName {
		sort.Slice(us, func(i, j int) bool { return us[i].node.Pos() < us[j].node.Pos() })
	}
	for len(queue) > 0 {
		u := queue[0]
		queue = queue[1:]
		o.body(u, func(fn *types.Func) {
			if isIfaceMethod(fn) {
				for _, m := range byName[fn.Name()] {
					add(m)
				}
			}
			add(o.ix.decls[fn])
		})
	}
}

// typ is e's type; where none is recorded, every type may be out.
func (o *typeOut) typ(e ast.Expr) types.Type {
	if a, ok := ast.Unparen(e).(*ast.TypeAssertExpr); ok && a.Type == nil {
		return nil // x.(type)
	}
	if typ := o.ti.typeOfAST(e); typ != nil {
		return typ
	}
	switch x := ast.Unparen(e).(type) {
	case *ast.SelectorExpr:
		if obj := o.ti.objectOf(x.Sel); obj != nil {
			return obj.Type()
		}
		if o.isPackage(x.X) {
			return types.Typ[types.Invalid] // of a package that is not here
		}
	case *ast.Ident:
		if obj := o.ti.objectOf(x); obj != nil && obj.Type() != nil {
			return obj.Type()
		}
		if x.Name == "_" {
			return nil
		}
	default:
		unlisted(x, 0) // unknown is noted: every type may be out
	}
	if o.unknown == "" {
		o.unknown = "an expression of unknown type (" + types.ExprString(e) + " at " + o.ti.goFset.Position(e.Pos()).String() + ")"
	}
	return nil
}

func isIfaceMethod(fn *types.Func) bool {
	r := fn.Type().(*types.Signature).Recv()
	return r != nil && types.IsInterface(r.Type())
}

// box notes that a value of type from is put where a to is expected.
func (o *typeOut) box(from, to types.Type) {
	if from == nil || to == nil || !types.IsInterface(to) || !holdsRef(from) || isRealmValueType(from) {
		return
	}
	k := typeKey(to)
	if o.puts[k] == nil {
		o.puts[k] = map[string]types.Type{}
	}
	if o.puts[k][typeKey(from)] == nil {
		o.puts[k][typeKey(from)] = from
		o.promoted(from)
	}
}

// putIn lists the types an interface place of type iface may hold.
func (o *typeOut) putIn(iface types.Type) (out []types.Type) {
	u := iface.Underlying().(*types.Interface)
	seen := map[string]bool{typeKey(iface): true}
	queue := []string{typeKey(iface)}
	for ; len(queue) > 0; queue = queue[1:] {
		m := o.puts[queue[0]]
		for _, k := range sortedKeys(m) {
			if seen[k] {
				continue
			}
			seen[k] = true
			if types.IsInterface(m[k]) {
				queue = append(queue, k)
			} else if types.Implements(m[k], u) {
				out = append(out, m[k])
			}
		}
	}
	return out
}

// boxAll is box for the values vs given to places of types to.
func (o *typeOut) boxAll(vs []ast.Expr, to func(i int) types.Type) {
	if len(vs) == 1 {
		if tup, ok := o.typ(ast.Unparen(vs[0])).(*types.Tuple); ok {
			for i := range tup.Len() {
				o.box(tup.At(i).Type(), to(i))
			}
			return
		}
	}
	for i, v := range vs {
		o.box(o.typ(v), to(i))
	}
}

func (o *typeOut) body(u *codeUnit, calls func(*types.Func)) {
	sigs := []*types.Signature{u.sig}
	var lits []*ast.FuncLit
	ast.Inspect(u.body, func(n ast.Node) bool {
		if n == nil {
			return true
		}
		for len(lits) > 0 && n.Pos() >= lits[len(lits)-1].End() {
			lits, sigs = lits[:len(lits)-1], sigs[:len(sigs)-1]
		}
		switch x := n.(type) {
		case *ast.FuncLit:
			sig, _ := typeUnder(o.typ(x)).(*types.Signature)
			lits, sigs = append(lits, x), append(sigs, sig)
		case *ast.Ident:
			if fn, ok := o.ti.objectOf(x).(*types.Func); ok {
				calls(fn)
			}
		case *ast.AssignStmt:
			if a, ok := ast.Unparen(x.Rhs[0]).(*ast.TypeAssertExpr); ok && a.Type == nil {
				break // switch y := x.(type)
			}
			o.boxAll(x.Rhs, func(i int) types.Type {
				if i < len(x.Lhs) {
					return o.typ(x.Lhs[i])
				}
				return nil
			})
			for _, l := range x.Lhs { // m[k] = v keeps k
				if ix, ok := ast.Unparen(l).(*ast.IndexExpr); ok {
					if m, ok := typeUnder(o.typ(ix.X)).(*types.Map); ok {
						o.box(o.typ(ix.Index), m.Key())
					}
				}
			}
		case *ast.ValueSpec:
			if x.Type != nil {
				typ := o.typ(x.Type)
				o.boxAll(x.Values, func(int) types.Type { return typ })
			}
		case *ast.ReturnStmt:
			if sig := sigs[len(sigs)-1]; sig != nil {
				o.boxAll(x.Results, func(i int) types.Type {
					if i < sig.Results().Len() {
						return sig.Results().At(i).Type()
					}
					return nil
				})
			}
		case *ast.RangeStmt:
			o.boxRange(x)
		case *ast.CompositeLit:
			o.boxLit(x)
		case *ast.TypeAssertExpr:
			if x.Type != nil {
				o.taken(o.typ(x.X), o.typ(x.Type))
			}
		case *ast.TypeSwitchStmt:
			var from types.Type
			ast.Inspect(x.Assign, func(n ast.Node) bool {
				if a, ok := n.(*ast.TypeAssertExpr); ok && a.Type == nil {
					from = o.typ(a.X)
				}
				return from == nil
			})
			for _, c := range x.Body.List {
				for _, e := range c.(*ast.CaseClause).List {
					o.taken(from, o.typ(e))
				}
			}
		case *ast.UnaryExpr:
			if x.Op == token.AND {
				if _, lit := ast.Unparen(x.X).(*ast.CompositeLit); !lit {
					if typ := o.typ(x.X); typ != nil {
						o.innerAddr(x.X, types.NewPointer(typ))
					}
				}
			}
		case *ast.SliceExpr:
			if _, arr := typeUnder(o.typ(x.X)).(*types.Array); arr {
				o.innerAddr(x.X, o.typ(x))
			}
		case *ast.SelectorExpr:
			if fn, ok := o.ti.objectOf(x.Sel).(*types.Func); ok {
				typ := o.typ(x.X)
				if r := fn.Type().(*types.Signature).Recv(); r != nil && typ != nil && isPointerType(r.Type()) {
					_, path, _ := types.LookupFieldOrMethod(typ, true, fn.Pkg(), fn.Name())
					if in := holderOf(typ, path); in == nil {
						o.innerAddr(x.X, r.Type())
					} else if !types.Identical(in, r.Type()) {
						o.inner = append(o.inner, innerRef{elem: r.Type(), typ: in})
					}
				}
			}
		case *ast.CallExpr:
			o.call(x)
		case *ast.IndexExpr, *ast.StarExpr, *ast.ParenExpr, *ast.KeyValueExpr, *ast.IncDecStmt: // read a place or change a number; boxLit takes the pairs
		default:
			unlisted(x, kWrites|kBinds|kValue|kHands|kRuns) // moves no value
		}
		return true
	})
}

var emptyIface = types.NewInterfaceType(nil, nil)

// taken notes x.(to) for an x of type from: a to may be in there.
func (o *typeOut) taken(from, to types.Type) {
	if from != nil && to != nil && types.IsInterface(to) {
		o.box(from, to)
		if o.asked == nil {
			o.asked = map[string][]types.Type{}
		}
		o.asked[typeKey(from)] = append(o.asked[typeKey(from)], to)
	} else {
		o.box(to, from)
	}
}

func (o *typeOut) boxRange(x *ast.RangeStmt) {
	var k, v types.Type
	switch u := typeUnder(o.typ(x.X)).(type) {
	case *types.Slice:
		v = u.Elem()
	case *types.Array:
		v = u.Elem()
	case *types.Pointer:
		if a, ok := typeUnder(u.Elem()).(*types.Array); ok {
			v = a.Elem()
		}
	case *types.Map:
		k, v = u.Key(), u.Elem()
	}
	if x.Key != nil {
		o.box(k, o.typ(x.Key))
	}
	if x.Value != nil {
		o.box(v, o.typ(x.Value))
	}
}

func (o *typeOut) boxLit(x *ast.CompositeLit) {
	typ := typeUnder(o.typ(x))
	if ptr, ok := typ.(*types.Pointer); ok { // an elided &T
		typ = typeUnder(ptr.Elem())
	}
	for i, e := range x.Elts {
		kv, keyed := e.(*ast.KeyValueExpr)
		v := e
		if keyed {
			v = kv.Value
		}
		vt := o.typ(v)
		switch u := typ.(type) {
		case *types.Struct:
			if keyed {
				if id, ok := kv.Key.(*ast.Ident); ok {
					for j := range u.NumFields() {
						if u.Field(j).Name() == id.Name {
							o.box(vt, u.Field(j).Type())
						}
					}
				}
			} else if i < u.NumFields() {
				o.box(vt, u.Field(i).Type())
			}
		case *types.Slice:
			o.box(vt, u.Elem())
		case *types.Array:
			o.box(vt, u.Elem())
		case *types.Map:
			o.box(vt, u.Elem())
			if keyed {
				o.box(o.typ(kv.Key), u.Key())
			}
		}
	}
}

// innerAddr notes an address of type ref taken inside the place e.
func (o *typeOut) innerAddr(e ast.Expr, ref types.Type) {
	if ref == nil {
		return // typ has set unknown
	}
	in := innerRef{elem: ref}
	for {
		e = ast.Unparen(e)
		switch x := e.(type) {
		case *ast.StarExpr:
			in.typ = o.typ(x.X)
		case *ast.IndexExpr:
			typ := o.typ(x.X)
			if _, arr := typeUnder(typ).(*types.Array); arr {
				e = x.X
				continue
			}
			in.typ = typ
		case *ast.SelectorExpr:
			if v, ok := o.ti.objectOf(x.Sel).(*types.Var); ok && !v.IsField() {
				in.v = v // another package's variable
				break
			}
			typ := o.typ(x.X)
			if typ == nil {
				return // typ has set unknown
			}
			var path []int
			if v := o.ti.objectOf(x.Sel); v != nil {
				_, path, _ = types.LookupFieldOrMethod(typ, true, v.Pkg(), v.Name())
			}
			if in.typ = holderOf(typ, path); in.typ == nil {
				e = x.X
				continue
			}
		case *ast.Ident:
			in.v, _ = o.ti.objectOf(x).(*types.Var)
		default:
			unlisted(x, kValue) // nothing else is a place with an address
		}
		break
	}
	if in.typ != nil || in.v != nil {
		o.inner = append(o.inner, in)
	}
}

// holderOf is the pointer to the object that the field or the receiver at the
// end of path lies in, nil if it lies in the value of type typ itself. Where the
// path ends at a pointer's own method, that is the receiver, in no object.
func holderOf(typ types.Type, path []int) (in types.Type) {
	if isPointerType(typ) {
		in = typ
	}
	for _, i := range path[:max(len(path)-1, 0)] {
		st, ok := typeUnder(derefType(typ)).(*types.Struct)
		if !ok {
			return in
		}
		if typ = st.Field(i).Type(); isPointerType(typ) {
			in = typ
		}
	}
	return in
}

// promoted notes the receivers that the methods of a typ behind an interface
// get of an embedded field: no selector names those.
func (o *typeOut) promoted(typ types.Type) {
	for sel := range types.NewMethodSet(typ).Methods() {
		r := sel.Obj().Type().(*types.Signature).Recv()
		if in := holderOf(typ, sel.Index()); in != nil && isPointerType(r.Type()) && !types.Identical(in, r.Type()) {
			o.inner = append(o.inner, innerRef{elem: r.Type(), typ: in})
		}
	}
}

func derefType(typ types.Type) types.Type {
	if ptr, ok := typeUnder(typ).(*types.Pointer); ok {
		return ptr.Elem()
	}
	return typ
}

// call boxes a call's arguments, and notes what a call that may run code from
// outside hands over and brings back.
func (o *typeOut) call(x *ast.CallExpr) {
	fun := ast.Unparen(x.Fun)
	if sel, ok := fun.(*ast.SelectorExpr); ok && o.ti.objectOf(sel.Sel) == nil && o.isPackage(sel.X) {
		for _, a := range x.Args { // a package that is not here
			o.reach(o.typ(a), "a call of "+types.ExprString(fun)+", which is not here,")
		}
		return
	}
	ft := o.typ(fun)
	if o.isTypeExpr(fun) { // a conversion
		if len(x.Args) == 1 {
			o.box(o.typ(x.Args[0]), ft)
		}
		return
	}
	var fn *types.Func
	var id *ast.Ident
	switch f := fun.(type) {
	case *ast.Ident:
		id = f
	case *ast.SelectorExpr:
		id = f.Sel
	default:
		unlisted(f, 0) // no function known: any code may run
	}
	if id != nil {
		switch b := o.ti.objectOf(id).(type) {
		case *types.Builtin:
			switch b.Name() {
			case "append":
				if s, ok := typeUnder(o.typ(x.Args[0])).(*types.Slice); ok && !x.Ellipsis.IsValid() {
					o.boxAll(x.Args[1:], func(int) types.Type { return s.Elem() })
				}
			case "panic": // whoever recovers has it
				o.box(o.typ(x.Args[0]), emptyIface)
				o.panics = append(o.panics, o.typ(x.Args[0]))
				o.reach(o.typ(x.Args[0]), "a panic's value")
			}
			return
		case *types.Func:
			fn = b
		}
	}
	sig, _ := typeUnder(ft).(*types.Signature)
	if sig == nil {
		return
	}
	o.boxAll(x.Args, func(i int) types.Type {
		n := sig.Params().Len()
		if sig.Variadic() && i >= n-1 {
			last := sig.Params().At(n - 1).Type()
			if s, ok := typeUnder(last).(*types.Slice); ok && !x.Ellipsis.IsValid() {
				return s.Elem()
			}
			return last
		}
		if i < n {
			return sig.Params().At(i).Type()
		}
		return nil
	})
	if _, lit := fun.(*ast.FuncLit); lit {
		return
	}
	if fn != nil && !isIfaceMethod(fn) && fn.Pkg() != nil && !isRealmPath(fn.Pkg().Path()) || fn != nil && fn.Pkg() != nil && o.own(fn.Pkg()) && !isIfaceMethod(fn) {
		return // a function of this program: its body is walked
	}
	if o.inside {
		return // what it calls has a type its own parameters lead to
	}
	c := outCall{sig: sig, through: ft, how: "a call that may run another realm's code"}
	if at := o.ti.goFset.Position(x.Pos()); at.IsValid() {
		c.how += fmt.Sprintf(" at %s:%d", filepath.Base(at.Filename), at.Line)
	}
	for _, a := range x.Args {
		c.args = append(c.args, o.typ(a))
	}
	if fn != nil && isIfaceMethod(fn) {
		c.through = fn.Type().(*types.Signature).Recv().Type()
		if sel, ok := fun.(*ast.SelectorExpr); ok && types.IsInterface(o.typ(sel.X)) {
			c.through = o.typ(sel.X)
		}
	} else if fn != nil {
		c.through = nil // a realm's function
	}
	o.calls = append(o.calls, c)
}

// outCall is a call through a function value or an interface (through), or of
// another realm's function (through is nil).
type outCall struct {
	sig     *types.Signature
	args    []types.Type
	through types.Type
	how     string
}

// foreignIn: code from outside may sit in a place of type typ, an interface or
// a function type: outsiders reach such a place, or what is put there is theirs.
func (o *typeOut) foreignIn(typ types.Type) bool {
	if typ == nil {
		return true
	}
	if !types.IsInterface(typ) {
		return o.outRef(typ) != ""
	}
	seen := map[string]bool{typeKey(typ): true}
	queue := []string{typeKey(typ)}
	for ; len(queue) > 0; queue = queue[1:] {
		if o.how[queue[0]] != "" {
			return true
		}
		for k, m := range o.puts[queue[0]] {
			if types.IsInterface(m) {
				if !seen[k] {
					seen[k] = true
					queue = append(queue, k)
				}
			} else if o.foreignMethods(m, 0) {
				return true
			}
		}
	}
	return false
}

// foreignMethods: a method of typ may be another realm's, by its package or
// through an embedded field.
func (o *typeOut) foreignMethods(typ types.Type, depth int) bool {
	if depth > 0 && types.IsInterface(typ) || depth > 8 {
		return true
	}
	typ = derefType(typ)
	if n, ok := types.Unalias(typ).(*types.Named); ok && n.Obj().Pkg() != nil && !o.own(n.Obj().Pkg()) && isRealmPath(n.Obj().Pkg().Path()) {
		return true
	}
	if st, ok := typeUnder(typ).(*types.Struct); ok {
		for i := range st.NumFields() {
			if f := st.Field(i); f.Embedded() && o.foreignMethods(f.Type(), depth+1) {
				return true
			}
		}
	}
	return false
}

func (o *typeOut) isTypeExpr(e ast.Expr) bool {
	if tv, ok := o.ti.goInfo.Types[e]; ok {
		return tv.IsType()
	}
	if tv, ok := o.ti.impTypes[e]; ok {
		return tv.IsType()
	}
	id, ok := e.(*ast.Ident)
	if sel, isSel := e.(*ast.SelectorExpr); isSel {
		id, ok = sel.Sel, true
	}
	if ok {
		_, ok = o.ti.objectOf(id).(*types.TypeName)
	}
	return ok
}

func (o *typeOut) isPackage(e ast.Expr) bool {
	id, ok := ast.Unparen(e).(*ast.Ident)
	if ok {
		_, ok = o.ti.objectOf(id).(*types.PkgName)
	}
	return ok
}

// applyTypeOut adds to the flow's answer every object the types let out.
func (t *translator) applyTypeOut(p *pointsTo, b *typeOut) {
	p.typeHeld = map[string]bool{}
	holders := map[string][]string{}
	for c, objs := range p.pts {
		for o := range objs {
			holders[o] = append(holders[o], c)
		}
	}
	paths := p.witnessPaths(sortedKeys(p.pts))
	for _, o := range sortedKeys(p.objs) {
		typ := p.memory(o) // an address's too
		if typ == nil || isExt(o) || p.stays[o] {
			continue
		}
		how := ""
		if g, ok := strings.CutPrefix(o, "gv:"); ok {
			if v := t.ti.pkg.Scope().Lookup(g); v != nil {
				if how = b.vars[v]; how == "" {
					how = b.unknown
				}
			}
		} else {
			how = b.object(typ)
		}
		if how == "" || b.onlyConfined(o, holders[o]) {
			continue
		}
		p.typeHeld[o] = true
		if _, out := p.exposed[o]; !out {
			p.exposed[o] = [2]string{"its type (" + how + ")", paths[o]}
		}
	}
}
