package main

// Which kinds of object may a call write inside the one it is handed? The
// caller owes a write check only on those: a library method that writes its own
// receiver runs as that object's owner, which the VM allows.

import (
	"fmt"
	"go/ast"
	"go/types"
	"slices"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
)

// writeKinds are the types of the memory a call may write. A nil one, or any
// set, stands for every type.
type writeKinds struct {
	any  bool
	list []types.Type // a struct, a slice (its backing array), a map, or what a pointer points to
	// owners are the receivers, by what they point to, whose owner does such a
	// write: one of another argument of the call must be this realm's too.
	owners []types.Type
	made   bool         // the code may put a watched value in new memory
	boxes  []types.Type // the new values it puts a watched one in
	gave   bool         // code behind the parameter was handed, or returned, a reference
	puts   bool         // a method on the parameter writes what the code made and handed it
	wide   bool         // the code asks a watched value for another interface
	typs   []types.Type // every type of the checked packages that may have methods
	exact  bool         // an object is such memory itself, not what leads to it
}

func (k *writeKinds) add(typ types.Type) bool {
	if k.any {
		return false
	}
	if typ == nil {
		k.any = true
		return true
	}
	for _, m := range k.list {
		if types.Identical(m, typ) {
			return false
		}
	}
	k.list = append(k.list, typ)
	return true
}

// with is the types of k and of more, where only more may be nil: any type.
func (k *writeKinds) with(more *writeKinds) *writeKinds {
	if more == nil || more.any {
		return &writeKinds{any: true}
	}
	if k == nil || k == more {
		return more
	}
	out := &writeKinds{any: k.any, list: slices.Clone(k.list)}
	for _, typ := range more.list {
		out.add(typ)
	}
	return out
}

func (k *writeKinds) none() bool { return k != nil && !k.any && len(k.list) == 0 }

// keeps: such memory can hold a reference.
func (k *writeKinds) keeps() bool {
	return k != nil && (k.any || slices.ContainsFunc(k.list, func(typ types.Type) bool { return refType(insideOf(typ)) }))
}

// hits: a value of type typ may lead straight to memory of one of these types,
// or to memory one of them is part of.
func (k *writeKinds) hits(typ types.Type) bool {
	if k == nil || k.any || typ == nil {
		return true
	}
	switch u := typeUnder(typ).(type) {
	case *types.Pointer:
		typ = u.Elem()
	case *types.Slice, *types.Map:
	default:
		return len(k.list) > 0 // an interface may hold any of them
	}
	for _, m := range k.list {
		if memoryHas(typ, m) || memoryHas(m, typ) {
			return true
		}
	}
	return false
}

// hitsObject: hits, for an object whose own type is typ.
func (k *writeKinds) hitsObject(typ types.Type) bool {
	if typ != nil {
		switch typeUnder(typ).(type) {
		case *types.Struct, *types.Array, *types.Basic:
			typ = types.NewPointer(typ)
		}
	}
	return k.hits(typ)
}

// reachedBy: something a value of type typ leads to is of one of these types.
func (k *writeKinds) reachedBy(typ types.Type) bool {
	return k.any || typeReaches(typ, nil, func(h types.Type) bool {
		return types.IsInterface(h) || slices.ContainsFunc(k.list, func(m types.Type) bool { return types.Identical(h, m) })
	})
}

// within: a value of type typ leads straight to memory with one of these types in it.
func (k *writeKinds) within(typ types.Type) bool {
	switch u := typeUnder(typ).(type) {
	case *types.Pointer:
		typ = u.Elem()
	case *types.Slice, *types.Map:
	default:
		return false
	}
	return slices.ContainsFunc(k.list, func(m types.Type) bool { return memoryHas(typ, m) })
}

