package main

// The one answer to "may this call change what these places reach?". A scan
// over go/types objects, in no particular order, of every body the call may
// run. What it cannot follow counts as a write.

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"maps"
	"slices"
)

// codeUnit is one body the scan may run: a function, a method or a literal.
type codeUnit struct {
	node ast.Node // *ast.FuncDecl or *ast.FuncLit
	sig  *types.Signature
	typ  *ast.FuncType
	recv *ast.FieldList
	body *ast.BlockStmt
}

// valueUse is one place that uses a function as a value: a method's receiver
// there (a type in T.M), the value's type, and whether it is this package's
// code or a variable's first value.
type valueUse struct {
	recv     ast.Expr
	typ      types.Type
	own, top bool
}

// codeIndex is every body, function value and type the checked packages hold.
type codeIndex struct {
	decls    map[*types.Func]*codeUnit
	lits     map[*ast.FuncLit]*codeUnit
	values   map[*types.Func][]valueUse // functions and methods used as values
	named    []*types.Named
	structs  []types.Type                // the struct types with no name that get methods by embedding
	given    map[types.Object][]ast.Expr // what each variable is assigned; a nil entry is not known
	addr     map[types.Object]bool       // variables a pointer may lead to
	pointed  map[types.Object]bool       // addr, without a slice variable that is only sliced
	captured map[types.Object]bool       // variables a function literal reaches out to
	leaves   map[types.Object]bool       // variables whose reference something else may get (keepsToItself)
	own      []*codeUnit                 // this package's bodies, and its variables' first values
	answers  map[string]bool             // mayWrite's answers
	onLent   map[string]bool             // of those, the calls that write what they are handed, as a library
	kinds    map[string]*writeKinds      // writeKindsOf's answers
	valued   map[string]bool             // functions whose value left (leaves), shared by the passes
	handed   map[string]bool             // of those, the ones no fitted contract covers
	kept     *writeScan                  // what this package's own code may keep of the fixed state
	users    map[string][]*types.Func    // startOnly: by name, the functions that name a function

	libKeeps  map[ast.Node]bool          // keptLits' answer
	spotIn    map[ast.Node]*ast.FuncDecl // the function around a realm's literal that nothing keeps
	unitKinds map[string]*writeKinds
	runs      map[*types.Func]*ourRuns
	unitKept  map[string]bool

	only   map[*types.Interface]bool         // onlyHere's answers
	prints map[*ast.CallExpr][]*ast.CallExpr // printed's answers

	caught   map[*types.Func]bool // functions whose panic others may recover
	recovers bool                 // this package, or what it defers, recovers
}

// writeScan watches a set of places through every body a call may run.
type writeScan struct {
	ti      *typeIndex
	ix      *codeIndex
	frozen  bool                      // every /p/ package variable is watched too
	mine    bool                      // and so is every one of this package
	libs    bool                      // code run on a library's start value is followed too (asLibrary)
	onLent  bool                      // the write is one such code makes to what it was handed
	made    *writeScan                // when set, only what the code it knows to run as a library makes is watched
	gives   bool                      // such code gives out something it may have made
	open    bool                      // a function value may be one no checked package holds
	held    map[types.Object]bool     // variables that may hold a watched reference
	results map[ast.Node]map[int]bool // the same for each result of a body
	stored  []types.Type              // types of memory a watched reference was stored in
	boxes   []types.Type              // types of new values, kept by name or passed on, that hold one
	units   map[ast.Node]*codeUnit    // the bodies reached
	order   []*codeUnit
	thrown  bool // a panic may carry a watched reference to recover
	changed bool
	wrote   bool
	wroteAt token.Pos // the first write, in this package's code

	callers map[ast.Node]bool // the bodies that may run as the caller, not as a watched object's owner
	asOwner bool              // the body being walked runs only as a watched object's owner
	mixed   bool              // the caller's code may have put a watched reference in an object of its own
	lent    *writeScan        // what the caller handed to a body that runs as the owner
	lending bool              // this scan is another's lent
	behind  bool              // what code it is handed returns is handed code too
	given   *writeScan        // when set, the scan that knows the code the caller handed over: what that returns is watched
	gave    bool              // such code returned a reference, or, with every, was handed one
	methods bool              // given: a method on what the caller handed over is such code too
	puts    bool              // with methods: one writes what it is handed and the caller did not make
	every   bool              // every reference is watched: what is written at all

	apart    bool                           // code handed over and not known here is another's part (runsForeign)
	whole    bool                           // with kinds: every write of the library's own code, whoever it runs as
	moves    *writeKinds                    // when set, the types of the memory a watched reference is stored in
	kinds    *writeKinds                    // when set, what is written is collected here (writekinds.go)
	at       *codeUnit                      // the body being walked
	asCaller map[ast.Node]bool              // the bodies that may run as whoever calls them
	called   map[ast.Node]bool              // the bodies another one calls
	edges    map[ast.Node]map[ast.Node]bool // which bodies each one may run
	writes   map[ast.Node]bool              // the bodies that write
}

// lend watches what the caller hands to c, which runs as the owner of its receiver.
func (s *writeScan) lend(c callee) {
	if s.lent == nil {
		s.lent = newWriteScan(s.ti, s.ix, true, true)
		s.lent.lending = true
	}
	n := len(s.lent.order)
	s.lent.reach(c.unit, false)
	s.changed = s.changed || len(s.lent.order) > n
	for _, o := range paramObjs(s.ti, c.unit.typ.Params) {
		if o != nil && holdsRef(o.Type()) && !s.lent.held[o] {
			s.lent.hold(o)
			s.changed = true
		}
	}
}

// mayBeLent: e may be an object the caller handed over, or a library's own.
func (s *writeScan) mayBeLent(e ast.Expr) bool {
	if s.lent == nil {
		return true
	}
	s.lent.run(false)
	return s.lent.holds(e) || s.lent.place(e)
}

// write records a write to a watched place, unless its owner makes it. place is
// what is assigned to, or nil with the type of the slice or map written.
func (s *writeScan) write(place ast.Expr, typ types.Type) {
	if s.kinds == nil {
		if place != nil {
			s.first(place)
		}
		s.wrote = s.wrote || !s.asOwner
		return
	}
	if place != nil {
		if !s.whole && s.ownReceiver(place) {
			return
		}
		typ = s.written(place)
	}
	s.note(typ)
}

// first keeps where the first write stands, if that is this package's code.
func (s *writeScan) first(n ast.Node) {
	if (s.mine || s.lending) && !s.wrote && slices.Contains(s.ix.own, s.at) {
		s.wroteAt = n.Pos()
	}
}

// note collects a write to memory of type typ, nil when it is not known.
func (s *writeScan) note(typ types.Type) {
	s.wrote = true
	if s.kinds != nil {
		s.writes[s.at.node] = true
		s.changed = s.kinds.add(typ) || s.changed
	}
}

// runs notes that the body being walked may run c, as its receiver's owner or not.
func (s *writeScan) runs(c callee) {
	if s.kinds == nil || s.at == nil || c.unit == nil {
		return
	}
	to := c.unit.node
	if s.edges[s.at.node] == nil {
		s.edges[s.at.node] = map[ast.Node]bool{}
	}
	s.edges[s.at.node][to], s.called[to] = true, true
	if owner := c.recv != nil && !c.expr && c.fn != nil && c.fn.Pkg() != nil && isLibPath(c.fn.Pkg().Path()); !owner && !s.asCaller[to] {
		s.asCaller[to], s.changed = true, true
	}
}

// mix is called where a watched reference goes into an object.
func (s *writeScan) mix() {
	if !s.asOwner && !s.mixed {
		s.mixed, s.changed = true, true
	}
}

// ownerRuns: the VM runs a /p/ method on a stored object as that object's
// owner. recv must be the watched pointer, not one to an object that holds it,
// and with a watched argument beside it, no object of the caller's.
func (s *writeScan) ownerRuns(c callee) bool {
	if s.kinds != nil || s.frozen || s.mine || s.mixed || c.expr || c.fn == nil || c.recv == nil || c.fn.Pkg() == nil || !isLibPath(c.fn.Pkg().Path()) ||
		!isPointer(c.fn.Type().(*types.Signature).Recv().Type()) || !c.pass && !s.holds(c.recv) || s.anyHolds(c.args) && (!s.asOwner || s.mayBeLent(c.recv)) {
		return false
	}
	typ := s.ti.typeOfAST(c.recv)
	if typ != nil && types.IsInterface(typ) {
		typ = types.NewPointer(c.typ)
	}
	if typ == nil {
		return false
	}
	_, path, _ := types.LookupFieldOrMethod(typ, true, c.fn.Pkg(), c.fn.Name())
	for i := 0; i < len(path)-1; i++ { // the embedded field that holds the receiver
		if ptr, ok := typeUnder(typ).(*types.Pointer); ok {
			typ = ptr.Elem()
		}
		st, ok := typeUnder(typ).(*types.Struct)
		if !ok {
			return false
		}
		typ = st.Field(path[i]).Type()
	}
	return len(path) > 0 && isPointer(typ)
}

