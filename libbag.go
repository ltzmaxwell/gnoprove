package main

// What libraries hold, all calls taken together: a second, coarser answer beside
// the flow of each call (pointsto.go), which must know where each one keeps what
// it is handed. An object whose place that flow misses is still in the bag.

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

// ptGiven is a cell whose value library code gets: by a call of fn, nil when it
// is not known or a function value.
type ptGiven struct {
	cell string
	typ  types.Type
	fn   *types.Func
}

// libBag is what library code may hold: the objects, and the types under which
// it was handed what may be another realm's.
type libBag struct {
	objs    map[string]bool
	foreign []types.Type
}

// bagOf fills the bag from every call the walker met. kept leaves out what goes
// into a function that stores no reference.
func (t *translator) bagOf(kept bool) *libBag {
	if t.bags == nil {
		t.bags = map[bool]*libBag{}
	}
	if b := t.bags[kept]; b != nil {
		return b
	}
	p := t.pt
	b := &libBag{objs: map[string]bool{}}
	t.bags[kept] = b
	var todo []string
	outs := map[string]types.Type{}
	cell := func(c string, typ types.Type) {
		for _, o := range sortedKeys(p.pts[c]) {
			if o == extObj && typ != nil {
				outs[types.TypeString(typ, nil)] = typ
			}
			todo = append(todo, o)
		}
	}
	for _, g := range p.lib {
		if g.typ != nil && !holdsRef(g.typ) || kept && g.fn != nil && !t.libStores(g.fn) {
			continue
		}
		cell(g.cell, g.typ)
	}
	inside := map[string][]string{}
	for c := range p.pts {
		if i := strings.LastIndex(c, "."); i >= 0 {
			inside[c[:i]] = append(inside[c[:i]], c)
		}
	}
	for len(todo) > 0 {
		o := todo[0]
		if todo = todo[1:]; b.objs[o] {
			continue
		}
		b.objs[o] = true
		if isExt(o) {
			continue
		}
		for _, c := range inside[o] {
			cell(c, p.fieldType(o, c[len(o)+1:]))
			if k := p.hidden[o]; k != nil && p.pts[c][extObj] { // in any memory it stands for
				for _, typ := range k.contents() {
					cell(c, typ)
				}
			}
		}
		if p.lits[o] { // our function: the library gets what it returns
			sig, _ := typeUnder(p.objs[o].typ).(*types.Signature)
			for j := range p.litResults[o] {
				var typ types.Type
				if sig != nil && j < sig.Results().Len() {
					typ = sig.Results().At(j).Type()
				}
				cell(fmt.Sprintf("lit:%s:%d", o, j), typ)
			}
			continue
		}
		result := func(name string) {
			if fd := p.funcs[name]; fd != nil {
				sig := t.signatureOf(fd)
				for j := range fd.Type.Results {
					var typ types.Type
					if sig != nil && j < sig.Results().Len() {
						typ = sig.Results().At(j).Type()
					}
					cell(fmt.Sprintf("fn:%s:result:%d", name, j), typ)
				}
			}
		}
		if strings.HasPrefix(o, "fnval:") {
			result(fnvalName(o))
		} else if n := p.namedOf(o); n != nil && p.own != nil && p.own(n.Obj().Pkg()) {
			for i := range n.NumMethods() {
				result(ownMethod(n.Obj().Name(), n.Method(i).Name()))
			}
		}
	}
	for _, k := range slices.Sorted(maps.Keys(outs)) {
		b.foreign = append(b.foreign, outs[k])
	}
	return b
}

// contents is the types of the references that memory of these types holds.
func (k *writeKinds) contents() (out []types.Type) {
	if k.any {
		return []types.Type{types.Universe.Lookup("any").Type()}
	}
	var in func(typ types.Type)
	in = func(typ types.Type) {
		switch u := typeUnder(typ).(type) {
		case *types.Struct:
			for i := range u.NumFields() {
				in(u.Field(i).Type())
			}
		case *types.Array:
			in(u.Elem())
		default:
			if holdsRef(typ) {
				out = append(out, typ)
			}
		}
	}
	for _, typ := range k.list {
		switch u := typeUnder(typ).(type) {
		case *types.Pointer:
			in(u.Elem())
		case *types.Slice:
			in(u.Elem())
		case *types.Map:
			in(u.Key())
			in(u.Elem())
		default:
			in(typ)
		}
	}
	return out
}