// leadsTo: the code scanned may get from a value of type typ to memory of one of
// these types. What an interface holds it can only name by a checked type.
func (k *writeKinds) leadsTo(typ types.Type) bool {
	if k == nil || k.any {
		return true
	}
	if k.none() {
		return false
	}
	// Two empty structs have one form, and nothing in it to write.
	full := &writeKinds{list: slices.DeleteFunc(slices.Clone(k.list), func(m types.Type) bool {
		st, ok := typeUnder(m).(*types.Struct)
		return ok && st.NumFields() == 0
	})}
	seen := map[types.Type]bool{}
	var in func(typ types.Type) bool
	in = func(typ types.Type) bool {
		return typeReaches(typ, nil, func(h types.Type) bool {
			if seen[h] {
				return false
			}
			seen[h] = true
			if _, isFunc := h.Underlying().(*types.Signature); isFunc || full.within(h) ||
				slices.ContainsFunc(k.list, func(m types.Type) bool { return types.Identical(h, m) }) {
				return true
			}
			it, ok := h.Underlying().(*types.Interface)
			if !ok {
				return false
			}
			if k.wide || it.NumMethods() == 0 {
				return true
			}
			for i := range it.NumMethods() {
				if holdsRef(it.Method(i).Signature().Results()) {
					return true
				}
			}
			return slices.ContainsFunc(k.typs, func(typ types.Type) bool {
				return types.Implements(types.NewPointer(typ), it) && in(types.NewPointer(typ))
			})
		})
	}
	return in(typ)
}

// widens: a body reached asks a watched value whether it has other methods.
func (s *writeScan) widens() (yes bool) {
	for _, u := range s.order {
		ast.Inspect(u.node, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.TypeAssertExpr:
				if typ := s.ti.typeOfAST(x.Type); x.Type != nil && (typ == nil || types.IsInterface(typ)) {
					yes = yes || s.holds(x.X) || s.given.holds(x.X)
				}
			case *ast.TypeSwitchStmt:
				for _, c := range x.Body.List {
					for _, e := range c.(*ast.CaseClause).List {
						typ := s.ti.typeOfAST(e)
						yes = yes || typ == nil || types.IsInterface(typ)
					}
				}
			case *ast.CallExpr: // print asks for String and Error
				if b := s.ti.builtinAST(x.Fun); b == "print" || b == "println" {
					yes = yes || s.anyHolds(x.Args) || s.given.anyHolds(x.Args)
				}
			default:
				unlisted(x, kRuns) // no other kind asks what an interface holds
			}
			return !yes
		})
	}
	return yes
}

// memoryHas: memory of type typ is, or has inline in it, memory of type part.
// Names do not matter: a conversion gives one object two of them.
func memoryHas(typ, part types.Type) bool {
	if types.IdenticalIgnoreTags(typeUnder(typ), typeUnder(part)) {
		return true
	}
	switch u := typeUnder(typ).(type) {
	case *types.Struct:
		for i := 0; i < u.NumFields(); i++ {
			if inlineHas(u.Field(i).Type(), part) {
				return true
			}
		}
	case *types.Array:
		return types.IdenticalIgnoreTags(types.NewSlice(u.Elem()), typeUnder(part)) || inlineHas(u.Elem(), part)
	case *types.Slice: // its backing array
		return inlineHas(u.Elem(), part)
	}
	return false
}

// inlineHas is memoryHas for a field or element, which may be a reference.
func inlineHas(elem, part types.Type) bool {
	switch typeUnder(elem).(type) {
	case *types.Slice, *types.Map:
		return types.IdenticalIgnoreTags(typeUnder(elem), typeUnder(part))
	}
	return memoryHas(elem, part)
}

// written is the type of the object an assignment to e writes in, nil when it
// is not known.
func (s *writeScan) written(e ast.Expr) types.Type {
	switch x := e.(type) {
	case *ast.ParenExpr:
		return s.written(x.X)
	case *ast.StarExpr:
		return s.ti.typeOfAST(x)
	case *ast.IndexExpr:
		switch u := typeUnder(s.ti.typeOfAST(x.X)).(type) {
		case *types.Array:
			return s.written(x.X)
		case *types.Pointer:
			return u.Elem()
		case *types.Slice, *types.Map:
			return u
		}
	case *ast.SelectorExpr:
		typ, obj := s.ti.typeOfAST(x.X), s.ti.objectOf(x.Sel)
		if typ == nil || obj == nil || s.qualified(x) {
			return nil
		}
		var in types.Type // what the last pointer on the way points to
		_, path, _ := types.LookupFieldOrMethod(typ, true, obj.Pkg(), obj.Name())
		for _, i := range path {
			if ptr, ok := typeUnder(typ).(*types.Pointer); ok {
				typ = ptr.Elem()
				in = typ
			}
			st, ok := typeUnder(typ).(*types.Struct)
			if !ok {
				return nil
			}
			typ = st.Field(i).Type()
		}
		if in == nil && len(path) > 0 {
			return s.written(x.X)
		}
		return in
	default:
		unlisted(x, 0) // nil: a variable, or a type not known
	}
	return nil
}