// asLibrary: the VM runs c as a library, for its receiver, or the function value
// fun, is a library's start value or made by code that ran on one. Such code
// may write only what is the library's, and what it makes is the library's.
func (s *writeScan) asLibrary(c callee, fun ast.Expr) bool {
	if !s.libs || s.lending || c.unit == nil {
		return false
	}
	return s.runsAsHeld(c, fun)
}

// runsAsHeld: c runs as the owner of a watched reference: its receiver, or the
// value that is called.
func (s *writeScan) runsAsHeld(c callee, fun ast.Expr) bool {
	if c.fn == nil {
		return fun != nil && s.holds(fun)
	}
	r := c.fn.Signature().Recv()
	if c.expr || !runsAsOwner(r) {
		return false
	}
	if c.recv == nil {
		return fun != nil && s.holds(fun)
	}
	if c.pass || isPointer(r.Type()) && s.place(c.recv) {
		return true
	}
	typ := s.ti.typeOfAST(c.recv)
	if _, path, _ := types.LookupFieldOrMethod(typ, true, c.fn.Pkg(), c.fn.Name()); isPointer(r.Type()) && len(path) == 1 && !isPointer(typ) && !types.IsInterface(typ) {
		return false // the address of the caller's own variable
	}
	return s.holds(c.recv)
}

// runsAsOwner: a method with receiver r runs as the owner of what r refers to.
// Another kind of receiver is a copy, and its caller's.
func runsAsOwner(r *types.Var) bool {
	if r == nil {
		return false
	}
	switch typeUnder(r.Type()).(type) {
	case *types.Pointer, *types.Slice, *types.Map, *types.Signature:
		return true
	}
	return false
}

// runAsLibrary follows what c, which runs as a library, does to what it is handed.
func (s *writeScan) runAsLibrary(c callee) {
	units, held := 0, 0
	if s.lent != nil {
		units, held = len(s.lent.order), len(s.lent.held)
	}
	s.lend(c)
	if len(s.lent.order) > units || len(s.lent.held) > held {
		s.lent.run(true)
	}
	if s.lent.wrote && !s.wrote {
		s.wrote, s.onLent, s.wroteAt = true, true, s.lent.wroteAt
	}
}

// toLent: x, in code that runs as a library, hands a to the caller's own code.
func (s *writeScan) toLent(x *ast.CallExpr, a ast.Expr) bool {
	by := s
	if s.made != nil {
		by = s.made
	}
	if !by.libs || by.lent == nil || s.at == nil || by.lent.units[s.at.node] == nil || !holdsRef(s.ti.typeOfAST(a)) || !by.lent.callersCode(x) {
		return false
	}
	by.gives = true
	return true
}

// keepsLibraryMade: running u may put in a variable, or in memory, what code
// that runs as a library made. The VM stops the run that leaves it in a realm.
func (ix *codeIndex) keepsLibraryMade(ti *typeIndex, u *codeUnit) bool {
	kept := ix.keptByOwn(ti)
	if !kept.gives {
		return false
	}
	s := newWriteScan(ti, ix, false, true)
	s.made = kept
	s.reach(u, false)
	s.run(false)
	for o := range s.held {
		if v, ok := o.(*types.Var); ok && isPkgLevel(v) {
			return true
		}
	}
	return len(s.stored) > 0
}

func (ti *typeIndex) codeIndexOf() *codeIndex {
	if ti.shares == nil {
		ti.shares = &packageCheck{}
	}
	if ti.shares.code != nil {
		return ti.shares.code
	}
	ix := &codeIndex{decls: map[*types.Func]*codeUnit{}, lits: map[*ast.FuncLit]*codeUnit{}, values: map[*types.Func][]valueUse{}, given: map[types.Object][]ast.Expr{}, addr: map[types.Object]bool{}, pointed: map[types.Object]bool{}, answers: map[string]bool{}, onLent: map[string]bool{}, kinds: map[string]*writeKinds{}, valued: map[string]bool{}, handed: map[string]bool{}, unitKinds: map[string]*writeKinds{}, unitKept: map[string]bool{}}
	ti.shares.code = ix
	seen := map[*types.Named]bool{}
	index := func(files []*ast.File, own bool) {
		called := map[ast.Expr]bool{}
		give := func(l, r ast.Expr) {
			id, ok := ast.Unparen(l).(*ast.Ident)
			if sel, isSel := ast.Unparen(l).(*ast.SelectorExpr); isSel {
				id, ok = sel.Sel, true // another package's variable, or a field
			}
			if ok {
				if o := ti.objectOf(id); o != nil {
					ix.given[o] = append(ix.given[o], r)
				}
			}
		}
		giveAll := func(ls, rs []ast.Expr) {
			for i, l := range ls {
				if len(ls) == len(rs) {
					give(l, rs[i])
				} else if len(rs) > 0 {
					give(l, nil)
				}
			}
		}
		selOf := map[*ast.Ident]*ast.SelectorExpr{}
		namedAs := map[ast.Expr]bool{}
		for _, f := range files {
			for _, d := range f.Decls {
				if gd, ok := d.(*ast.GenDecl); ok && own && gd.Tok == token.VAR {
					body := &ast.BlockStmt{List: []ast.Stmt{&ast.DeclStmt{Decl: gd}}}
					ix.own = append(ix.own, &codeUnit{node: gd, typ: &ast.FuncType{}, body: body})
				}
			}
			var fd *ast.FuncDecl
			ast.Inspect(f, func(n ast.Node) bool {
				switch x := n.(type) {
				case *ast.SelectorExpr:
					selOf[x.Sel] = x
					if fn, ok := ti.objectOf(x.Sel).(*types.Func); ok {
						typ := ti.typeOfAST(x.X)
						if r := fn.Type().(*types.Signature).Recv(); r != nil && isPointer(r.Type()) && !isPointer(typ) {
							// Through an embedded pointer, the variable's own address is not taken.
							if !ti.throughPointer(typ, fn) {
								ix.addr[ti.direct(x.X)], ix.pointed[ti.direct(x.X)] = true, true
							}
						}
					}
				case *ast.TypeSpec:
					namedAs[x.Type] = !x.Assign.IsValid()
				case *ast.StructType:
					if typ := ti.typeOfAST(x); typ != nil && !namedAs[x] && types.NewMethodSet(types.NewPointer(typ)).Len() > 0 {
						ix.structs = append(ix.structs, typ)
					}
				case *ast.SliceExpr:
					ix.addr[ti.direct(x.X)] = true
					if _, isSlice := typeUnder(ti.typeOfAST(x.X)).(*types.Slice); !isSlice {
						ix.pointed[ti.direct(x.X)] = true
					}
				case *ast.AssignStmt:
					giveAll(x.Lhs, x.Rhs)
				case *ast.RangeStmt:
					giveAll([]ast.Expr{x.Key, x.Value}, []ast.Expr{nil})
				case *ast.UnaryExpr:
					if x.Op == token.AND {
						give(x.X, nil)
						ix.addr[ti.direct(x.X)], ix.pointed[ti.direct(x.X)] = true, true
					}
				case *ast.ValueSpec:
					for i, id := range x.Names {
						if len(x.Values) == len(x.Names) {
							give(id, x.Values[i])
						} else if len(x.Values) > 0 {
							give(id, nil)
						}
					}
				case *ast.Field: // a parameter or result: the caller or a return gives it
					for _, id := range x.Names {
						give(id, nil)
					}
				case *ast.FuncDecl:
					fd = x
					if fn, ok := ti.objectOf(x.Name).(*types.Func); ok && x.Body != nil {
						ix.decls[fn] = &codeUnit{x, fn.Type().(*types.Signature), x.Type, x.Recv, x.Body}
						if own {
							ix.own = append(ix.own, ix.decls[fn])
						}
					}
				case *ast.FuncLit:
					sig, _ := typeUnder(ti.typeOfAST(x)).(*types.Signature)
					ix.lits[x] = &codeUnit{x, sig, x.Type, nil, x.Body}
				case *ast.CallExpr:
					switch fun := ast.Unparen(x.Fun).(type) {
					case *ast.Ident:
						called[fun] = true
					case *ast.SelectorExpr:
						called[fun.Sel] = true
					default:
						unlisted(fun, 0) // no name to mark as called
					}
				case *ast.Ident:
					switch o := ti.objectOf(x).(type) {
					case *types.Func:
						if !called[x] && o.Pos() != x.Pos() {
							top := fd == nil || x.Pos() > fd.End()
							use := valueUse{typ: o.Type(), own: own, top: top}
							if sel := selOf[x]; sel != nil {
								use.recv, use.typ = sel.X, ti.typeOfAST(sel)
							}
							ix.values[o] = append(ix.values[o], use)
						}
					case *types.TypeName:
						if nt, ok := types.Unalias(o.Type()).(*types.Named); ok && !seen[nt] {
							seen[nt] = true
							ix.named = append(ix.named, nt)
						}
					}
				case *ast.TypeSwitchStmt:
					for _, c := range x.Body.List {
						if o := ti.implicitOf(c); o != nil {
							ix.given[o] = append(ix.given[o], nil)
						}
					}
				case *ast.IncDecStmt: // a number is no reference and no function
				default:
					unlisted(x, kWrites|kBinds|kRuns) // the parts are visited
				}
				return true
			})
		}
	}
	for _, files := range ti.impAST {
		index(files, false)
	}
	index(ti.goFiles, true)
	for fn, uses := range maps.Clone(ix.values) { // f := s.Keep, s an interface: each of its types' own
		if r := fn.Signature().Recv(); r != nil && types.IsInterface(r.Type()) {
			for _, m := range ix.methodsFor(fn) {
				if m.fn != nil {
					ix.values[m.fn] = append(ix.values[m.fn], uses...)
				}
			}
		}
	}
	return ix
}