// libCode calls each with every node of the library bodies a call of fn may run,
// its own when u is not nil. A function value may be any of the same form.
func (t *translator) libCode(u *codeUnit, each func(s *writeScan, u *codeUnit, n ast.Node)) (s *writeScan) {
	ix := t.ti.codeIndexOf()
	s = newWriteScan(t.ti, ix, false, true)
	s.asCaller, s.edges = map[ast.Node]bool{}, map[ast.Node]map[ast.Node]bool{}
	todo, seen := []*codeUnit{u}, map[*codeUnit]bool{}
	for len(todo) > 0 {
		u := todo[0]
		if todo = todo[1:]; u == nil || seen[u] || slices.Contains(ix.own, u) {
			continue
		}
		seen[u], s.at = true, u
		s.edges[u.node] = map[ast.Node]bool{}
		ast.Inspect(u.body, func(n ast.Node) bool {
			if n == nil {
				return true
			}
			if x, ok := n.(*ast.CallExpr); ok && !s.ti.isTypeAST(x.Fun) {
				cs, _ := s.callees(x)
				for _, c := range cs {
					if todo = append(todo, c.unit); c.unit != nil {
						s.edges[u.node][c.unit.node] = true
						if c.recv == nil || c.expr {
							s.asCaller[c.unit.node] = true
						}
					}
				}
			}
			each(s, u, n)
			_, lit := n.(*ast.FuncLit)
			return !lit // a body of its own, for who calls it
		})
	}
	return s
}

// ourRuns is the code of ours that a library function may run: function values
// of these forms and these methods, by Viper name.
type ourRuns struct {
	any     bool
	forms   []*types.Signature
	methods map[string]bool
}

func (r *ourRuns) none() bool { return !r.any && len(r.forms) == 0 && len(r.methods) == 0 }

func (r *ourRuns) method(name string) bool { return r.any || r.methods[name] }

func (r *ourRuns) form(typ types.Type) bool {
	sig, _ := typeUnder(typ).(*types.Signature)
	return r.any || sig == nil || slices.ContainsFunc(r.forms, func(g *types.Signature) bool { return sameForm(g, sig) })
}

// sameForm: a value of the one may be called as the other, receivers aside.
func sameForm(a, b *types.Signature) bool {
	return types.Identical(types.NewSignatureType(nil, nil, nil, a.Params(), a.Results(), a.Variadic()),
		types.NewSignatureType(nil, nil, nil, b.Params(), b.Results(), b.Variadic()))
}

// runsOurs is the code of ours that fn may run, nil being a function not known.
func (t *translator) runsOurs(fn *types.Func) *ourRuns {
	ix := t.ti.codeIndexOf()
	if r := ix.runs[fn]; r != nil {
		return r
	}
	r := &ourRuns{methods: map[string]bool{}}
	if ix.decls[fn] == nil {
		r.any = fn == nil
		return r
	}
	own := func(m *types.Func) {
		r.methods[methodName(t.typeNameOf(m.Signature().Recv().Type()), m.Name())] = true
	}
	t.libCode(ix.decls[fn], func(s *writeScan, _ *codeUnit, n ast.Node) {
		if sel, ok := n.(*ast.SelectorExpr); ok { // called here, or a value for later
			if f, ok := s.ti.objectOf(sel.Sel).(*types.Func); ok && f.Signature().Recv() != nil && types.IsInterface(f.Signature().Recv().Type()) {
				for _, m := range ix.methodsFor(f) {
					if m.fn != nil && m.fn.Pkg() == t.ti.pkg {
						own(m.fn)
					}
				}
			}
			return
		}
		x, ok := n.(*ast.CallExpr)
		if !ok || s.ti.isTypeAST(x.Fun) {
			return
		}
		var obj types.Object
		switch f := ast.Unparen(x.Fun).(type) {
		case *ast.Ident:
			obj = s.ti.objectOf(f)
		case *ast.SelectorExpr:
			obj = s.ti.objectOf(f.Sel)
		default:
			unlisted(f, 0) // no name: its type says what it may be
		}
		switch obj.(type) {
		case *types.Builtin, *types.Func:
		default:
			if sig, _ := typeUnder(s.ti.typeOfAST(x.Fun)).(*types.Signature); sig != nil && !slices.ContainsFunc(r.forms, func(g *types.Signature) bool { return sameForm(g, sig) }) {
				r.forms = append(r.forms, sig)
				for fn, uses := range ix.values { // a library made it of our object
					if fn.Pkg() == t.ti.pkg && fn.Signature().Recv() != nil && sameForm(fn.Signature(), sig) && slices.ContainsFunc(uses, func(u valueUse) bool { return !u.own }) {
						own(fn)
					}
				}
			}
		}
	})
	if ix.runs == nil {
		ix.runs = map[*types.Func]*ourRuns{}
	}
	ix.runs[fn] = r
	return r
}