// ownReceiver: e is part of the object the body being walked was called on, by
// a call the VM runs as that object's owner.
func (s *writeScan) ownReceiver(e ast.Expr) bool {
	if s.at == nil || s.asCaller[s.at.node] || s.at.recv == nil {
		return false
	}
	ro := paramObjs(s.ti, s.at.recv)
	if len(ro) != 1 || ro[0] == nil || !isPointer(ro[0].Type()) || s.ix.addr[ro[0]] || len(s.ix.given[ro[0]]) > 1 {
		return false
	}
	isRecv := func(e ast.Expr) bool {
		id, ok := ast.Unparen(e).(*ast.Ident)
		return ok && s.ti.objectOf(id) == ro[0]
	}
	for {
		switch x := ast.Unparen(e).(type) {
		case *ast.StarExpr:
			return isRecv(x.X)
		case *ast.IndexExpr:
			if _, ok := typeUnder(s.ti.typeOfAST(x.X)).(*types.Array); !ok {
				return false
			}
			e = x.X
		case *ast.SelectorExpr:
			typ, obj := s.ti.typeOfAST(x.X), s.ti.objectOf(x.Sel)
			if typ == nil || obj == nil {
				return false
			}
			if ptr, ok := typeUnder(typ).(*types.Pointer); ok {
				return isRecv(x.X) && !s.ti.throughPointer(ptr.Elem(), obj)
			}
			if s.ti.throughPointer(typ, obj) {
				return false
			}
			e = x.X
		default:
			return false
		}
	}
}

// ownersRun adds the receiver type of each method that runs as its receiver's
// owner and writes anything else: that object must be the caller's too.
func (s *writeScan) ownersRun() {
	for again := true; again; {
		again = false
		for from, tos := range s.edges {
			for to := range tos {
				if s.writes[to] && !s.writes[from] {
					s.writes[from], again = true, true
				}
			}
		}
	}
	for _, u := range s.order {
		if !s.writes[u.node] || u.recv == nil || !s.called[u.node] {
			continue
		}
		if ro := paramObjs(s.ti, u.recv); len(ro) == 1 && ro[0] != nil {
			if ptr, ok := typeUnder(ro[0].Type()).(*types.Pointer); ok {
				s.kinds.add(ptr.Elem())
				s.kinds.owners = append(s.kinds.owners, ptr.Elem())
				continue
			}
		}
		s.kinds.add(nil)
		s.kinds.owners = append(s.kinds.owners, nil)
	}
}

// writeKindsOf is what fn may write through its i-th parameter, -1 being the
// receiver. byExpr says the call is a method expression, which runs as its caller.
func (t *translator) writeKindsOf(fn *types.Func, i int, byExpr bool) *writeKinds {
	return t.writeKindsVia(fn, i, byExpr, direct)
}

// What a writeKinds is about: what a call writes through a parameter itself,
// through what code behind the parameter returns to it, or, when it hands such
// code an object, anything.
const (
	direct = iota
	returned
	lentOut
	owned      // returned, but by a method on the parameter, which runs as the parameter's owner
	whole      // direct with what a receiver's owner writes, and without this package's own code
	everything // whole with this package's own code
)

func (t *translator) writeKindsVia(fn *types.Func, i int, byExpr bool, how int) *writeKinds {
	if fn == nil || t.ti == nil {
		return nil
	}
	return t.unitKindsVia(t.ti.codeIndexOf().decls[fn], i, byExpr, how)
}