// method is one type's body for a method, nil when it has none.
type method struct {
	unit *codeUnit
	fn   *types.Func
	typ  types.Type
	// inner: an interface may hold typ inside one of via, which embeds another.
	inner bool
	via   []types.Type
}

// withMethods are the checked types that may have methods, but no interfaces.
func (ix *codeIndex) withMethods() (out []types.Type) {
	for _, nt := range ix.named {
		if !types.IsInterface(nt) {
			out = append(out, nt)
		}
	}
	return append(out, ix.structs...)
}

func (ix *codeIndex) implementers(it *types.Interface) (out []types.Type) {
	for _, typ := range ix.withMethods() {
		if types.Implements(types.NewPointer(typ), it) {
			out = append(out, typ)
		}
	}
	return out
}

// methodsFor is each checked type's body for the interface method fn. A type may
// have fn from an interface it embeds, whose types need not implement fn's own.
func (ix *codeIndex) methodsFor(fn *types.Func) (out []method) {
	if it, _ := typeUnder(fn.Signature().Recv().Type()).(*types.Interface); it == nil {
		return []method{{}}
	}
	type one struct {
		fn  *types.Func
		typ types.Type
	}
	at := map[one]int{}
	seen := map[*types.Func]bool{fn: true}
	var via []types.Type
	for todo := []*types.Func{fn}; len(todo) > 0; todo = todo[1:] {
		for _, typ := range ix.implementers(typeUnder(todo[0].Signature().Recv().Type()).(*types.Interface)) {
			o, _, _ := types.LookupFieldOrMethod(types.NewPointer(typ), true, fn.Pkg(), fn.Name())
			m, _ := o.(*types.Func)
			if m != nil && types.IsInterface(m.Signature().Recv().Type()) {
				via = append(via, typ)
				if !seen[m] {
					seen[m] = true
					todo = append(todo, m)
				}
				continue
			}
			i, ok := at[one{m, typ}]
			if !ok {
				i = len(out)
				at[one{m, typ}] = i
				out = append(out, method{fn: m, typ: typ})
				if m != nil {
					out[i].unit = ix.decls[m]
				}
			}
			out[i].inner = out[i].inner || todo[0] != fn
		}
	}
	for i := range out {
		if out[i].inner {
			out[i].via = via
		}
	}
	return out
}

// onlyHere: only the package that declares the interface of fn makes types for
// it, as a method of it is hidden and no type another package can embed has it.
func (ix *codeIndex) onlyHere(fn *types.Func) bool {
	it, _ := typeUnder(fn.Signature().Recv().Type()).(*types.Interface)
	if it == nil {
		return false
	}
	if yes, ok := ix.only[it]; ok {
		return yes
	}
	if ix.only == nil {
		ix.only = map[*types.Interface]bool{}
	}
	yes := false
	for i := range it.NumMethods() {
		m := it.Method(i)
		yes = yes || !m.Exported() && m.Pkg() != nil && !slices.ContainsFunc(m.Pkg().Scope().Names(), func(name string) bool {
			tn, ok := m.Pkg().Scope().Lookup(name).(*types.TypeName)
			if !ok || !tn.Exported() {
				return false
			}
			o, _, _ := types.LookupFieldOrMethod(tn.Type(), true, m.Pkg(), m.Name())
			_, has := o.(*types.Func)
			return has
		})
	}
	ix.only[it] = yes // for an interface that embeds itself through a type
	for _, typ := range ix.implementers(it) {
		for i := 0; yes && i < it.NumMethods(); i++ {
			o, _, _ := types.LookupFieldOrMethod(types.NewPointer(typ), true, it.Method(i).Pkg(), it.Method(i).Name())
			if m, _ := o.(*types.Func); m != nil && types.IsInterface(m.Signature().Recv().Type()) {
				yes = ix.onlyHere(m)
			}
		}
	}
	ix.only[it] = yes
	return yes
}

// typeOfAST is the checked type of e, in this package or an imported one.
func (ti *typeIndex) typeOfAST(e ast.Expr) types.Type {
	if ti.goInfo != nil {
		if tv, ok := ti.goInfo.Types[e]; ok {
			return tv.Type
		}
	}
	if tv, ok := ti.impTypes[e]; ok {
		return tv.Type
	}
	if id, ok := e.(*ast.Ident); ok {
		if o := ti.objectOf(id); o != nil {
			return o.Type()
		}
	}
	return nil
}

// direct is the variable e is inline in, nil when a pointer, slice or map lies
// between them.
func (ti *typeIndex) direct(e ast.Expr) types.Object {
	switch x := ast.Unparen(e).(type) {
	case *ast.Ident:
		if v, ok := ti.objectOf(x).(*types.Var); ok {
			return v
		}
	case *ast.SelectorExpr:
		if v, ok := ti.objectOf(x.Sel).(*types.Var); ok && !v.IsField() {
			return v // a package's variable
		}
		if _, ok := typeUnder(ti.typeOfAST(x.X)).(*types.Struct); ok {
			v, _ := ti.objectOf(x.Sel).(*types.Var)
			if v == nil {
				return nil
			}
			if _, _, indirect := types.LookupFieldOrMethod(ti.typeOfAST(x.X), true, v.Pkg(), v.Name()); !indirect {
				return ti.direct(x.X)
			}
		}
	case *ast.IndexExpr:
		if _, ok := typeUnder(ti.typeOfAST(x.X)).(*types.Array); ok {
			return ti.direct(x.X)
		}
	default:
		unlisted(x, 0) // nil: who asks then goes by the type
	}
	return nil
}

// throughPointer: selecting obj from a typ passes a pointer.
func (ti *typeIndex) throughPointer(typ types.Type, obj types.Object) bool {
	if typ == nil {
		return false
	}
	_, _, indirect := types.LookupFieldOrMethod(typ, true, obj.Pkg(), obj.Name())
	return indirect
}

func (ti *typeIndex) isTypeAST(e ast.Expr) bool {
	if ti.goInfo != nil {
		if tv, ok := ti.goInfo.Types[e]; ok {
			return tv.IsType()
		}
	}
	return ti.impTypes[e].IsType()
}

func typeUnder(typ types.Type) types.Type {
	if typ == nil {
		return nil
	}
	return types.Unalias(typ).Underlying()
}