// libBodies are the library bodies call may start: of a method or function with
// no contract, of an interface's method, of a function value a library may have made.
func (t *translator) libBodies(call *gnolang.CallExpr) (out []*codeUnit) {
	ix := t.ti.codeIndexOf()
	fn := t.calleeFunc(call)
	if fn == nil {
		if t.ti.denotesType(call.Func.GetSpan()) || t.ti.builtin(call.Func) != "" || !slices.ContainsFunc(t.launderObjects(call.Func), func(o string) bool { return !t.pt.isFn(o) || t.pt.mvRecv[o] != "" }) {
			return nil
		}
		sig, _ := nonNil(t.ti.at(call.Func.GetSpan())).Underlying().(*types.Signature)
		for _, u := range ix.lits {
			if sig == nil || u.sig != nil && sameForm(u.sig, sig) {
				out = append(out, u)
			}
		}
		for _, c := range ix.usedAs(t.ti, sig) {
			out = append(out, c.unit)
		}
		return out
	}
	sig := fn.Type().(*types.Signature)
	if sig.Recv() != nil && types.IsInterface(sig.Recv().Type()) {
		for _, m := range t.libMethods(fn) {
			out = append(out, m.unit)
		}
		return out
	}
	if lib, bare := t.libCallSite(call); !lib || sig.Recv() != nil && !bare {
		return nil
	}
	return []*codeUnit{ix.decls[fn]}
}

// libMay is what a library's body may do at all: the types of the memory it
// writes, the types it can name behind an interface, and the fields, methods and
// kinds of function values it uses, which are its only ways through an object.
type libMay struct {
	*writeKinds
	// crosses is writeKinds without what a method writes in its own receiver,
	// which the VM allows whoever owns it. owners do such a write as themselves.
	crosses *writeKinds
	behind  []types.Type
	wide    bool // it asks for a type it does not name, so for any
	names   map[string]bool
	runs    []*types.Signature
}

func (k *libMay) runsOne(sig *types.Signature) bool {
	return slices.ContainsFunc(k.runs, func(g *types.Signature) bool {
		return g == nil || types.Identical(sig.Params(), g.Params()) && types.Identical(sig.Results(), g.Results())
	})
}

// libMayDo is what u, a library's body, may do; a native one does nothing.
// byExpr: it is a method that runs as its caller, not as its receiver's owner.
func (t *translator) libMayDo(u *codeUnit, byExpr bool) *libMay {
	if u == nil {
		return &libMay{writeKinds: &writeKinds{}, crosses: &writeKinds{}}
	}
	key := libRun{u, byExpr}
	if k, ok := t.libMays[key]; ok {
		return k
	}
	k := &libMay{writeKinds: &writeKinds{}, crosses: &writeKinds{}, names: map[string]bool{}}
	type write struct {
		u   *codeUnit
		typ types.Type
		own bool
	}
	var writes []write
	s := t.libCode(u, func(s *writeScan, in *codeUnit, n ast.Node) {
		s.noteWrites(n, func(typ types.Type, place ast.Expr) {
			writes = append(writes, write{in, typ, s.ownReceiver(place)})
		})
		name := func(e ast.Expr) {
			if e == nil {
				return // switch x.(type)
			}
			if typ := s.ti.typeOfAST(e); typ == nil {
				k.wide = true
			} else if _, isNil := typeUnder(typ).(*types.Basic); !isNil {
				k.behind = append(k.behind, typ)
			}
		}
		switch x := n.(type) {
		case *ast.SelectorExpr:
			k.names[x.Sel.Name] = true
		case *ast.TypeAssertExpr:
			name(x.Type)
		case *ast.TypeSwitchStmt:
			for _, c := range x.Body.List {
				for _, e := range c.(*ast.CaseClause).List {
					name(e)
				}
			}
		case *ast.CallExpr:
			if id, ok := ast.Unparen(x.Fun).(*ast.Ident); ok && builtinObject(s.ti.objectOf(id)) != "" {
				break
			}
			if !s.ti.isTypeAST(x.Fun) {
				if s.funcOf(x.Fun) == nil {
					sig, _ := typeUnder(s.ti.typeOfAST(x.Fun)).(*types.Signature)
					k.runs = append(k.runs, sig)
				}
				cs, _ := s.callees(x)
				for _, c := range cs {
					if c.typ != nil {
						k.behind = append(k.behind, types.NewPointer(c.typ))
					}
				}
			}
		case *ast.Ident, *ast.IndexExpr, *ast.SliceExpr, *ast.StarExpr, *ast.ParenExpr, *ast.UnaryExpr:
			// steps that from lets any code take
		default:
			unlisted(x, kLeads|kRuns) // only a step through an object, or a call
		}
	})
	s.asCaller[u.node] = s.asCaller[u.node] || byExpr
	crossing := map[ast.Node]bool{}
	for _, w := range writes {
		k.add(w.typ)
		if !w.own || s.asCaller[w.u.node] {
			k.crosses.add(w.typ)
			crossing[w.u.node] = true
		}
	}
	for again := true; again; {
		again = false
		for from, tos := range s.edges {
			for to := range tos {
				if crossing[to] && !crossing[from] {
					crossing[from], again = true, true
				}
			}
		}
	}
	for n := range crossing {
		if fd, ok := n.(*ast.FuncDecl); ok && fd.Recv != nil {
			fn, _ := t.ti.objectOf(fd.Name).(*types.Func)
			if fn == nil {
				k.crosses.owners = append(k.crosses.owners, nil)
			} else if typ := ownedAs(fn.Signature().Recv().Type()); typ != nil {
				k.crosses.owners = append(k.crosses.owners, typ)
			}
		}
	}
	if t.libMays == nil {
		t.libMays = map[libRun]*libMay{}
	}
	t.libMays[key] = k
	return k
}