func (t *translator) unitKindsVia(u *codeUnit, i int, byExpr bool, how int) *writeKinds {
	if u == nil {
		return nil
	}
	ix := t.ti.codeIndexOf()
	key := fmt.Sprintf("%p %d %v %d", u, i, byExpr, how)
	if k, ok := ix.kinds[key]; ok {
		return k
	}
	s := newWriteScan(t.ti, ix, false, true)
	s.reach(u, false)
	ps := paramObjs(t.ti, u.typ.Params)
	if i < 0 {
		ps, i = paramObjs(t.ti, u.recv), 0
	}
	if len(ps) > 0 {
		s.hold(ps[min(i, len(ps)-1)])
	}
	if how == whole || how == everything {
		s.whole, s.apart = true, how == whole
	} else if how != direct {
		s.behind = true
		s.run(false)
		via := s
		s = newWriteScan(t.ti, ix, false, true)
		s.given, s.every, s.methods = via, how == lentOut, how == owned
		s.reach(u, false)
	}
	s.kinds = &writeKinds{}
	s.asCaller[u.node] = byExpr || u.recv == nil
	s.run(false)
	s.ownersRun()
	k := s.kinds
	if k.typs, k.wide = ix.withMethods(), s.given != nil && s.widens(); s.given != nil && !s.gave {
		k = &writeKinds{}
	}
	k.gave, k.puts = s.gave, s.puts
	ix.kinds[key] = k
	return k
}

// lendsToCode: fn may hand an object to code its i-th parameter leads to, -1
// being the receiver.
func (t *translator) lendsToCode(fn *types.Func, i int) bool {
	k := t.writeKindsVia(fn, i, false, lentOut)
	return k == nil || k.gave
}

// movesOf is the types of the memory fn may store a reference in, when each
// thing it is handed may lead to one. nil stands for every type.
func (t *translator) movesOf(fn *types.Func) *writeKinds {
	ix := t.ti.codeIndexOf()
	key := fmt.Sprintf("%p moves", fn)
	if k, ok := ix.kinds[key]; ok {
		return k
	}
	var k *writeKinds
	if u := ix.decls[fn]; u != nil {
		s := newWriteScan(t.ti, ix, false, true)
		s.moves, s.apart = &writeKinds{}, true
		s.reach(u, false)
		for _, o := range append(paramObjs(t.ti, u.recv), paramObjs(t.ti, u.typ.Params)...) {
			s.hold(o)
		}
		s.run(false)
		k = s.moves
		k.boxes = s.boxes
		if mk := t.makesOf(fn); !k.made { // new memory, filled after it was made
			k.made = mk == nil || mk.any || slices.ContainsFunc(k.list, mk.has)
		}
	}
	ix.kinds[key] = k
	return k
}

// boxesOf is the types of the new values in which fn's code may put what it is
// handed: the memory it stores in, and structs, arrays and lists it passes on.
func (t *translator) boxesOf(fn *types.Func) *writeKinds {
	moves, k := t.movesOf(fn), &writeKinds{}
	if moves == nil || moves.any {
		k.any = true
		return k
	}
	for _, typ := range append(slices.Clone(moves.list), moves.boxes...) {
		if typ == types.Typ[types.Invalid] {
			typ = nil
		}
		k.add(typ)
	}
	return k
}

// makesOf is the types of the memory that fn's code makes, or
// finds in a variable of its package. nil stands for every type.
func (t *translator) makesOf(fn *types.Func) *writeKinds {
	ix := t.ti.codeIndexOf()
	key := fmt.Sprintf("%p makes", fn)
	if k, ok := ix.kinds[key]; ok {
		return k
	}
	var k *writeKinds
	if u := ix.decls[fn]; u != nil {
		k = &writeKinds{exact: true}
		s := newWriteScan(t.ti, ix, true, true)
		s.reach(u, false)
		for i := 0; i < len(s.order) && !k.any; i++ {
			s.makes(s.order[i], k)
		}
	}
	ix.kinds[key] = k
	return k
}