// holdsRef: a value of typ may hold a reference. An unknown type may.
func holdsRef(typ types.Type) bool {
	switch u := typeUnder(typ).(type) {
	case *types.Basic:
		return u.Kind() == types.Invalid || u.Kind() == types.UnsafePointer
	case *types.Array:
		return holdsRef(u.Elem())
	case *types.Struct:
		for i := 0; i < u.NumFields(); i++ {
			if holdsRef(u.Field(i).Type()) {
				return true
			}
		}
		return false
	case *types.Tuple:
		for i := 0; i < u.Len(); i++ {
			if holdsRef(u.At(i).Type()) {
				return true
			}
		}
		return false
	}
	return true
}

// watchedVar: obj is a /p/ package variable, fixed once its package is loaded,
// or with mine one of this package.
func (s *writeScan) watchedVar(obj types.Object) bool {
	v, ok := obj.(*types.Var)
	if !ok || !isPkgLevel(v) {
		return false
	}
	return s.mine && v.Pkg() == s.ti.pkg || (s.frozen || s.libs) && v.Pkg() != s.ti.pkg && isLibPath(v.Pkg().Path())
}

// plainError: v only ever holds an errors.New result, whose one hidden field no
// code writes. Passing it on changes nothing; assigning v still does.
func (s *writeScan) plainError(v *types.Var) bool {
	for _, e := range s.ix.given[v] {
		call, ok := e.(*ast.CallExpr)
		if !ok {
			return false
		}
		sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr)
		if !ok {
			return false
		}
		fn, ok := s.ti.objectOf(sel.Sel).(*types.Func)
		if !ok || fn.FullName() != "errors.New" {
			return false
		}
	}
	return len(s.ix.given[v]) > 0
}

func isPkgLevel(v *types.Var) bool {
	return !v.IsField() && v.Pkg() != nil && v.Parent() == v.Pkg().Scope()
}

func (s *writeScan) hold(obj types.Object) {
	if obj != nil && !s.held[obj] && holdsRef(obj.Type()) {
		s.held[obj], s.changed = true, true
		if s.ix.addr[obj] {
			s.mix()
		}
	}
}

// store notes that memory of type typ, and of each type inline in it, may
// hold a watched reference.
func (s *writeScan) store(typ types.Type) {
	s.mix()
	if typ == nil {
		typ = types.Typ[types.Invalid]
	}
	if !holdsRef(typ) || s.inStore(typ) {
		return
	}
	s.stored, s.changed = append(s.stored, typ), true
	switch u := typeUnder(typ).(type) {
	case *types.Struct:
		for i := 0; i < u.NumFields(); i++ {
			s.store(u.Field(i).Type())
		}
	case *types.Array:
		s.store(u.Elem())
	}
}

func (s *writeScan) inStore(typ types.Type) bool {
	for _, m := range s.stored {
		if m == types.Typ[types.Invalid] || types.Identical(m, typ) {
			return true
		}
	}
	return false
}

// reads: memory of type typ may hold a watched reference, inline in it.
func (s *writeScan) reads(typ types.Type) bool {
	if len(s.stored) == 0 {
		return false
	}
	if typ == nil || s.inStore(typ) {
		return true
	}
	switch u := typeUnder(typ).(type) {
	case *types.Struct:
		for i := 0; i < u.NumFields(); i++ {
			if s.reads(u.Field(i).Type()) {
				return true
			}
		}
	case *types.Array:
		return s.reads(u.Elem())
	}
	return false
}

// loads: e reads memory that may hold a watched reference. A variable no
// pointer leads to is followed by name instead.
func (s *writeScan) loads(e ast.Expr) bool {
	if o := s.ti.direct(e); o != nil && !s.ix.addr[o] {
		return false
	}
	return s.reads(s.ti.typeOfAST(e))
}

// holds: the value of e may hold a reference into a watched place.
func (s *writeScan) holds(e ast.Expr) bool {
	if e == nil || !s.ti.isTypeAST(e) && !holdsRef(s.ti.typeOfAST(e)) {
		return false
	}
	if s.every {
		return true
	}
	switch x := e.(type) {
	case *ast.ParenExpr:
		return s.holds(x.X)
	case *ast.Ident:
		return s.objHolds(s.ti.objectOf(x), x)
	case *ast.SelectorExpr:
		if o := s.ti.objectOf(x.Sel); s.qualified(x) {
			return s.objHolds(o, x.Sel)
		}
		if s.ti.isTypeAST(x.X) {
			return false // a method expression
		}
		return s.place(x.X) || s.holds(x.X) || s.loads(x) || s.passes(x.X, s.ti.objectOf(x.Sel))
	case *ast.IndexExpr:
		return s.place(x.X) || s.holds(x.X) || s.loads(x)
	case *ast.StarExpr:
		return s.holds(x.X) || s.reads(s.ti.typeOfAST(x))
	case *ast.SliceExpr:
		return s.place(x.X) || s.holds(x.X)
	case *ast.TypeAssertExpr:
		return s.holds(x.X)
	case *ast.UnaryExpr:
		return x.Op == token.AND && s.newStruct(x) == nil && (s.place(x.X) || s.holds(x.X))
	case *ast.CompositeLit:
		for _, el := range x.Elts {
			if kv, ok := el.(*ast.KeyValueExpr); ok {
				if _, isStruct := typeUnder(s.ti.typeOfAST(x)).(*types.Struct); !isStruct && s.holds(kv.Key) {
					return true
				}
				el = kv.Value
			}
			if s.holds(el) {
				return true
			}
		}
		return false
	case *ast.CallExpr:
		return s.callHolds(x, -1)
	case *ast.FuncLit:
		if s.kinds != nil && !s.whole || s.kinds == nil && s.moves == nil && !s.lending {
			// What is written: its body is walked, so only what it returns matters.
			return len(s.results[x]) > 0
		}
		return s.captures(x)
	case *ast.BasicLit, *ast.BinaryExpr:
		return false
	default:
		unlisted(x, 0) // true: it may
	}
	return true
}

// captures: the literal lit uses a variable from around it that is watched.
func (s *writeScan) captures(lit *ast.FuncLit) bool {
	found := false
	ast.Inspect(lit.Body, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && !found {
			if v, ok := s.ti.objectOf(id).(*types.Var); ok && !isPkgLevel(v) && (v.Pos() < lit.Pos() || v.Pos() >= lit.End()) {
				found = s.held[v] || s.ix.addr[v] && s.reads(v.Type())
			}
		}
		return !found
	})
	return found
}

// newStruct is the literal of &T{...}: new memory, which holds what is stored in
// it but is no part of a watched place.
func (s *writeScan) newStruct(x *ast.UnaryExpr) *ast.CompositeLit {
	lit, ok := ast.Unparen(x.X).(*ast.CompositeLit)
	if !ok || x.Op != token.AND {
		return nil
	}
	if _, ok := typeUnder(s.ti.typeOfAST(lit)).(*types.Struct); !ok {
		return nil
	}
	return lit
}

// storeNew stores the fields of a new struct that a pointer leads to.
func (s *writeScan) storeNew(lit *ast.CompositeLit) {
	in := s.ti.typeOfAST(lit)
	if ptr, ok := typeUnder(in).(*types.Pointer); ok { // {} for &T{} in a list
		in = ptr.Elem()
	}
	st, ok := typeUnder(in).(*types.Struct)
	if !ok {
		return
	}
	for i, e := range lit.Elts {
		var f types.Type
		if kv, ok := e.(*ast.KeyValueExpr); ok {
			e = kv.Value
			if id, ok := kv.Key.(*ast.Ident); ok {
				for j := 0; j < st.NumFields(); j++ {
					if st.Field(j).Name() == id.Name {
						f = st.Field(j).Type()
					}
				}
			}
		} else if i < st.NumFields() {
			f = st.Field(i).Type()
		}
		if s.holds(e) {
			s.moved(in)
			if s.moves != nil && !s.moves.made {
				s.moves.made, s.changed = true, true
			}
			s.store(f)
		}
	}
}

// passes: selecting obj from base goes through an embedded field, not written
// out, that may hold a watched reference.
func (s *writeScan) passes(base ast.Expr, obj types.Object) bool {
	if base == nil || obj == nil || s.ti.isTypeAST(base) {
		return false
	}
	o := s.ti.direct(base)
	return s.passesType(s.ti.typeOfAST(base), obj, o != nil && !s.ix.addr[o])
}