// ownedAs is the type of the memory whose owner the VM runs a method as, by the
// type of its receiver, nil when it runs as its caller: a struct, array or number.
func ownedAs(recv types.Type) types.Type {
	switch u := typeUnder(recv).(type) {
	case *types.Pointer:
		return u.Elem()
	case *types.Slice, *types.Map, *types.Signature:
		return recv
	}
	return nil
}

// libRun is a library's body and whether a method expression runs it.
type libRun struct {
	u      *codeUnit
	byExpr bool
}

// from: this code may get from a value of type typ to memory of type m. What a
// function captured is open to the code that runs it only, so only when runs.
func (t *translator) from(k *libMay, typ, m types.Type, runs bool) bool {
	one := &writeKinds{list: []types.Type{m}}
	seen := map[types.Type]bool{}
	var in func(typ types.Type) bool
	in = func(typ types.Type) bool {
		if typ == nil {
			return true
		}
		if seen[typ] {
			return false
		}
		seen[typ] = true
		switch u := typeUnder(typ).(type) {
		case *types.Pointer:
			return one.hits(typ) || in(u.Elem())
		case *types.Slice:
			return one.hits(typ) || in(u.Elem())
		case *types.Map:
			return one.hits(typ) || in(u.Key()) || in(u.Elem())
		case *types.Array:
			return in(u.Elem())
		case *types.Struct:
			for i := range u.NumFields() {
				if f := u.Field(i); (f.Embedded() || k.names[f.Name()]) && in(f.Type()) {
					return true
				}
			}
		case *types.Signature:
			if g, ok := typeUnder(m).(*types.Signature); ok && types.Identical(g, u) {
				return true
			}
			if !k.runsOne(u) {
				return false
			}
			if runs {
				return true
			}
			for i := range u.Results().Len() {
				if in(u.Results().At(i).Type()) {
					return true
				}
			}
		case *types.Interface:
			for i := range u.NumMethods() {
				m := u.Method(i)
				if k.names[m.Name()] && (in(m.Signature().Results()) || runs && t.ownMethodOf(m)) {
					return true
				}
			}
			return k.wide || slices.ContainsFunc(k.behind, func(b types.Type) bool { return mayHold(u, b) && in(b) })
		case *types.Tuple:
			for i := range u.Len() {
				if in(u.At(i).Type()) {
					return true
				}
			}
		}
		return false
	}
	return in(typ)
}

// mayHold: a value of the interface may be a typ, or be asked for as one.
func mayHold(u *types.Interface, typ types.Type) bool {
	return types.IsInterface(typ) || types.Implements(typ, u) || !isPointer(typ) && types.Implements(types.NewPointer(typ), u)
}

// ownMethodOf: a type outside the libraries has the interface's method m.
func (t *translator) ownMethodOf(m *types.Func) bool {
	return slices.ContainsFunc(t.ti.codeIndexOf().methodsFor(m), func(c method) bool {
		return c.fn == nil || c.fn.Pkg() == nil || !isLibPath(c.fn.Pkg().Path()) || t.pt.own(c.fn.Pkg())
	})
}