// makes adds to k what the body u makes, and reaches the bodies it calls.
func (s *writeScan) makes(u *codeUnit, k *writeKinds) {
	made := func(typ types.Type) { k.add(typ) } // of plain numbers too: a rule may read them
	seen := map[types.Type]bool{}
	var found func(typ types.Type) // memory made elsewhere: all that typ leads to
	found = func(typ types.Type) {
		if typ == nil || types.IsInterface(typ) && !isRealmValueType(typ) {
			k.add(nil)
		}
		if typ == nil || seen[typ] || isRealmValueType(typ) {
			return
		}
		seen[typ] = true
		switch u := typeUnder(typ).(type) {
		case *types.Pointer:
			made(u.Elem())
			found(u.Elem())
		case *types.Slice:
			made(typ)
			found(u.Elem())
		case *types.Array:
			found(u.Elem())
		case *types.Map:
			made(typ)
			found(u.Key())
			found(u.Elem())
		case *types.Struct:
			for i := range u.NumFields() {
				found(u.Field(i).Type())
			}
		case *types.Tuple:
			for i := range u.Len() {
				found(u.At(i).Type())
			}
		}
	}
	if u.body == nil {
		k.add(nil)
		return
	}
	ast.Inspect(u.body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.CompositeLit, *ast.SliceExpr:
			typ := s.ti.typeOfAST(x.(ast.Expr))
			made(typ)
			if p, ok := typeUnder(typ).(*types.Pointer); ok { // {} for &T{} in a list
				made(p.Elem())
			}
		case *ast.Ident:
			v, ok := s.ti.objectOf(x).(*types.Var)
			switch {
			case !ok || v.IsField() || s.plainError(v):
			case isPkgLevel(v):
				made(v.Type())
				found(v.Type())
			case valueAgg(v.Type()) || s.ix.addr[v]:
				made(v.Type())
			}
		case *ast.CallExpr:
			typ := s.ti.typeOfAST(x)
			id, _ := ast.Unparen(x.Fun).(*ast.Ident)
			if s.ti.isTypeAST(x.Fun) || id != nil && builtinObject(s.ti.objectOf(id)) != "" {
				switch u := typeUnder(typ).(type) { // new, make, append, a conversion
				case *types.Pointer:
					made(u.Elem())
				case *types.Slice, *types.Map:
					made(typ)
				}
				if b := s.ti.builtinAST(x.Fun); b == "print" || b == "println" { // String and Error run
					for _, c := range s.ti.printed(x) {
						cs, _ := s.callees(c)
						for _, c := range cs {
							s.reach(c.unit, false)
						}
					}
				}
				return true
			}
			if sig, _ := typeUnder(s.ti.typeOfAST(x.Fun)).(*types.Signature); sig != nil && sig.Variadic() {
				made(sig.Params().At(sig.Params().Len() - 1).Type())
			}
			cs, all := s.callees(x)
			for _, c := range cs {
				s.reach(c.unit, false)
			}
			if !all {
				found(typ)
			}
		case *ast.FuncLit, *ast.KeyValueExpr:
			// a closure is no memory a rule can name; a field's literal is asked
		default:
			unlisted(x, kBuilds|kRuns) // a variable is an Ident of its own
		}
		return true
	})
}

// insideOf is what memory of type typ holds.
func insideOf(typ types.Type) types.Type {
	switch u := typeUnder(typ).(type) {
	case *types.Slice:
		return u.Elem()
	case *types.Map:
		return types.NewStruct([]*types.Var{types.NewField(0, nil, "k", u.Key(), false), types.NewField(0, nil, "v", u.Elem(), false)}, nil)
	}
	return typ
}

// mayThrow: fn may panic with what its i-th parameter leads to, -1 being the
// receiver. A native function has no body here and throws nothing it is handed.
func (t *translator) mayThrow(fn *types.Func, i int) bool {
	ix := t.ti.codeIndexOf()
	u := ix.decls[fn]
	if u == nil {
		return false
	}
	key := fmt.Sprintf("%p %d throws", fn, i)
	ps := paramObjs(t.ti, u.typ.Params)
	if i < 0 {
		ps, i = paramObjs(t.ti, u.recv), 0
	}
	if len(ps) == 0 || ps[min(i, len(ps)-1)] == nil {
		return false
	}
	k, ok := ix.answers[key]
	if !ok {
		s := newWriteScan(t.ti, ix, false, true)
		s.lending = true // what code it is handed returns counts too
		s.reach(u, false)
		s.hold(ps[min(i, len(ps)-1)])
		s.run(false)
		k = s.thrown
		ix.answers[key] = k
	}
	return k
}