// passesType is passes for a value of type typ; byName says it is inline in a
// variable that is followed by name.
func (s *writeScan) passesType(typ types.Type, obj types.Object, byName bool) bool {
	if typ == nil || len(s.stored) == 0 {
		return false
	}
	_, path, _ := types.LookupFieldOrMethod(typ, true, obj.Pkg(), obj.Name())
	for i := 0; i < len(path)-1; i++ {
		if ptr, ok := typeUnder(typ).(*types.Pointer); ok {
			typ, byName = ptr.Elem(), false
		}
		st, ok := typeUnder(typ).(*types.Struct)
		if !ok {
			return true
		}
		typ = st.Field(path[i]).Type()
		if !byName && holdsRef(typ) && s.reads(typ) {
			return true
		}
	}
	return false
}

func (s *writeScan) objHolds(obj types.Object, id *ast.Ident) bool {
	switch o := obj.(type) {
	case *types.Var:
		return s.held[o] || s.watchedVar(o) && !s.plainError(o) || s.ix.addr[o] && s.reads(o.Type())
	case nil:
		return id.Name != "_"
	}
	return false // a function, a type, nil, a constant
}

// qualified: x names a declaration of an imported package.
func (s *writeScan) qualified(x *ast.SelectorExpr) bool {
	id, ok := ast.Unparen(x.X).(*ast.Ident)
	if !ok {
		return false
	}
	_, isPkg := s.ti.objectOf(id).(*types.PkgName)
	return isPkg
}

// place: assigning to e changes a watched place.
func (s *writeScan) place(e ast.Expr) bool {
	switch x := e.(type) {
	case *ast.ParenExpr:
		return s.place(x.X)
	case *ast.Ident:
		o := s.ti.objectOf(x)
		return s.watchedVar(o) || o == nil && x.Name != "_"
	case *ast.SelectorExpr:
		if s.qualified(x) {
			o := s.ti.objectOf(x.Sel)
			return o == nil || s.watchedVar(o)
		}
		bt := s.ti.typeOfAST(x.X)
		v, _ := s.ti.objectOf(x.Sel).(*types.Var)
		if bt == nil || v == nil {
			return s.place(x.X) || s.holds(x.X)
		}
		_, _, indirect := types.LookupFieldOrMethod(bt, true, v.Pkg(), v.Name())
		if indirect {
			return s.holds(x.X) || s.passes(x.X, v)
		}
		return s.place(x.X)
	case *ast.IndexExpr:
		if _, isArr := typeUnder(s.ti.typeOfAST(x.X)).(*types.Array); isArr {
			return s.place(x.X)
		}
		return s.holds(x.X)
	case *ast.StarExpr:
		return s.holds(x.X)
	case *ast.CompositeLit, *ast.BasicLit, *ast.FuncLit:
		return false
	default:
		unlisted(x, 0) // a place only if its value leads to one
	}
	return s.holds(e)
}

// assign moves a value that may hold a watched reference into l.
func (s *writeScan) assign(l ast.Expr, held bool) {
	if l == nil || !held {
		return
	}
	if id, ok := ast.Unparen(l).(*ast.Ident); ok {
		s.hold(s.ti.objectOf(id))
		return
	}
	if o := s.ti.direct(l); o != nil && !s.ix.addr[o] {
		s.hold(o)
		s.box(o.Type())
		return
	}
	s.moved(s.written(l))
	s.store(s.ti.typeOfAST(l))
}

// key: a write to m[k] stores k in the map m too.
func (s *writeScan) key(l ast.Expr) {
	ie, ok := ast.Unparen(l).(*ast.IndexExpr)
	if !ok || !s.holds(ie.Index) {
		return
	}
	in := s.ti.typeOfAST(ie.X)
	s.moved(in)
	var typ types.Type
	if m, isMap := typeUnder(in).(*types.Map); isMap {
		typ = m.Key()
	}
	s.store(typ)
}

// moved notes a watched reference stored in memory of type in, nil when it is
// not known.
func (s *writeScan) moved(in types.Type) {
	if s.moves != nil {
		s.changed = s.moves.add(in) || s.changed
	}
}

func (s *writeScan) reach(u *codeUnit, asOwner bool) {
	if u == nil || s.whole && s.apart && slices.Contains(s.ix.own, u) {
		return
	}
	if s.units[u.node] == nil {
		s.units[u.node], s.changed = u, true
		s.order = append(s.order, u)
	}
	if !asOwner && !s.callers[u.node] {
		s.callers[u.node], s.changed = true, true
	}
}

// callee is one body a call may run; recvArg says args[0] is the receiver.
type callee struct {
	unit *codeUnit
	fn   *types.Func
	recv ast.Expr   // the receiver, nil when there is none or it is unknown
	typ  types.Type // the type whose method an interface call may run
	expr bool       // a method expression, which runs as its caller
	pass bool       // it is reached through an embedded field that may hold a watched reference
	args []ast.Expr
	call *ast.CallExpr
}

// pkg is the package whose code c runs; nil when it is not known.
func (c callee) pkg() *types.Package {
	if c.fn != nil {
		return c.fn.Pkg()
	}
	if c.unit == nil || c.unit.sig == nil || c.unit.sig.Params().Len() == 0 {
		return nil
	}
	return c.unit.sig.Params().At(0).Pkg()
}

// callees are the bodies x may run, and whether that is all of them.
func (s *writeScan) callees(x *ast.CallExpr) (out []callee, all bool) {
	fun := ast.Unparen(x.Fun)
	if lit, ok := fun.(*ast.FuncLit); ok {
		return []callee{{unit: s.ix.lits[lit], args: x.Args}}, s.ix.lits[lit] != nil
	}
	one := func(fn *types.Func, recv ast.Expr, args []ast.Expr) ([]callee, bool) {
		u := s.ix.decls[fn]
		return []callee{{unit: u, fn: fn, recv: recv, pass: s.passes(recv, fn), args: args}}, u != nil
	}
	switch f := fun.(type) {
	case *ast.Ident:
		if fn, ok := s.ti.objectOf(f).(*types.Func); ok {
			return one(fn, nil, x.Args)
		}
	case *ast.SelectorExpr:
		fn, ok := s.ti.objectOf(f.Sel).(*types.Func)
		if !ok {
			break
		}
		sig, _ := fn.Type().(*types.Signature)
		if sig == nil || sig.Recv() == nil {
			return one(fn, nil, x.Args)
		}
		recv, args, expr := f.X, x.Args, false
		if s.ti.isTypeAST(f.X) { // a method expression: the receiver comes first
			if len(args) == 0 {
				return nil, false
			}
			recv, args, expr = args[0], args[1:], true
		}
		if !types.IsInterface(sig.Recv().Type()) {
			cs, all := one(fn, recv, args)
			cs[0].expr = expr
			return cs, all
		}
		if isRealmValueType(sig.Recv().Type()) {
			return nil, true // the VM's own realm value: its methods only read
		}
		all = !s.open || s.fromLib(recv) || s.ix.onlyHere(fn)
		pass := s.passes(recv, fn)
		for _, m := range s.ix.methodsFor(fn) {
			through := slices.ContainsFunc(append(slices.Clip(m.via), m.typ), func(typ types.Type) bool { return s.passesType(typ, fn, false) })
			out = append(out, callee{unit: m.unit, fn: m.fn, typ: m.typ, expr: expr, recv: recv, pass: pass || through, args: args})
			all = all && m.unit != nil
		}
		return out, all && len(out) > 0
	default:
		unlisted(f, 0) // no name: any function of its type
	}
	if cs, ok := s.exactly(fun, x.Args); ok {
		return cs, true
	}
	// A function value: any function of this type that is used as a value.
	sig, _ := typeUnder(s.ti.typeOfAST(fun)).(*types.Signature)
	if sig == nil {
		return nil, false
	}
	for _, u := range s.ix.lits {
		if u.sig != nil && sameForm(u.sig, sig) {
			out = append(out, callee{unit: u, args: x.Args})
		}
	}
	for _, c := range s.ix.usedAs(s.ti, sig) {
		c.args = x.Args
		if c.expr && len(x.Args) > 0 {
			c.recv, c.args, c.pass = x.Args[0], x.Args[1:], s.passes(x.Args[0], c.fn)
		}
		out = append(out, c)
	}
	return out, (!s.open || s.fromLib(fun)) && len(out) > 0
}