// callGets: the call hands this code something that leads to memory of type m.
func (t *translator) callGets(call *gnolang.CallExpr, k *libMay, m types.Type) bool {
	if sel, ok := call.Func.(*gnolang.SelectorExpr); !ok || !t.ti.isPackage(sel.X.GetSpan()) {
		e := call.Func
		if ok && t.ti.methodOf(sel.GetSpan(), string(sel.Sel)) != nil && !t.ti.denotesType(sel.X.GetSpan()) {
			e = sel.X
		}
		if ok && isIfaceType(t.ti.at(sel.X.GetSpan())) { // the receiver is what lies behind it
			if m2 := t.ti.methodOf(sel.GetSpan(), string(sel.Sel)); m2 != nil && slices.ContainsFunc(t.libMethods(m2), func(lm method) bool {
				return t.from(k, lm.typ, m, true) || !isPointer(lm.typ) && t.from(k, types.NewPointer(lm.typ), m, true)
			}) {
				return true
			}
		}
		if typ := t.ti.at(e.GetSpan()); typ == nil || t.from(k, typ, m, true) || !isPointer(typ) && t.from(k, types.NewPointer(typ), m, true) {
			return true
		}
	}
	return slices.ContainsFunc(call.Args, func(a gnolang.Expr) bool { return t.from(k, t.ti.at(a.GetSpan()), m, true) })
}

// bagRule: library code call runs may write an object of a rule that some
// library holds, by whatever way it got there.
func (t *translator) bagRule(call *gnolang.CallExpr, rule map[string]bool) bool {
	for _, u := range t.libBodies(call) {
		k := t.libMayDo(u, true)
		for _, m := range k.all() {
			if m != nil && !t.callGets(call, k, m) {
				continue
			}
			one := &writeKinds{any: m == nil, list: []types.Type{m}}
			for _, o := range sortedKeys(rule) {
				if t.bagOf(true).objs[o] && one.hitsObject(t.pt.objs[o].typ) {
					return true
				}
			}
		}
	}
	return false
}

// all is every type written, nil standing for one not known.
func (k *writeKinds) all() []types.Type {
	if k.any {
		return []types.Type{nil}
	}
	return k.list
}

// refuseBag refuses call when library code it runs may write memory of a type
// under which a library was given another realm's object to keep, or may write
// anything as the owner of such an object.
func (t *translator) refuseBag(call *gnolang.CallExpr) bool {
	fn := t.calleeFunc(call)
	sel, _ := call.Func.(*gnolang.SelectorExpr)
	byExpr := fn == nil || sel != nil && fn.Signature().Recv() != nil && t.ti.denotesType(sel.X.GetSpan())
	for _, u := range t.libBodies(call) {
		k := t.libMayDo(u, byExpr)
		foreign := func(m types.Type) types.Type {
			if m == nil || t.callGets(call, k, m) {
				for _, typ := range t.bagOf(true).foreign {
					if m == nil || t.from(k, typ, m, false) {
						return typ
					}
				}
			}
			return nil
		}
		// the first in the alphabet: the types come in no fixed order
		first := func(ms []types.Type, say string) bool {
			msg := ""
			for _, m := range ms {
				if typ := foreign(m); typ != nil {
					if one := fmt.Sprintf(say, callText(call.Func), t.bagType(m), t.bagType(typ)); msg == "" || one < msg {
						msg = one
					}
				}
			}
			if msg != "" {
				t.errorf(call.GetSpan(), "%s", msg)
			}
			return msg != ""
		}
		if first(k.crosses.all(), "unsupported: %s may write a %s, and a library was handed a %s to keep, which may be another realm's object: the VM rejects that write") ||
			first(k.crosses.owners, "unsupported: %s may run a method of a %s that writes other objects, and a library was handed a %s to keep, which may be another realm's object: the VM rejects a write to ours there") {
			return true
		}
	}
	return false
}