// mayReturn: the given result of fn may be what its i-th parameter leads to, -1
// being the receiver, or what code behind that returns; inside: or a new object
// that leads there.
func (t *translator) mayReturn(fn *types.Func, i, result int) (self, inside bool) {
	ix := t.ti.codeIndexOf()
	u := ix.decls[fn]
	if fn == nil || u == nil {
		return true, true
	}
	ps := paramObjs(t.ti, u.typ.Params)
	if i < 0 {
		ps, i = paramObjs(t.ti, u.recv), 0
	}
	if len(ps) == 0 || ps[min(i, len(ps)-1)] == nil {
		return false, false // it has no name
	}
	key := fmt.Sprintf("%p %v %d returns", fn, ps[min(i, len(ps)-1)].Pos(), result)
	self, ok := ix.answers[key]
	inside = ix.answers[key+" inside"]
	if !ok {
		s := newWriteScan(t.ti, ix, false, true)
		s.lending = true
		s.reach(u, false)
		s.hold(ps[min(i, len(ps)-1)])
		s.run(false)
		sig := fn.Type().(*types.Signature)
		self = result >= sig.Results().Len() || s.results[u.node][result]
		wraps := result >= sig.Results().Len() || s.reachesStored(sig.Results().At(result).Type(), map[types.Type]bool{}) ||
			self && s.reachesBox(sig.Results().At(result).Type(), map[types.Type]bool{})
		inside = self || wraps
		if self && result < sig.Results().Len() && isFuncType(sig.Results().At(result).Type()) && !typeReaches(ps[min(i, len(ps)-1)].Type(), nil, func(h types.Type) bool { return isFuncType(h) || types.IsInterface(h) }) {
			self, wraps = false, true // a new function that captured it
		}
		ix.answers[key], ix.answers[key+" inside"], ix.answers[key+" wraps"] = self, inside, wraps
	}
	return self, inside
}

// mayWrap: the given result of the method fn may be a new object that leads to
// the receiver's memory, whether or not it may also be a part of it.
func (t *translator) mayWrap(fn *types.Func, result int) bool {
	self, inside := t.mayReturn(fn, -1, result)
	ix := t.ti.codeIndexOf()
	if u := ix.decls[fn]; u != nil && self {
		if ps := paramObjs(t.ti, u.recv); len(ps) > 0 && ps[0] != nil {
			return ix.answers[fmt.Sprintf("%p %v %d returns wraps", fn, ps[0].Pos(), result)]
		}
	}
	return inside
}

func isFuncType(typ types.Type) bool {
	_, ok := typeUnder(typ).(*types.Signature)
	return ok
}

// caught: code of others may recover a panic of fd and so hold what it threw.
// A panic that leaves its realm cannot be recovered, so what only functions
// entered with cross run is safe; what others may run in this realm is not.
func (t *translator) caught(fd *gnolang.FuncDecl) bool {
	ix := t.ti.codeIndexOf()
	fn := t.funcObject(fd)
	if fn == nil {
		return true
	}
	if ix.caught == nil {
		ix.caught = map[*types.Func]bool{}
		for _, u := range ix.own {
			fd, ok := u.node.(*ast.FuncDecl)
			if !ok {
				t.runsCaught(u.body, false)
				continue
			}
			f, _ := t.ti.objectOf(fd.Name).(*types.Func)
			if f == nil || len(ix.values[f]) > 0 || u.recv != nil || fd.Name.IsExported() && !crossing(f.Type()) {
				t.noteCaught(f)
			}
			t.runsCaught(u.body, false)
		}
	}
	return ix.caught[fn] || ix.recovers
}

func (t *translator) noteCaught(fn *types.Func) {
	ix := t.ti.codeIndexOf()
	if fn == nil || ix.caught[fn] {
		return
	}
	ix.caught[fn] = true
	if u := ix.decls[fn]; u != nil {
		t.runsCaught(u.body, true)
	}
}