// usedAs are the functions and methods used as a value of type sig, any when it
// is nil. expr marks T.M, whose value takes the receiver first.
func (ix *codeIndex) usedAs(ti *typeIndex, sig *types.Signature) (out []callee) {
	for fn, uses := range ix.values {
		if r := fn.Signature().Recv(); r != nil && types.IsInterface(r.Type()) {
			continue // values has its types' methods too
		}
		var as [2]bool // a value, T.M
		for _, u := range uses {
			g, _ := typeUnder(u.typ).(*types.Signature)
			if g == nil || sig == nil || sameForm(g, sig) {
				k := 0
				if u.recv != nil && ti.isTypeAST(u.recv) {
					k = 1
				}
				as[k] = true
			}
		}
		for k, yes := range as {
			if yes {
				out = append(out, callee{unit: ix.decls[fn], fn: fn, expr: k == 1})
			}
		}
	}
	return out
}

// exactly is the callees of a variable that is only ever given literals and
// named functions.
func (s *writeScan) exactly(fun ast.Expr, args []ast.Expr) (out []callee, ok bool) {
	id, isID := fun.(*ast.Ident)
	if !isID {
		return nil, false
	}
	o := s.ti.objectOf(id)
	for _, r := range s.ix.given[o] {
		switch r := r.(type) {
		case *ast.FuncLit:
			out = append(out, callee{unit: s.ix.lits[r], args: args})
		case *ast.Ident:
			fn, isFn := s.ti.objectOf(r).(*types.Func)
			if !isFn || s.ix.decls[fn] == nil {
				return nil, false
			}
			out = append(out, callee{unit: s.ix.decls[fn], fn: fn, args: args})
		default:
			return nil, false
		}
	}
	return out, len(out) > 0
}

// fromLib: e is read from fixed /p/ state, so checked code made its value.
func (s *writeScan) fromLib(e ast.Expr) bool { return s.frozen && s.holds(e) }

// callHolds: result slot of x (any, when negative) may hold a watched reference.
func (s *writeScan) callHolds(x *ast.CallExpr, slot int) bool {
	if s.ti.isTypeAST(x.Fun) {
		return len(x.Args) > 0 && s.holds(x.Args[0])
	}
	if b := s.ti.builtinAST(x.Fun); b != "" && len(x.Args) > 0 || b == "recover" {
		if b == "append" {
			sl, ok := typeUnder(s.ti.typeOfAST(x)).(*types.Slice)
			return s.holds(x.Args[0]) || (!ok || holdsRef(sl.Elem())) && s.anyHolds(x.Args[1:])
		}
		return b == "recover" && s.thrown
	}
	if s.lending && s.callersCode(x) || s.behind && s.lentCode(x) {
		return true
	}
	if s.given != nil && holdsRef(s.ti.typeOfAST(x)) && (!s.methods && s.given.lentCode(x) || s.methods && s.given.ownMethod(x) && !s.given.callHolds(x, slot)) {
		s.gave = true
		return true
	}
	cs, all := s.callees(x)
	for _, c := range cs {
		if c.unit == nil {
			continue
		}
		if s.made != nil && s.made.asLibrary(c, x.Fun) {
			return true
		}
		if s.asLibrary(c, x.Fun) {
			s.gives = true
			return true
		}
		for i := range s.results[c.unit.node] {
			if slot < 0 || i == slot {
				return true
			}
		}
	}
	return !all && s.handed(x)
}

// callersCode: x runs as the caller: code it handed over, or a method on what
// it handed over.
func (s *writeScan) callersCode(x *ast.CallExpr) bool {
	return s.lentCode(x) || s.ownMethod(x)
}

// ownMethod: x runs a method on what the caller handed over, which is not lentCode.
func (s *writeScan) ownMethod(x *ast.CallExpr) bool {
	if s.lentCode(x) {
		return false
	}
	cs, _ := s.callees(x)
	return slices.ContainsFunc(cs, func(c callee) bool { return c.unit != nil && s.runsAsHeld(c, x.Fun) })
}

// putsInto: c writes one of args that is not what the caller handed over.
func (s *writeScan) putsInto(c callee, args []ast.Expr) bool {
	if c.unit == nil || c.expr {
		return c.unit == nil
	}
	in, ps := newWriteScan(s.ti, s.ix, false, true), paramObjs(s.ti, c.unit.typ.Params)
	in.reach(c.unit, false)
	for i, a := range args {
		if len(ps) > 0 && holdsRef(s.ti.typeOfAST(a)) && !s.given.holds(a) {
			in.hold(ps[min(i, len(ps)-1)])
		}
	}
	in.run(true)
	return in.wrote
}

// lentCode: x runs a function or an interface's method that the caller handed over.
func (s *writeScan) lentCode(x *ast.CallExpr) bool {
	fun := ast.Unparen(x.Fun)
	if sel, ok := fun.(*ast.SelectorExpr); ok {
		if fn, ok := s.ti.objectOf(sel.Sel).(*types.Func); ok {
			r := fn.Type().(*types.Signature).Recv()
			return r != nil && types.IsInterface(r.Type()) && s.holds(sel.X)
		}
	}
	return s.holds(fun)
}

func (s *writeScan) anyHolds(es []ast.Expr) bool {
	for _, e := range es {
		if s.holds(e) {
			return true
		}
	}
	return false
}

// handed: the call passes on a watched reference, as an argument or receiver,
// or a pointer to memory that may hold one.
func (s *writeScan) handed(x *ast.CallExpr) bool {
	es := x.Args
	if sel, ok := ast.Unparen(x.Fun).(*ast.SelectorExpr); ok && !s.qualified(sel) {
		es = append([]ast.Expr{sel.X}, es...)
	}
	return s.handedAny(es)
}

func (s *writeScan) handedAny(es []ast.Expr) bool {
	for _, e := range es {
		if s.holds(e) || s.place(e) && holdsRef(s.ti.typeOfAST(e)) || s.reachesStored(s.ti.typeOfAST(e), map[types.Type]bool{}) {
			return true
		}
	}
	return false
}

// reachesStored: a value of typ may lead to memory a watched reference was stored in.
func (s *writeScan) reachesStored(typ types.Type, seen map[types.Type]bool) bool {
	if len(s.stored) == 0 || seen[typ] || typ != nil && isRealmValueType(typ) {
		return false
	}
	seen[typ] = true
	if s.reads(typ) {
		return true
	}
	switch u := typeUnder(typ).(type) {
	case *types.Basic:
		return false
	case *types.Pointer:
		return s.reachesStored(u.Elem(), seen)
	case *types.Slice:
		return s.reachesStored(u.Elem(), seen)
	case *types.Array:
		return s.reachesStored(u.Elem(), seen)
	case *types.Map:
		return s.reachesStored(u.Key(), seen) || s.reachesStored(u.Elem(), seen)
	case *types.Struct:
		for i := 0; i < u.NumFields(); i++ {
			if s.reachesStored(u.Field(i).Type(), seen) {
				return true
			}
		}
		return false
	}
	return true // an interface or a function may hold anything
}

// box notes that a new value of type typ, or one inline in it, holds a watched
// reference: such a value is not itself a part of what the reference leads to.
func (s *writeScan) box(typ types.Type) {
	if typ == nil {
		typ = types.Typ[types.Invalid] // any type
	}
	if !holdsRef(typ) || slices.ContainsFunc(s.boxes, func(b types.Type) bool { return sameMemory(b, typ) }) {
		return
	}
	s.boxes = append(s.boxes, typ)
	switch u := typeUnder(typ).(type) {
	case *types.Struct:
		for i := 0; i < u.NumFields(); i++ {
			s.box(u.Field(i).Type())
		}
	case *types.Array:
		s.box(u.Elem())
	}
}

// sameMemory: one value can be made of the other with no copy of what it
// leads to: by a conversion, or by slicing an array.
func sameMemory(a, b types.Type) bool {
	form := func(typ types.Type) types.Type {
		if arr, ok := typeUnder(typ).(*types.Array); ok {
			return types.NewSlice(arr.Elem())
		}
		return typeUnder(typ)
	}
	return types.IdenticalIgnoreTags(form(a), form(b))
}

// reachesBox: a value of typ may be, or lead to, a new value that holds a
// watched reference.
func (s *writeScan) reachesBox(typ types.Type, seen map[types.Type]bool) bool {
	if len(s.boxes) == 0 || seen[typ] || typ != nil && isRealmValueType(typ) {
		return false
	}
	seen[typ] = true
	if typ == nil || slices.ContainsFunc(s.boxes, func(b types.Type) bool { return b == types.Typ[types.Invalid] || sameMemory(b, typ) }) {
		return true
	}
	switch u := typeUnder(typ).(type) {
	case *types.Basic:
		return false
	case *types.Pointer:
		return s.reachesBox(u.Elem(), seen)
	case *types.Slice:
		return s.reachesBox(u.Elem(), seen)
	case *types.Array:
		return s.reachesBox(u.Elem(), seen)
	case *types.Map:
		return s.reachesBox(u.Key(), seen) || s.reachesBox(u.Elem(), seen)
	case *types.Struct:
		for i := 0; i < u.NumFields(); i++ {
			if s.reachesBox(u.Field(i).Type(), seen) {
				return true
			}
		}
		return false
	}
	return true // an interface or a function may hold anything
}