// noteWrites calls add with the type of each object the node n writes, nil when
// it is not known, and a place in it. A plain variable is no object a caller can
// know, nor is one the body made and kept for itself.
func (s *writeScan) noteWrites(n ast.Node, add func(typ types.Type, place ast.Expr)) {
	to := func(l ast.Expr) {
		if l == nil {
			return
		}
		if _, ok := ast.Unparen(l).(*ast.Ident); ok {
			return
		}
		if typ := s.written(l); (typ != nil || s.ti.direct(l) == nil) && !s.madeHere(insideExpr(s.ti, l)) {
			add(typ, l)
		}
	}
	switch x := n.(type) {
	case *ast.AssignStmt:
		for _, l := range x.Lhs {
			to(l)
		}
	case *ast.IncDecStmt:
		to(x.X)
	case *ast.RangeStmt:
		if x.Tok == token.ASSIGN {
			to(x.Key)
			to(x.Value)
		}
	case *ast.CallExpr:
		if len(x.Args) > 0 {
			switch s.builtinCall(x) {
			case "append", "copy", "delete", "clear":
				if typ := s.ti.typeOfAST(x.Args[0]); typ != nil && !s.madeHere(x.Args[0]) && !s.fresh(x.Args[0], nil) {
					add(typeUnder(typ), nil)
				}
			}
		}
	default:
		unlisted(x, kWrites) // the parts are nodes of their own
	}
}

// insideExpr is the pointer, slice or map whose own memory the place l is in,
// nil when it is in a variable or not known.
func insideExpr(ti *typeIndex, l ast.Expr) ast.Expr {
	switch x := ast.Unparen(l).(type) {
	case *ast.StarExpr:
		return x.X
	case *ast.IndexExpr:
		if _, ok := typeUnder(ti.typeOfAST(x.X)).(*types.Array); ok {
			return insideExpr(ti, x.X)
		}
		return x.X
	case *ast.SelectorExpr:
		typ, obj := ti.typeOfAST(x.X), ti.objectOf(x.Sel)
		if typ == nil || obj == nil {
			return nil
		}
		if ptr, ok := typeUnder(typ).(*types.Pointer); ok {
			if ti.throughPointer(ptr.Elem(), obj) {
				return nil
			}
			return x.X
		}
		if !ti.throughPointer(typ, obj) {
			return insideExpr(ti, x.X)
		}
	default:
		unlisted(x, 0) // nil: madeHere does not claim it
	}
	return nil
}

// madeHere: e is a variable of the body that only ever held what the body made,
// and nothing else ever got to it.
func (s *writeScan) madeHere(e ast.Expr) bool {
	if e == nil {
		return false
	}
	id, ok := ast.Unparen(e).(*ast.Ident)
	if !ok {
		return false
	}
	v, ok := s.ti.objectOf(id).(*types.Var)
	if !ok || v.IsField() || isPkgLevel(v) || s.ix.addr[v] || !s.ix.private(s.ti, v) || !s.ix.keepsToItself(s, v) {
		return false
	}
	return !slices.ContainsFunc(s.ix.given[v], func(e ast.Expr) bool { return !s.fresh(e, v) })
}

// fresh: e makes the memory it leads to, or is v or nil.
func (s *writeScan) fresh(e ast.Expr, v *types.Var) bool {
	switch x := ast.Unparen(e).(type) {
	case *ast.CompositeLit:
		return true
	case *ast.UnaryExpr:
		_, lit := ast.Unparen(x.X).(*ast.CompositeLit)
		return x.Op == token.AND && lit
	case *ast.Ident:
		return s.isNil(x) || v != nil && s.ti.objectOf(x) == v
	case *ast.CallExpr:
		if s.ti.isTypeAST(x.Fun) && len(x.Args) == 1 {
			b, isString := typeUnder(s.ti.typeOfAST(x.Args[0])).(*types.Basic)
			return isString && b.Info()&types.IsString != 0 || s.fresh(x.Args[0], v)
		}
		switch s.builtinCall(x) {
		case "make", "new":
			return true
		case "append":
			return s.fresh(x.Args[0], v)
		}
	default:
		unlisted(x, 0) // false: it may be memory of others
	}
	return false
}

// keepsToItself: every use of v reads or writes what v leads to, and none hands
// v on, but as the result of the function.
func (ix *codeIndex) keepsToItself(s *writeScan, v *types.Var) bool {
	if ix.leaves == nil {
		ix.leaves = map[types.Object]bool{}
		units := slices.AppendSeq(slices.Collect(maps.Values(ix.decls)), maps.Values(ix.lits))
		for _, u := range units {
			var up []ast.Node // the nodes around the one looked at
			ast.Inspect(u.body, func(n ast.Node) bool {
				if n == nil {
					up = up[:len(up)-1]
					return true
				}
				if id, ok := n.(*ast.Ident); ok {
					if v, ok := s.ti.objectOf(id).(*types.Var); ok && !v.IsField() && !s.staysIn(id, v, up) {
						ix.leaves[v] = true
					}
				}
				up = append(up, n)
				return true
			})
		}
	}
	return !ix.leaves[v]
}