// runsCaught notes what body calls where a panic may be caught: everywhere
// when all, else in a function literal and in a body that defers others' code.
func (t *translator) runsCaught(body *ast.BlockStmt, all bool) {
	ix := t.ti.codeIndexOf()
	ast.Inspect(body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.FuncLit:
			t.runsCaught(x.Body, true)
			return all
		case *ast.DeferStmt:
			if all {
				break
			}
			var id *ast.Ident
			switch f := ast.Unparen(x.Call.Fun).(type) {
			case *ast.Ident:
				id = f
			case *ast.SelectorExpr:
				id = f.Sel
			case *ast.FuncLit:
				return true
			default:
				unlisted(f, 0) // no name: it may recover
			}
			fn, _ := t.ti.objectOf(id).(*types.Func)
			if fn == nil || fn.Pkg() != t.ti.pkg {
				ix.recovers = true // it may recover for us
			}
		case *ast.CallExpr:
			if b := t.ti.builtinAST(x.Fun); b == "recover" || b == "revive" {
				ix.recovers = true
			}
			var id *ast.Ident
			switch f := ast.Unparen(x.Fun).(type) {
			case *ast.Ident:
				id = f
			case *ast.SelectorExpr:
				id = f.Sel
			default:
				unlisted(f, 0) // caught has the functions used as values, and the literals are visited
			}
			if fn, ok := t.ti.objectOf(id).(*types.Func); ok && all && fn.Pkg() == t.ti.pkg {
				t.noteCaught(fn)
			}
		default:
			unlisted(x, kRuns) // a deferred call is a node of its own
		}
		return true
	})
}

// has: an object of type typ (what a pointer points to) is, holds inline or is
// part of memory of one of these types.
func (k *writeKinds) has(typ types.Type) bool {
	if k == nil || k.any || typ == nil {
		return true
	}
	if ptr, ok := typeUnder(typ).(*types.Pointer); ok {
		typ = ptr.Elem()
	}
	if types.IsInterface(typ) {
		return len(k.list) > 0
	}
	for _, m := range k.list {
		switch u := typeUnder(m).(type) {
		case *types.Map:
			if types.IdenticalIgnoreTags(typeUnder(typ), u) {
				return true
			}
		case *types.Slice:
			if backs(typ, u) {
				return true
			}
		default:
			if memoryHas(typ, m) || memoryHas(m, typ) {
				return true
			}
		}
	}
	return false
}

// leads: a value of type typ may lead, through any number of references, to
// memory of one of these types.
func (k *writeKinds) leads(typ types.Type) bool {
	seen := map[types.Type]bool{}
	var walk func(types.Type) bool
	walk = func(typ types.Type) bool {
		if k.has(typ) {
			return true
		}
		if seen[typ] {
			return false
		}
		seen[typ] = true
		switch u := typeUnder(typ).(type) {
		case *types.Pointer:
			return walk(u.Elem())
		case *types.Slice:
			return walk(u.Elem())
		case *types.Array:
			return walk(u.Elem())
		case *types.Map:
			return walk(u.Key()) || walk(u.Elem())
		case *types.Struct:
			for i := 0; i < u.NumFields(); i++ {
				if walk(u.Field(i).Type()) {
					return true
				}
			}
			return false
		case *types.Basic:
			return false
		}
		return true // an interface, a function: anything may be behind it
	}
	return walk(typ)
}

// backs: memory of type typ is, or has inline in it, an array a slice of type
// sl may point to. A field that is itself a slice only leads to one.
func backs(typ types.Type, sl *types.Slice) bool {
	in := func(elem types.Type) bool {
		if types.IdenticalIgnoreTags(typeUnder(elem), typeUnder(sl.Elem())) {
			return true
		}
		switch typeUnder(elem).(type) {
		case *types.Struct, *types.Array:
			return backs(elem, sl)
		}
		return false
	}
	switch u := typeUnder(typ).(type) {
	case *types.Slice:
		return in(u.Elem())
	case *types.Array:
		return in(u.Elem())
	case *types.Struct:
		for i := 0; i < u.NumFields(); i++ {
			switch typeUnder(u.Field(i).Type()).(type) {
			case *types.Struct, *types.Array:
				if backs(u.Field(i).Type(), sl) {
					return true
				}
			}
		}
	}
	return false
}