func paramObjs(ti *typeIndex, fl *ast.FieldList) []types.Object {
	var out []types.Object
	if fl == nil {
		return nil
	}
	for _, f := range fl.List {
		if len(f.Names) == 0 {
			out = append(out, nil)
		}
		for _, id := range f.Names {
			out = append(out, ti.objectOf(id))
		}
	}
	return out
}

// keptRecv: a method value made outside the scanned bodies may hold a watched
// receiver. One made in a scanned body is bound where walk meets it.
func (s *writeScan) keptRecv(fn *types.Func) bool {
	for _, u := range s.ix.values[fn] {
		by := s
		if u.own && s.frozen {
			by = s.ix.keptByOwn(s.ti) // it has followed the calls the receiver comes from
		}
		if u.recv != nil && !s.ti.isTypeAST(u.recv) && (u.own || u.top) && (by.holds(u.recv) || by.place(u.recv) || by.passes(u.recv, fn)) {
			return true
		}
	}
	return false
}

// bind hands the call's arguments to the callee's parameters.
func (s *writeScan) bind(c callee) {
	if c.unit == nil {
		return
	}
	s.runs(c)
	// A plain library function runs as whoever calls it.
	plain := c.fn != nil && c.unit.recv == nil && isLibPath(c.fn.Pkg().Path())
	owner := s.ownerRuns(c)
	if owner && !s.asOwner {
		s.lend(c)
	}
	s.reach(c.unit, s.asOwner && plain || owner)
	fun := ast.Expr(nil)
	if c.call != nil {
		fun = c.call.Fun
	}
	if s.asLibrary(c, fun) {
		s.runAsLibrary(c)
	}
	if ro := paramObjs(s.ti, c.unit.recv); len(ro) == 1 && ro[0] != nil {
		if c.recv == nil && s.keptRecv(c.fn) || c.recv != nil && (c.pass || s.holds(c.recv) || s.place(c.recv) && isPointer(ro[0].Type())) {
			s.hold(ro[0])
		}
	}
	ps := paramObjs(s.ti, c.unit.typ.Params)
	at := func(i int, held bool) {
		if i >= len(ps) {
			i = len(ps) - 1 // variadic
		}
		if held && i >= 0 {
			s.hold(ps[i])
		}
	}
	if inner, ok := ast.Unparen(c.recv).(*ast.CallExpr); ok && c.expr && len(c.args) == 0 { // T.M(g())
		for i := range ps {
			at(i, s.callHolds(inner, i+1))
		}
		return
	}
	if len(c.args) == 1 && len(ps) > 1 {
		if inner, ok := ast.Unparen(c.args[0]).(*ast.CallExpr); ok { // f(g())
			for i := range ps {
				at(i, s.callHolds(inner, i))
			}
			return
		}
	}
	for i, a := range c.args {
		at(i, s.holds(a) || c.call != nil && s.toLent(c.call, a))
	}
}

func (s *writeScan) call(x *ast.CallExpr) {
	if s.ti.isTypeAST(x.Fun) {
		s.convert(x)
		return
	}
	if b := s.ti.builtinAST(x.Fun); b != "" {
		if len(x.Args) == 0 {
			return
		}
		switch b {
		case "delete", "clear", "copy", "append":
			if s.holds(x.Args[0]) || b != "append" && s.place(x.Args[0]) {
				typ := typeUnder(s.ti.typeOfAST(x.Args[0]))
				if ptr, ok := typ.(*types.Pointer); ok {
					typ = ptr.Elem()
				}
				s.first(x)
				s.write(nil, typ)
			}
			if sl, ok := typeUnder(s.ti.typeOfAST(x.Args[0])).(*types.Slice); ok && len(x.Args) > 1 && holdsRef(sl.Elem()) && s.anyHolds(x.Args[1:]) {
				s.moved(sl)
				s.store(sl.Elem())
			}
		case "panic":
			if !s.thrown && s.holds(x.Args[0]) {
				s.thrown, s.changed = true, true
			}
		case "print", "println":
			for _, c := range s.ti.printed(x) {
				s.call(c)
			}
		}
		return
	}
	if s.every && s.given.lentCode(x) {
		for _, a := range x.Args {
			s.gave = s.gave || holdsRef(s.ti.typeOfAST(a))
		}
	}
	cs, all := s.callees(x)
	if s.methods && !s.puts && s.given.ownMethod(x) {
		s.puts = slices.ContainsFunc(cs, func(c callee) bool { return s.putsInto(c, x.Args) })
	}
	for _, c := range cs {
		c.call = x
		s.bind(c)
		// Code with no body here runs outside Gno: only a modelled one is known.
		if c.unit == nil && c.typ == nil && c.fn != nil && c.fn.Pkg() != nil && stdPkgModeled(c.fn.Pkg().Path()) && len(cs) == 1 {
			return
		}
	}
	if !all && s.handed(x) && !((s.given != nil || s.apart) && s.dynamic(x)) || s.whole && s.heldValue(x) {
		s.moved(nil)
		s.note(nil) // code not known here may run as anyone
	}
}

// heldValue: x runs a function value that is watched, with all it captured.
func (s *writeScan) heldValue(x *ast.CallExpr) bool {
	fun := ast.Unparen(x.Fun)
	if sel, ok := fun.(*ast.SelectorExpr); ok {
		if _, isFn := s.ti.objectOf(sel.Sel).(*types.Func); isFn {
			return false
		}
	}
	return s.holds(fun)
}

// dynamic: x runs a function value or an interface's method. One not known here
// is this package's, followed where it is written, or another's (runsForeign).
func (s *writeScan) dynamic(x *ast.CallExpr) bool {
	fun := ast.Unparen(x.Fun)
	if sel, ok := fun.(*ast.SelectorExpr); ok {
		fun = sel.Sel
	}
	id, _ := fun.(*ast.Ident)
	fn, ok := s.ti.objectOf(id).(*types.Func)
	return !ok || fn.Type().(*types.Signature).Recv() != nil && types.IsInterface(fn.Type().(*types.Signature).Recv().Type())
}

// convert: the VM lets only its owner convert a pointer, slice or map to
// another type, so it counts as a write. Reading one as a string is free.
func (s *writeScan) convert(x *ast.CallExpr) {
	if len(x.Args) == 1 && s.holds(x.Args[0]) {
		s.turn(x.Args[0], s.ti.typeOfAST(x.Args[0]), s.ti.typeOfAST(x.Fun))
	}
}

// turn is convert for e, of type from, which becomes a to.
func (s *writeScan) turn(e ast.Expr, from, to types.Type) {
	if from == nil || to == nil {
		s.note(nil)
		return
	}
	if types.Identical(from, to) {
		return
	}
	switch u := typeUnder(from).(type) {
	case *types.Pointer:
		if s.kinds == nil || !s.ownReceiver(&ast.StarExpr{X: e}) {
			s.write(nil, u.Elem())
		}
	case *types.Slice:
		if _, isString := typeUnder(to).(*types.Basic); !isString {
			s.write(nil, u)
		}
	case *types.Map:
		s.write(nil, u)
	case *types.Interface:
		s.write(nil, nil)
	}
}