// staysIn: this use of v, id with the nodes up around it, gives v to nobody.
func (s *writeScan) staysIn(id *ast.Ident, v *types.Var, up []ast.Node) bool {
	var at ast.Expr = id
	in := func() ast.Node { return up[len(up)-1] }
	inner := false // at is a place inside what v leads to
	for ; len(up) > 0; up = up[:len(up)-1] {
		switch x := in().(type) {
		case *ast.ParenExpr:
			at = x
			continue
		case *ast.StarExpr:
			at, inner = x, true
			continue
		case *ast.IndexExpr:
			if x.X != at {
				return !refType(s.ti.typeOfAST(at)) // a key
			}
			at, inner = x, true
			continue
		case *ast.SelectorExpr:
			if _, ok := s.ti.objectOf(x.Sel).(*types.Func); ok {
				typ := s.ti.typeOfAST(at) // the method of what is kept there
				return inner && typ != nil && (isPointer(typ) || types.IsInterface(typ))
			}
			at, inner = x, true
			continue
		default:
			unlisted(x, 0) // the end of the place: what follows is asked below
		}
		break
	}
	if len(up) == 0 {
		return false
	}
	if inner { // the value there is copied, unless its address is taken
		switch x := in().(type) {
		case *ast.UnaryExpr:
			return x.Op != token.AND
		case *ast.SliceExpr:
			return x.X != at
		case *ast.CallExpr, *ast.TypeAssertExpr:
			// they get the value
		default:
			unlisted(x, kLeads) // only & and a slice give the place itself
		}
		return true
	}
	switch x := in().(type) {
	case *ast.AssignStmt:
		return slices.Contains(x.Lhs, at)
	case *ast.ValueSpec:
		return !slices.Contains(x.Values, at)
	case *ast.RangeStmt:
		return true
	case *ast.ReturnStmt, *ast.BinaryExpr:
		return true
	case *ast.CallExpr:
		switch s.builtinCall(x) {
		case "len", "cap", "copy", "delete", "clear":
			return true
		case "append":
			if x.Args[0] != at {
				return x.Ellipsis.IsValid()
			}
			if len(up) > 1 {
				if a, ok := up[len(up)-2].(*ast.AssignStmt); ok && len(a.Lhs) == 1 {
					l, ok := ast.Unparen(a.Lhs[0]).(*ast.Ident)
					return ok && s.ti.objectOf(l) == v
				}
			}
		}
	default:
		unlisted(x, 0) // false: it may go to others
	}
	return false
}

// libStores: fn, library code, may leave a reference where the caller or a later
// call finds it: in memory it did not make, in a shared variable, or in a value
// it made and hands on, as a result or to a function it does not name.
func (t *translator) libStores(fn *types.Func) bool {
	ix := t.ti.codeIndexOf()
	key := fmt.Sprintf("%p stores", fn)
	if yes, ok := ix.answers[key]; ok {
		return yes
	}
	u := ix.decls[fn]
	if u == nil {
		return false // native: it keeps nothing
	}
	var out, made, on bool
	res := fn.Type().(*types.Signature).Results()
	for i := range res.Len() {
		on = on || refType(res.At(i).Type())
	}
	called := map[ast.Expr]bool{}
	t.libCode(u, func(s *writeScan, _ *codeUnit, n ast.Node) {
		switch x := n.(type) {
		case *ast.CallExpr:
			called[ast.Unparen(x.Fun)] = true
		case *ast.SelectorExpr: // x.M as a value holds x
			fn := s.funcOf(x)
			made = made || !called[x] && fn != nil && fn.Signature().Recv() != nil && !s.ti.isTypeAST(x.X) && s.isRef(x.X)
		default:
			unlisted(x, kRuns) // the rest is asked below
		}
		out, made, on = out || s.storesRef(n), made || s.makesHolder(n), on || s.handsOn(n)
	})
	ix.answers[key] = out || made && on
	return out || made && on
}

func (s *writeScan) isRef(e ast.Expr) bool {
	typ := s.ti.typeOfAST(e)
	return typ == nil || refType(typ)
}

func (s *writeScan) isNil(e ast.Expr) bool {
	id, ok := ast.Unparen(e).(*ast.Ident)
	return ok && s.ti.objectOf(id) == types.Universe.Lookup("nil")
}

// storesRef: n puts a reference in a place that is no variable of its own.
func (s *writeScan) storesRef(n ast.Node) bool {
	put := func(l ast.Expr) bool {
		if l == nil {
			return false
		}
		switch x := ast.Unparen(l).(type) {
		case *ast.Ident:
			if v, ok := s.ti.objectOf(x).(*types.Var); !ok || s.ix.private(s.ti, v) {
				return false
			}
		case *ast.IndexExpr:
			if m, ok := typeUnder(s.ti.typeOfAST(x.X)).(*types.Map); ok && refType(m.Key()) {
				return true
			}
		default:
			unlisted(x, 0) // a place in memory: its type decides
		}
		return s.isRef(l)
	}
	switch x := n.(type) {
	case *ast.AssignStmt:
		for i, l := range x.Lhs {
			if put(l) && (len(x.Lhs) != len(x.Rhs) || !s.isNil(x.Rhs[i])) {
				return true
			}
		}
	case *ast.RangeStmt:
		return x.Tok == token.ASSIGN && (put(x.Key) || put(x.Value))
	case *ast.CallExpr:
		if name := s.builtinCall(x); (name == "append" || name == "copy") && len(x.Args) > 0 {
			return refType(insideOf(s.ti.typeOfAST(x.Args[0])))
		}
	case *ast.IncDecStmt, *ast.ValueSpec, *ast.TypeSwitchStmt, *ast.FuncLit:
		// a number; and new variables: makesHolder has those that others may see
	default:
		unlisted(x, kWrites|kBinds) // only what sets a place; the parts are visited
	}
	return false
}

// makesHolder: n makes a value with a reference in it.
func (s *writeScan) makesHolder(n ast.Node) bool {
	switch x := n.(type) {
	case *ast.FuncLit:
		return true
	case *ast.CompositeLit:
		return slices.ContainsFunc(x.Elts, func(e ast.Expr) bool {
			if kv, ok := e.(*ast.KeyValueExpr); ok {
				if _, m := typeUnder(s.ti.typeOfAST(x)).(*types.Map); m && s.isRef(kv.Key) {
					return true
				}
				e = kv.Value
			}
			return s.isRef(e)
		})
	case *ast.Ident: // a variable whose address is taken is such a value
		v, ok := s.ti.objectOf(x).(*types.Var)
		return ok && !v.IsField() && s.ix.pointed[v] && s.isRef(x)
	case *ast.KeyValueExpr:
		// its literal is asked
	default:
		unlisted(x, kBuilds) // storesRef has the lists that append and copy fill
	}
	return false
}

// handsOn: n gives a reference to a function it does not name, or throws one.
func (s *writeScan) handsOn(n ast.Node) bool {
	x, ok := n.(*ast.CallExpr)
	if !ok || s.ti.isTypeAST(x.Fun) || !slices.ContainsFunc(x.Args, s.isRef) {
		return false
	}
	if name := s.builtinCall(x); name != "" {
		return name == "panic"
	}
	if _, lit := ast.Unparen(x.Fun).(*ast.FuncLit); lit {
		return false
	}
	fn := s.funcOf(x.Fun)
	return fn == nil || fn.Signature().Recv() != nil && types.IsInterface(fn.Signature().Recv().Type())
}

func (s *writeScan) builtinCall(x *ast.CallExpr) string {
	id, ok := ast.Unparen(x.Fun).(*ast.Ident)
	if !ok {
		return ""
	}
	return builtinObject(s.ti.objectOf(id))
}

// gives notes that the call x hands args, a method's receiver first, to fn.
func (w *ptWalk) gives(x *gnolang.CallExpr, fn *types.Func, args []string) {
	at := len(args) - len(x.Args)
	for i, a := range args {
		g := ptGiven{cell: a, fn: fn}
		if i >= at && at >= 0 {
			g.typ = w.t.ti.at(x.Args[i-at].GetSpan())
		} else if sel, ok := x.Func.(*gnolang.SelectorExpr); ok && at == 1 {
			g.typ = w.t.ti.at(sel.X.GetSpan())
		}
		if a != "" {
			w.p.lib = append(w.p.lib, g)
		}
	}
}

// funcOf is the function or method e names, nil for a function value.
func (s *writeScan) funcOf(e ast.Expr) *types.Func {
	e = ast.Unparen(e)
	if sel, ok := e.(*ast.SelectorExpr); ok {
		e = sel.Sel
	}
	id, _ := e.(*ast.Ident)
	fn, _ := s.ti.objectOf(id).(*types.Func)
	return fn
}

func (t *translator) bagType(typ types.Type) string {
	if typ == nil {
		return "value of any type"
	}
	return t.shortType(typ)
}