// walk applies every statement of u once.
func (s *writeScan) walk(u *codeUnit) {
	s.asOwner, s.at = !s.callers[u.node], u
	res := paramObjs(s.ti, u.typ.Results)
	setRes := func(i int, held bool) {
		if held && !s.results[u.node][i] {
			if s.results[u.node] == nil {
				s.results[u.node] = map[int]bool{}
			}
			s.results[u.node][i], s.changed = true, true
		}
	}
	for i, o := range res { // a named result may be returned by a bare return or a defer
		setRes(i, o != nil && (s.held[o] || s.ix.addr[o] && s.reads(o.Type())))
	}
	pairs := func(ls, rs []ast.Expr) {
		if len(ls) == len(rs) {
			for i := range ls {
				s.assign(ls[i], s.holds(rs[i]))
			}
			return
		}
		if len(rs) != 1 {
			return
		}
		for i, l := range ls {
			if c, ok := ast.Unparen(rs[0]).(*ast.CallExpr); ok {
				s.assign(l, s.callHolds(c, i))
			} else {
				s.assign(l, i == 0 && s.holds(rs[0])) // v, ok := m[k] or x.(T)
			}
		}
	}
	own := s.ti.retypesOf()
	ast.Inspect(u.body, func(n ast.Node) bool {
		for _, r := range append(own[n], s.ti.putAs[n]...) {
			e, ok := n.(ast.Expr)
			if rs, isRange := n.(*ast.RangeStmt); isRange {
				e, ok = rs.X, true
			}
			if ok && s.holds(e) {
				s.turn(e, r.from, r.to)
			}
		}
		switch x := n.(type) {
		case *ast.FuncLit:
			if s.captures(x) {
				s.box(s.ti.typeOfAST(x))
			}
			s.reach(s.ix.lits[x], false)
			s.runs(callee{unit: s.ix.lits[x]})
			return false
		case *ast.AssignStmt:
			for _, l := range x.Lhs {
				if x.Tok != token.DEFINE && s.place(l) {
					s.write(l, nil)
				}
				s.key(l)
			}
			pairs(x.Lhs, x.Rhs)
		case *ast.IncDecStmt:
			if s.place(x.X) {
				s.write(x.X, nil)
			}
			s.key(x.X)
		case *ast.ValueSpec:
			ls := make([]ast.Expr, len(x.Names))
			for i, id := range x.Names {
				ls[i] = id
			}
			pairs(ls, x.Values)
		case *ast.RangeStmt:
			held := s.holds(x.X) || s.place(x.X)
			for _, l := range []ast.Expr{x.Key, x.Value} {
				if l == nil {
					continue
				}
				if x.Tok == token.ASSIGN && s.place(l) {
					s.write(l, nil)
				}
				s.key(l)
				s.assign(l, held || s.reads(s.ti.typeOfAST(l)))
			}
		case *ast.TypeSwitchStmt:
			as, ok := x.Assign.(*ast.AssignStmt)
			if !ok || len(as.Rhs) != 1 || !s.holds(as.Rhs[0]) {
				return true
			}
			for _, c := range x.Body.List {
				s.hold(s.ti.implicitOf(c))
			}
		case *ast.ReturnStmt:
			for i, r := range x.Results {
				if c, ok := ast.Unparen(r).(*ast.CallExpr); ok && len(x.Results) == 1 && len(res) > 1 {
					for j := range res {
						setRes(j, s.callHolds(c, j))
					}
					break
				}
				setRes(i, s.holds(r))
			}
			for i, o := range res { // a deferred call may still use a named result
				if o != nil && s.results[u.node][i] {
					s.hold(o)
				}
			}
		case *ast.SelectorExpr: // a method value keeps its receiver
			if fn, ok := s.ti.objectOf(x.Sel).(*types.Func); ok && !s.qualified(x) && !s.ti.isTypeAST(x.X) && len(s.ix.values[fn]) > 0 && (s.holds(x.X) || s.place(x.X) || s.passes(x.X, fn)) {
				if types.IsInterface(fn.Type().(*types.Signature).Recv().Type()) {
					s.note(nil)
					for _, m := range s.ix.methodsFor(fn) {
						s.bind(callee{unit: m.unit, fn: m.fn, typ: m.typ, recv: x.X, pass: true})
					}
				}
				s.box(fn.Type())
				s.bind(callee{unit: s.ix.decls[fn], fn: fn, recv: x.X, pass: s.passes(x.X, fn)})
			}
		case *ast.UnaryExpr:
			if lit := s.newStruct(x); lit != nil {
				s.storeNew(lit)
			}
		case *ast.CompositeLit:
			if s.holds(x) {
				s.box(s.ti.typeOfAST(x))
				if _, ptr := typeUnder(s.ti.typeOfAST(x)).(*types.Pointer); ptr {
					s.storeNew(x)
				}
				s.mix()
			}
		case *ast.CallExpr:
			if s.ti.builtinAST(x.Fun) == "append" && s.anyHolds(x.Args[1:]) {
				s.box(s.ti.typeOfAST(x))
			}
			s.call(x)
		default:
			unlisted(x, kWrites|kBinds|kHands|kRuns) // the parts are visited
		}
		return true
	})
}

func (ti *typeIndex) implicitOf(n ast.Node) types.Object {
	if ti.goInfo != nil {
		if o := ti.goInfo.Implicits[n]; o != nil {
			return o
		}
	}
	return ti.impImplicits[n]
}

// mayWrite: running fn may change a watched place. held lists the parameters
// that hold one (-1 is the receiver); frozen watches every /p/ package variable.
func (t *translator) mayWrite(fn *types.Func, held []int, frozen, open bool) bool {
	if fn == nil || t.ti == nil {
		return true
	}
	ix := t.ti.codeIndexOf()
	key := writeKey(fn, held, frozen, open)
	w, ok := ix.answers[key]
	if !ok {
		w = t.scanWrites(ix, fn, held, frozen, open)
		ix.answers[key] = w
	}
	return w
}

func writeKey(fn *types.Func, held []int, frozen, open bool) string {
	return fmt.Sprintf("%p %v %v %v", fn, held, frozen, open)
}

func (t *translator) scanWrites(ix *codeIndex, fn *types.Func, held []int, frozen, open bool) bool {
	roots := []*codeUnit{ix.decls[fn]}
	if sig := fn.Type().(*types.Signature); sig.Recv() != nil && types.IsInterface(sig.Recv().Type()) {
		roots = nil
		for _, m := range ix.methodsFor(fn) {
			roots = append(roots, m.unit)
		}
	}
	if len(held) > 0 && (len(roots) == 0 || slices.Contains(roots, nil)) {
		return true // no body to read
	}
	s := newWriteScan(t.ti, ix, frozen, open)
	s.libs = frozen
	for _, u := range roots {
		if u == nil {
			continue // no body: native code, which writes no Gno variable
		}
		s.reach(u, false)
		ps := paramObjs(t.ti, u.typ.Params)
		if frozen { // this package's own code may hand it one
			for _, o := range append(paramObjs(t.ti, u.recv), ps...) {
				if ix.keptByOwn(t.ti).held[o] {
					s.hold(o)
				}
			}
		}
		for _, i := range held {
			if i < 0 && frozen && u.sig != nil && runsAsOwner(u.sig.Recv()) {
				s.runAsLibrary(callee{unit: u})
			}
			if i < 0 {
				for _, o := range paramObjs(t.ti, u.recv) {
					s.hold(o)
				}
			} else if len(ps) > 0 {
				s.hold(ps[min(i, len(ps)-1)])
			}
		}
	}
	if frozen {
		s.keep(ix.keptByOwn(t.ti))
	}
	s.run(true)
	ix.onLent[writeKey(fn, held, frozen, open)] = s.onLent
	return s.wrote
}

// run walks the reached bodies until nothing changes, or to the first write.
func (s *writeScan) run(stop bool) {
	for s.changed = true; s.changed && !(stop && s.wrote); {
		s.changed = false
		for i := 0; i < len(s.order) && !(stop && s.wrote); i++ {
			s.walk(s.order[i])
		}
	}
}

// keptByOwn scans all of this package's code for what it may keep of the fixed
// state. Its writes are not counted: each is checked where it stands.
func (ix *codeIndex) keptByOwn(ti *typeIndex) *writeScan {
	if ix.kept == nil {
		ix.kept = newWriteScan(ti, ix, true, true)
		ix.kept.libs = true
		for _, u := range ix.own {
			ix.kept.reach(u, false)
		}
		ix.kept.run(false)
	}
	return ix.kept
}

// keep starts s with the variables and memory k found.
func (s *writeScan) keep(k *writeScan) {
	for o := range k.held {
		if o.Pkg() == s.ti.pkg {
			s.held[o] = true
		}
	}
	s.stored = append(s.stored, k.stored...)
}

func newWriteScan(ti *typeIndex, ix *codeIndex, frozen, open bool) *writeScan {
	return &writeScan{ti: ti, ix: ix, frozen: frozen, open: open, held: map[types.Object]bool{},
		results: map[ast.Node]map[int]bool{}, units: map[ast.Node]*codeUnit{}, callers: map[ast.Node]bool{},
		asCaller: map[ast.Node]bool{}, called: map[ast.Node]bool{}, edges: map[ast.Node]map[ast.Node]bool{}, writes: map[ast.Node]bool{}}
}
