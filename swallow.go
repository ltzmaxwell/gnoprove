package main

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
)

// A panic cuts the path in the model. Code that recovers it goes on with what
// was written before it, so three places are refused:
//   - `defer f()`, f unknown: f may call recover, and the function returns;
//   - code handed to a library that recovers;
//   - in a package with a rule, a call into code of others while a function
//     they can reach may panic after it wrote what the rule reads.
// Only the function deferred itself can recover, and a panic that leaves its
// realm cannot be recovered at all: a closure of another realm is harmless, a
// function or a value's method of a /p/ package is not.

// swallows says who recovers, by types.Func.FullName.
type swallows struct {
	direct map[string]bool // calls recover itself, so works when deferred
	deep   map[string]bool // it, or what it calls, recovers
	// writes is the types of what it, or what it calls, changes behind a
	// pointer, slice or map; with throughKey, what that pointer points to.
	writes map[string]map[string]bool
	// dyn is what a function calls through an interface or a function value,
	// impl what such a call may run among the libraries; see mayWrite.
	dyn    map[string]map[string]bool
	impl   map[string]map[string]bool
	calls  map[string][]string
	all    map[string]map[string]bool // mayWrite's answers
	stops  map[string]bool            // recovers' answers
	tested []types.Type               // interfaces some package asserts a value to be
	// handedOut is, by package path, the types it hands around (keeps.go).
	handedOut map[string]map[string]bool
	std       map[string]bool // paths the importer took from the standard library
	loop      []string        // pointerLoop's answers
}

// loops is where a library builds what pointerLoop looks for.
func (s *swallows) loops() string {
	if s == nil {
		return ""
	}
	return strings.Join(s.loop, ", ")
}

func newSwallows() *swallows {
	return &swallows{direct: map[string]bool{}, deep: map[string]bool{}, writes: map[string]map[string]bool{}, all: map[string]map[string]bool{}, dyn: map[string]map[string]bool{}, impl: map[string]map[string]bool{}, calls: map[string][]string{}, handedOut: map[string]map[string]bool{}, std: map[string]bool{}}
}

// note adds the functions of one package. Its imports are already there.
func (s *swallows) note(gofs []*ast.File, info *types.Info, pkg *types.Package) {
	if pkg == nil {
		return
	}
	s.handedOut[pkg.Path()] = passedAcross(gofs, info, pkg)
	s.all, s.stops = map[string]map[string]bool{}, map[string]bool{}
	put := func(to map[string]map[string]bool, k, v string) {
		if to[k] == nil {
			to[k] = map[string]bool{}
		}
		to[k][v] = true
	}
	calls := map[string][]string{}
	for _, f := range gofs {
		s.tested = append(s.tested, testedIfaces(f, info)...)
		for _, d := range f.Decls {
			var body ast.Node = d
			name, lits := "init of "+pkg.Path(), 0
			fd, isFunc := d.(*ast.FuncDecl)
			if isFunc {
				fn, ok := info.Defs[fd.Name].(*types.Func)
				if fd.Body == nil || !ok {
					continue
				}
				body, name = fd.Body, fn.FullName()
				if fn.Signature().Recv() != nil {
					put(s.impl, methodKey(fn), name)
				}
			}
			wrote := s.writes[name]
			if wrote == nil {
				wrote = map[string]bool{}
				s.writes[name] = wrote
			}
			called := map[*ast.Ident]bool{}
			write := func(l ast.Expr) {
				for p := range places(info, l) {
					if p.v != nil {
						maps.Copy(wrote, leadsTo(p.v.Type()))
					}
					wrote[p.typ] = true
				}
				for _, k := range throughTypes(info, l) {
					wrote[throughKey+k] = true
				}
			}
			var walk func(ast.Node) bool
			walk = func(n ast.Node) bool {
				for _, l := range storeSites(n) {
					write(l)
				}
				switch x := n.(type) {
				case *ast.FuncLit:
					lits++
					put(s.impl, valueKey(info.TypeOf(x)), name)
					ast.Inspect(x.Body, walk)
					lits--
					return false
				case *ast.CallExpr:
					switch callsBuiltin(info, x) {
					case "recover", "revive":
						s.deep[name] = s.deep[name] || lits == 0 || isFunc && runsCode(fd.Body, info)
						s.direct[name] = s.direct[name] || lits == 0
					case "delete", "copy", "append":
						if t := info.TypeOf(x.Args[0]); t != nil {
							for _, k := range spotTypes(t) {
								wrote[k], wrote[throughKey+k] = true, true
							}
						}
					}
					switch f := ast.Unparen(x.Fun).(type) {
					case *ast.Ident:
						called[f] = true
					case *ast.SelectorExpr:
						called[f.Sel] = true
					default:
						unlisted(f, 0) // unmarked: a name inside it counts as used as a value
					}
					if to := staticCallee(info, x); to != nil {
						calls[name] = append(calls[name], to.FullName())
					} else if m := namedFunc(info, x.Fun); m != nil && builtinObject(m) == "" {
						put(s.dyn, name, methodKey(m))
					} else if t := info.TypeOf(x.Fun); t != nil && !info.Types[x.Fun].IsType() && callsBuiltin(info, x) == "" {
						put(s.dyn, name, valueKey(t))
					}
				case *ast.SelectorExpr:
					if fn, ok := info.Uses[x.Sel].(*types.Func); ok && !called[x.Sel] {
						put(s.impl, valueKey(info.TypeOf(x)), fn.FullName())
					}
				case *ast.Ident:
					if fn, ok := info.Uses[x].(*types.Func); ok && !called[x] && fn.Signature().Recv() == nil {
						put(s.impl, valueKey(fn.Signature()), fn.FullName())
					}
				default:
					unlisted(x, kRuns) // only a call runs code, and storeSites has the writes
				}
				return true
			}
			ast.Inspect(body, walk)
		}
	}
	maps.Copy(s.calls, calls)
	for changed := true; changed; {
		changed = false
		for name, to := range calls {
			for _, c := range to {
				if s.deep[c] && !s.deep[name] {
					s.deep[name], changed = true, true
				}
				n := len(s.writes[name])
				if s.writes[name] != nil {
					maps.Copy(s.writes[name], s.writes[c])
				}
				changed = changed || len(s.writes[name]) != n
			}
		}
	}
}

// methodKey and valueKey name what a call through an interface, or through a
// function value, may run: any method of that name, or value of that type.
func methodKey(m *types.Func) string { return m.Name() + sigKey(m.Signature()) }

func valueKey(t types.Type) string {
	if t == nil {
		return ""
	}
	sig, _ := t.Underlying().(*types.Signature)
	return sigKey(sig)
}

func sigKey(sig *types.Signature) string {
	if sig == nil {
		return ""
	}
	key := fmt.Sprint(sig.Variadic())
	for _, tup := range []*types.Tuple{sig.Params(), sig.Results()} {
		key += "|"
		for v := range tup.Variables() {
			key += spotType(v.Type()) + ","
		}
	}
	return key
}

// reached is the library functions a call of name may run, itself included,
// and the keys of what they call through an interface or a function value.
func (s *swallows) reached(name string) (map[string]bool, map[string]bool) {
	seen, keys := map[string]bool{}, map[string]bool{}
	todo := []string{name}
	for len(todo) > 0 {
		n := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		if seen[n] {
			continue
		}
		seen[n] = true
		todo = append(todo, s.calls[n]...)
		for k := range s.dyn[n] {
			if !keys[k] {
				keys[k] = true
				todo = slices.AppendSeq(todo, maps.Keys(s.impl[k]))
			}
		}
	}
	return seen, keys
}

// recovers: name, or what it may run, stops a panic.
func (s *swallows) recovers(name string) bool {
	yes, ok := s.stops[name]
	if !ok {
		seen, _ := s.reached(name)
		for n := range seen {
			yes = yes || s.deep[n]
		}
		s.stops[name] = yes
	}
	return yes
}

// madeRecovering: a library makes a function value of type t that recovers.
func (s *swallows) madeRecovering(t types.Type) bool {
	for name := range s.impl[valueKey(t)] {
		if s.recovers(name) {
			return true
		}
	}
	return false
}

// mayWrite is writes[name] with what is called through an interface or a
// function value: sort.Ints changes its slice through its own Swap.
func (s *swallows) mayWrite(name string) map[string]bool {
	if out, ok := s.all[name]; ok {
		return out
	}
	out := map[string]bool{}
	seen, _ := s.reached(name)
	for n := range seen {
		maps.Copy(out, s.writes[n])
	}
	s.all[name] = out
	return out
}

// runsCode: body calls a function outside what it defers, so a recover there
// may stop a panic of others. errors.Is only guards a ==.
func runsCode(body *ast.BlockStmt, info *types.Info) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.DeferStmt:
			_, lit := ast.Unparen(x.Call.Fun).(*ast.FuncLit)
			found = found || !lit || len(x.Call.Args) > 0
			return false
		case *ast.CallExpr:
			found = found || callsBuiltin(info, x) == "" && !info.Types[x.Fun].IsType()
		default:
			unlisted(x, kRuns) // only a call runs code; the parts are visited
		}
		return true
	})
	return found
}

// callsBuiltin names the predeclared function x calls, or "".
func callsBuiltin(info *types.Info, x *ast.CallExpr) string {
	if id, ok := ast.Unparen(x.Fun).(*ast.Ident); ok {
		return builtinObject(info.Uses[id])
	}
	return ""
}

// writeRoot is the variable an assignment to l starts from, and whether it
// goes through a pointer, slice or map or changes a package variable.
func writeRoot(info *types.Info, l ast.Expr) (*types.Var, bool) {
	far := false
	for {
		switch x := ast.Unparen(l).(type) {
		case *ast.Ident:
			o := info.Uses[x]
			if o == nil {
				o = info.Defs[x]
			}
			v, _ := o.(*types.Var)
			return v, far || v != nil && packageVar(v)
		case *ast.SelectorExpr:
			if v, ok := info.Uses[x.Sel].(*types.Var); ok && packageVar(v) {
				return v, true
			}
			far = far || throughPointer(info, x)
			l = x.X
		case *ast.IndexExpr:
			if t := info.TypeOf(x.X); t != nil {
				_, arr := t.Underlying().(*types.Array)
				far = far || !arr
			}
			l = x.X
		case *ast.StarExpr:
			far, l = true, x.X
		case *ast.SliceExpr:
			far, l = true, x.X
		case *ast.UnaryExpr:
			l = x.X
		default:
			return nil, true
		}
	}
}

func packageVar(v *types.Var) bool {
	return !v.IsField() && v.Pkg() != nil && v.Parent() == v.Pkg().Scope()
}

func throughPointer(info *types.Info, x *ast.SelectorExpr) bool {
	if s := info.Selections[x]; s != nil {
		if fn, ok := s.Obj().(*types.Func); ok && len(s.Index()) == 1 {
			if _, ptr := fn.Signature().Recv().Type().(*types.Pointer); ptr {
				return false // a method may be called on nil
			}
		}
		return s.Indirect()
	}
	return false
}

// throughEmbedded: s goes through a pointer that is an embedded field.
func throughEmbedded(s *types.Selection) bool {
	t := s.Recv()
	for i, k := range s.Index()[:len(s.Index())-1] {
		if i > 0 && isPointerType(t) {
			return true
		}
		if p, ok := t.Underlying().(*types.Pointer); ok {
			t = p.Elem()
		}
		t = t.Underlying().(*types.Struct).Field(k).Type()
	}
	return len(s.Index()) > 1 && isPointerType(t)
}

// staticCallee is the function x names, nil for a function value, a built-in
// or a method of an interface.
func staticCallee(info *types.Info, x *ast.CallExpr) *types.Func {
	fn := namedFunc(info, x.Fun)
	if fn == nil || builtinObject(fn) != "" {
		return nil
	}
	if r := fn.Signature().Recv(); r != nil && types.IsInterface(r.Type()) {
		return nil
	}
	return fn
}

// namedFunc is the function or method e names, or nil.
func namedFunc(info *types.Info, e ast.Expr) *types.Func {
	var id *ast.Ident
	switch f := ast.Unparen(e).(type) {
	case *ast.Ident:
		id = f
	case *ast.SelectorExpr:
		id = f.Sel
	default:
		return nil
	}
	fn, _ := info.Uses[id].(*types.Func)
	return fn
}

// swallowed is what this package does about panics others may recover.
type swallowed struct {
	always  []lineMsg // refused in every package
	foreign []lineMsg // calls into code of others; msg says which
	half    []halfDone
	lent    []lentCode
}

// lentCode is a function of ours that a call may run under a contract, where
// the rules are assumed again after the call: argument arg of fn, or what the
// package variable slot holds.
type lentCode struct {
	line int
	fn   string // FullName
	arg  int
	slot string
	code halfDone // what it writes
}

// halfDone is a function others can reach that may panic at line after wrote.
type halfDone struct {
	who   string
	line  int
	wrote map[spot]bool
	// into is wrote where only a call of that function may panic: assumed not
	// to. If a function of ours escaped into its package, the rules are
	// asserted before the call.
	into  map[libFunc]map[spot]bool
	names map[string]bool // the package variables it, or what it calls, names
	fn    *types.Func     // nil for a function literal
	lit   token.Pos       // of the literal
}

// libFunc is a library function: its package's path and its FullName.
type libFunc struct {
	pkg, name string
	fn        *types.Func
}

func (h halfDone) size() int {
	n := len(h.wrote)
	for _, w := range h.into {
		n += len(w) + 1
	}
	return n
}

// spot is what a write may have changed: a package variable, or a value of
// type typ behind a pointer, slice or map; param when that came in as a
// parameter or the receiver. With call set it is what that call of library
// code, or of a function known only when it runs, may change.
type spot struct {
	v     *types.Var
	typ   string
	param bool
	in    bool     // something in v or behind it, not v as a whole
	at    ast.Expr // what leads to it, with v unset
	call  *ast.CallExpr
}

// findSwallowed fills swallowed for file self; half is of the whole package.
func findSwallowed(gofs []*ast.File, fset *token.FileSet, info *types.Info, pkg *types.Package, self, realm string, s *swallows, heldRuns, bound map[string]bool) *swallowed {
	out := &swallowed{}
	for _, f := range gofs {
		if filepath.Base(fset.Position(f.Pos()).Filename) != self {
			continue
		}
		for _, d := range f.Decls {
			var lits map[*types.Var]bool
			if fd, ok := d.(*ast.FuncDecl); ok {
				lits = onlyLits(fd, info)
			}
			ast.Inspect(d, func(n ast.Node) bool {
				note := func(to *[]lineMsg, n ast.Node, format string, args ...any) {
					*to = append(*to, lineMsg{fset.Position(n.Pos()).Line, fmt.Sprintf(format, args...)})
				}
				if x, ok := n.(*ast.DeferStmt); ok {
					if why := mayRecover(x.Call, info, lits, s); why != "" {
						note(&out.always, x, "defer %s is unsupported: %s, and then this function returns after a panic; write defer func() { ... }()", types.ExprString(x.Call.Fun), why)
					}
					return true
				}
				x, ok := n.(*ast.CallExpr)
				if ok && printsOthers(info, x) {
					note(&out.foreign, x, "%s, which runs Error or String of what it is given", types.ExprString(x.Fun))
				}
				if !ok || info.Types[x.Fun].IsType() || callsBuiltin(info, x) != "" {
					return true
				}
				fn := staticCallee(info, x)
				if fn != nil && fn.Pkg() != pkg && s.deep[fn.FullName()] && slices.ContainsFunc(x.Args, func(a ast.Expr) bool { return carriesCode(info, a, s.std) }) {
					note(&out.always, x, "handing code to %s is unsupported: it recovers a panic, so what was written before the panic stays", types.ExprString(x.Fun))
				}
				if why := runsForeign(x, fn, info, pkg, lits, heldRuns, s); why != "" {
					note(&out.foreign, x, "%s", why)
				}
				return true
			})
		}
	}
	h := &halves{retypes: map[ast.Node][]retype{}, info: info, fset: fset, pkg: pkg, s: s, wrote: map[*types.Func]map[spot]bool{}, half: map[*types.Func]halfDone{}, lits: map[*types.Var]bool{}, fresh: freshLocals(gofs, info, pkg), grown: grownLocals(gofs, info), bound: bound, realm: isRealmPath(realm)}
	for _, f := range gofs {
		noteRetypes(f, info, h.retypes)
	}
	h.made, h.setElsewhere = madeLocals(gofs, info)
	out.half = h.find(gofs)
	for _, f := range gofs {
		if filepath.Base(fset.Position(f.Pos()).Filename) == self {
			out.lent = append(out.lent, h.lent(f)...)
		}
	}
	return out
}

// printsOthers: x prints a value whose Error or String others may have written.
func printsOthers(info *types.Info, x *ast.CallExpr) bool {
	b := callsBuiltin(info, x)
	return (b == "print" || b == "println") && slices.ContainsFunc(x.Args, func(a ast.Expr) bool {
		tv := info.Types[a]
		if tv.Type == nil || tv.IsNil() || !typeMayDispatchPrint(tv.Type) {
			return false
		}
		return typeReaches(tv.Type, nil, types.IsInterface) || holdsCode(tv.Type, map[types.Type]bool{})
	})
}

// onlyLits is the local variables of fd that only ever hold function literals.
func onlyLits(fd *ast.FuncDecl, info *types.Info) map[*types.Var]bool {
	lit, other := map[*types.Var]bool{}, map[*types.Var]bool{}
	set := func(l, r ast.Expr) {
		id, ok := ast.Unparen(l).(*ast.Ident)
		if !ok {
			return
		}
		o := info.Defs[id]
		if o == nil {
			o = info.Uses[id]
		}
		if v, ok := o.(*types.Var); ok {
			if _, ok := r.(*ast.FuncLit); ok {
				lit[v] = true
			} else {
				other[v] = true
			}
		}
	}
	given := func(typ *ast.FuncType) { // a parameter holds what the caller hands over
		for _, p := range typ.Params.List {
			for _, id := range p.Names {
				set(id, nil)
			}
		}
	}
	ast.Inspect(fd, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.AssignStmt:
			for i, l := range x.Lhs {
				if len(x.Rhs) == len(x.Lhs) {
					set(l, ast.Unparen(x.Rhs[i]))
				} else {
					set(l, nil)
				}
			}
		case *ast.ValueSpec:
			for i, l := range x.Names {
				if len(x.Values) == len(x.Names) {
					set(l, ast.Unparen(x.Values[i]))
				} else if len(x.Values) > 0 {
					set(l, nil)
				}
			}
		case *ast.RangeStmt:
			if x.Key != nil {
				set(x.Key, nil)
			}
			if x.Value != nil {
				set(x.Value, nil)
			}
		case *ast.UnaryExpr:
			if x.Op == token.AND {
				set(x.X, nil)
			}
		case *ast.FuncDecl:
			given(x.Type)
		case *ast.FuncLit:
			given(x.Type)
		case *ast.TypeSwitchStmt:
			for _, v := range clauseVars(info, x) {
				other[v] = true
			}
		default:
			unlisted(x, kBinds) // only these give a variable a function
		}
		return true
	})
	maps.DeleteFunc(lit, func(v *types.Var, _ bool) bool { return other[v] || packageVar(v) })
	return lit
}

// clauseVars is the variables of `switch v := x.(type)`, one for each case.
func clauseVars(info *types.Info, x *ast.TypeSwitchStmt) (out []*types.Var) {
	for _, c := range x.Body.List {
		if v, ok := info.Implicits[c].(*types.Var); ok {
			out = append(out, v)
		}
	}
	return out
}

// ownLit: e is a function literal, or a local variable that only holds them.
func ownLit(info *types.Info, e ast.Expr, lits map[*types.Var]bool) bool {
	switch x := ast.Unparen(e).(type) {
	case *ast.FuncLit:
		return true
	case *ast.Ident:
		v, ok := info.Uses[x].(*types.Var)
		return ok && lits[v]
	default:
		unlisted(x, 0) // false: it counts as the code of others
	}
	return false
}

// mayRecover says why the function a defer calls may stop a panic. A recover
// this package writes is refused where it stands.
func mayRecover(x *ast.CallExpr, info *types.Info, lits map[*types.Var]bool, s *swallows) string {
	if callsBuiltin(info, x) != "" || info.Types[x.Fun].IsType() || ownLit(info, x.Fun, lits) {
		return ""
	}
	fn := namedFunc(info, x.Fun)
	switch {
	case fn == nil:
		return "it is a function value, which may call recover"
	case openMethod(fn):
		return "another package may implement it and call recover"
	case s.direct[fn.FullName()]:
		return "it calls recover"
	}
	return ""
}

// carriesCode: a is a function, or a value whose type can hold one. A realm
// holds none of ours, nor does plain data of the standard library.
func carriesCode(info *types.Info, a ast.Expr, std map[string]bool) bool {
	tv := info.Types[a]
	return !plainStd(tv.Type, std) && tv.Type != nil && !tv.IsNil() && !isRealmType(tv.Type) && (runnable(tv.Type) || holdsCode(tv.Type, map[types.Type]bool{}))
}

// plainStd: t is declared by the VM or its standard library and leads to
// nothing a method could change, as runtime.Realm and address do.
func plainStd(t types.Type, std map[string]bool) bool {
	n, ok := types.Unalias(t).(*types.Named)
	if !ok || changeable(n) || holdsCode(n, map[types.Type]bool{}) {
		return false
	}
	pkg := n.Obj().Pkg()
	return pkg == nil || pkg.Path() == gnoBuiltinsPkg || std[pkg.Path()]
}

// runnable: a value of type t is a function or has methods.
func runnable(t types.Type) bool {
	if _, ok := t.Underlying().(*types.Signature); ok {
		return true
	}
	return types.NewMethodSet(t).Len() > 0
}

// runsForeign says how call x may run code of others in this realm, or "".
func runsForeign(x *ast.CallExpr, fn *types.Func, info *types.Info, pkg *types.Package, lits map[*types.Var]bool, heldRuns map[string]bool, s *swallows) string {
	name := types.ExprString(x.Fun)
	if fn == nil {
		if f := namedFunc(info, x.Fun); f != nil {
			if openMethod(f) && f.Exported() { // others have no hidden method of ours
				return "the method " + name + " of an interface"
			}
			return ""
		}
		switch {
		case ownLit(info, x.Fun, lits):
		case slices.ContainsFunc(x.Args, func(a ast.Expr) bool { return carriesCode(info, a, s.std) }):
			return "the function value " + name + ", which is given code"
		case s.madeRecovering(info.TypeOf(x.Fun)):
			return "the function value " + name + ", which a library may have made"
		}
		return ""
	}
	if fn.Pkg() == pkg {
		return ""
	}
	if heldRuns[fn.FullName()] {
		return name + ", which runs what it was given"
	}
	for _, a := range x.Args {
		if _, isFunc := typeUnder(info.TypeOf(a)).(*types.Signature); isFunc && !ownLit(info, a, lits) {
			if f := namedFunc(info, a); f == nil || f.Pkg() != pkg || openMethod(f) {
				return name + ", which is given a function of others"
			}
		}
	}
	return ""
}

// halves finds the functions that may panic between two writes.
type halves struct {
	info         *types.Info
	fset         *token.FileSet
	pkg          *types.Package
	s            *swallows
	wrote        map[*types.Func]map[spot]bool
	half         map[*types.Func]halfDone
	fresh        map[*types.Var]bool   // see freshLocals
	lits         map[*types.Var]bool   // locals that only hold literals: their calls are ours
	bound        map[string]bool       // see boundNames
	grown        map[*types.Var]bool   // see grownLocals
	made         map[*types.Var]bool   // see madeLocals
	realm        bool                  // the package is a realm, whose writes the proof checks
	retypes      map[ast.Node][]retype // values that become ones of another type where no conversion is written
	setElsewhere map[*types.Var]bool   // locals that other code than their function's own lines may set
	units        []*unit
	uses         map[*types.Func][]types.Type // the types a function has where it is used as a value
}

// unit is a function or a function literal of the package.
type unit struct {
	fn      *types.Func
	in      *types.Func // the function around a literal
	who     string
	body    *ast.BlockStmt
	typ     types.Type // of a literal
	lit     token.Pos  // where it begins
	exposed bool
	wrote   map[spot]bool
	half    halfDone
}

// values is the package's functions that a value of type t may be.
func (h *halves) values(t types.Type) (out []*unit) {
	if t == nil {
		return nil
	}
	same := func(u types.Type) bool { return u != nil && types.Identical(u.Underlying(), t.Underlying()) }
	for _, u := range h.units {
		if u.fn == nil && same(u.typ) || slices.ContainsFunc(h.uses[u.fn], same) {
			out = append(out, u)
		}
	}
	return out
}

func (h *halves) find(gofs []*ast.File) []halfDone {
	h.uses = map[*types.Func][]types.Type{}
	for _, f := range gofs {
		called := map[*ast.Ident]bool{}
		ast.Inspect(f, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.CallExpr:
				switch f := ast.Unparen(x.Fun).(type) {
				case *ast.Ident:
					called[f] = true
				case *ast.SelectorExpr:
					called[f.Sel] = true
				default:
					unlisted(f, 0) // unmarked: a name inside it counts as used as a value
				}
			case *ast.SelectorExpr:
				if fn, ok := h.info.Uses[x.Sel].(*types.Func); ok && !called[x.Sel] {
					h.uses[fn] = append(h.uses[fn], h.info.TypeOf(x))
				}
			case *ast.Ident:
				if fn, ok := h.info.Uses[x].(*types.Func); ok && !called[x] {
					h.uses[fn] = append(h.uses[fn], fn.Signature())
				}
			default:
				unlisted(x, kRuns) // a function is used by its name, and every name is visited
			}
			return true
		})
	}
	for _, f := range gofs {
		for _, d := range f.Decls {
			var outer *types.Func
			who := "a function literal of the package"
			if fd, ok := d.(*ast.FuncDecl); ok && fd.Body != nil {
				fn, ok := h.info.Defs[fd.Name].(*types.Func)
				if !ok {
					continue
				}
				who = "a function literal of " + fn.Name()
				outer = fn
				maps.Copy(h.lits, onlyLits(fd, h.info))
				h.units = append(h.units, &unit{fn: fn, in: fn, who: fn.Name(), body: fd.Body, exposed: !crossing(fn.Signature()) && (fn.Exported() || h.uses[fn] != nil)})
			}
			ast.Inspect(d, func(n ast.Node) bool {
				if l, ok := n.(*ast.FuncLit); ok {
					h.units = append(h.units, &unit{in: outer, who: who, body: l.Body, typ: h.info.TypeOf(l), lit: l.Pos(), exposed: !crossing(h.info.TypeOf(l))})
				}
				return true
			})
		}
	}
	names := h.namedVars(gofs)
	var out []halfDone
	for changed := true; changed; {
		changed, out = false, nil
		for _, u := range h.units {
			w, at := h.scan(u.body)
			at.who, at.names, at.fn, at.lit = u.who, names[u.in], u.fn, u.lit
			if len(w) != len(u.wrote) || at.size() != u.half.size() {
				u.wrote, u.half, changed = w, at, true
				if u.fn != nil {
					h.wrote[u.fn], h.half[u.fn] = w, at
				}
			}
			if u.exposed && at.size() > 0 {
				out = append(out, at)
			}
		}
	}
	return out
}

// freshLocals is the locals declared `var b strings.Builder`, of a struct of
// another package, and never assigned: what its methods write is all its own.
func freshLocals(gofs []*ast.File, info *types.Info, pkg *types.Package) map[*types.Var]bool {
	out := map[*types.Var]bool{}
	drop := func(e ast.Expr) {
		if e != nil {
			v, _ := writeRoot(info, e)
			delete(out, v)
		}
	}
	for _, f := range gofs {
		ast.Inspect(f, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.ValueSpec:
				for _, id := range x.Names {
					v, ok := info.Defs[id].(*types.Var)
					if !ok || packageVar(v) || len(x.Values) > 0 {
						continue
					}
					if named, ok := types.Unalias(v.Type()).(*types.Named); ok && named.Obj().Pkg() != pkg {
						_, out[v] = named.Underlying().(*types.Struct)
					}
				}
			case *ast.AssignStmt:
				for _, l := range x.Lhs {
					drop(l)
				}
			case *ast.UnaryExpr:
				if x.Op == token.AND {
					drop(x.X)
				}
			case *ast.RangeStmt:
				drop(x.Key)
				drop(x.Value)
			case *ast.CallExpr: // a method may keep what it is given, or hand out what is inside
				if sel, ok := ast.Unparen(x.Fun).(*ast.SelectorExpr); ok && info.Selections[sel] != nil &&
					(slices.ContainsFunc(x.Args, func(a ast.Expr) bool { return holdsRef(info.TypeOf(a)) }) || givesChangeable(info.TypeOf(x))) {
					drop(sel.X)
				}
			case *ast.IncDecStmt, *ast.FuncDecl, *ast.FuncLit, *ast.TypeSwitchStmt:
				// a number; and variables that no ValueSpec declares
			default:
				unlisted(x, kWrites|kBinds) // only what sets a variable, or runs its methods
			}
			return true
		})
	}
	return out
}

// givesChangeable: one of a call's results, of type t, leads to memory.
func givesChangeable(t types.Type) bool {
	if tup, ok := t.(*types.Tuple); ok {
		return slices.ContainsFunc(slices.Collect(tup.Variables()), func(v *types.Var) bool { return changeable(v.Type()) })
	}
	return t == nil || changeable(t)
}

// grownLocals is the local slices that start nil or new and change only by
// `v = append(v, ...)`: the items behind them are nobody else's.
func grownLocals(gofs []*ast.File, info *types.Info) map[*types.Var]bool {
	out, no := map[*types.Var]bool{}, map[*types.Var]bool{}
	back := map[*ast.CallExpr]bool{} // assigned to the variable it reads
	obj := func(e ast.Expr) *types.Var {
		id, ok := ast.Unparen(e).(*ast.Ident)
		if !ok {
			return nil
		}
		v, _ := info.ObjectOf(id).(*types.Var)
		return v
	}
	set := func(l, r ast.Expr) {
		v := obj(l)
		if v == nil || packageVar(v) {
			return
		}
		ok := false
		switch x := r.(type) {
		case *ast.CompositeLit:
			ok = true
		case *ast.CallExpr:
			b := callsBuiltin(info, x)
			ok = b == "make" || b == "append" && (obj(x.Args[0]) == v || info.Types[x.Args[0]].IsNil())
			back[x] = ok
		case *ast.Ident:
			ok = info.Types[x].IsNil()
		default:
			unlisted(x, 0) // not ok: the variable is ruled out
		}
		if ok {
			out[v] = true
		} else {
			no[v] = true
		}
	}
	for _, f := range gofs {
		ast.Inspect(f, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.ValueSpec:
				for i, l := range x.Names {
					if len(x.Values) == len(x.Names) {
						set(l, ast.Unparen(x.Values[i]))
					} else if len(x.Values) > 0 {
						set(l, nil)
					} else if v := obj(l); v != nil && !packageVar(v) {
						out[v] = true
					}
				}
			case *ast.AssignStmt:
				for i, l := range x.Lhs {
					if len(x.Rhs) == len(x.Lhs) {
						set(l, ast.Unparen(x.Rhs[i]))
					} else {
						set(l, nil)
					}
				}
			case *ast.RangeStmt:
				for _, l := range []ast.Expr{x.Key, x.Value} {
					if l != nil {
						set(l, nil)
					}
				}
			case *ast.UnaryExpr:
				if x.Op == token.AND {
					set(x.X, nil)
				}
			case *ast.SliceExpr:
				set(x.X, nil)
			case *ast.CallExpr:
				if callsBuiltin(info, x) == "append" && !back[x] {
					set(x.Args[0], nil)
				}
			case *ast.TypeSwitchStmt:
				for _, v := range clauseVars(info, x) {
					no[v] = true
				}
			case *ast.IncDecStmt, *ast.FuncDecl, *ast.FuncLit:
				// a number; and parameters, ruled out below
			default:
				unlisted(x, kWrites|kBinds) // only what sets the slice, or shares its items
			}
			return true
		})
	}
	maps.DeleteFunc(out, func(v *types.Var, _ bool) bool {
		return no[v] || v.Kind() != types.LocalVar && v.Kind() != types.ResultVar
	})
	return out
}

// madeLocals is the locals set once, to a new object, and lent the ones a call
// may set: their address is taken, or a function literal assigns them.
func madeLocals(gofs []*ast.File, info *types.Info) (made, lent map[*types.Var]bool) {
	made, lent = map[*types.Var]bool{}, map[*types.Var]bool{}
	sets := map[*types.Var]int{}
	local := func(e ast.Expr) *types.Var {
		id, _ := ast.Unparen(e).(*ast.Ident)
		if id == nil {
			return nil
		}
		v, _ := info.ObjectOf(id).(*types.Var)
		if v == nil || packageVar(v) || fromOutside(v) {
			return nil
		}
		return v
	}
	fresh := func(e ast.Expr) bool {
		switch x := ast.Unparen(e).(type) {
		case *ast.CompositeLit:
			return true
		case *ast.UnaryExpr:
			_, lit := ast.Unparen(x.X).(*ast.CompositeLit)
			return x.Op == token.AND && lit
		case *ast.CallExpr:
			b := callsBuiltin(info, x)
			return b == "make" || b == "new"
		default:
			unlisted(x, 0) // false: it may be an object of others
		}
		return false
	}
	for _, f := range gofs {
		var lits []*ast.FuncLit
		set := func(l, r ast.Expr) {
			v := local(l)
			if id, ok := ast.Unparen(l).(*ast.Ident); ok && len(lits) > 0 {
				if o, ok := info.ObjectOf(id).(*types.Var); ok && o.Pos() < lits[len(lits)-1].Pos() {
					lent[o] = true
				}
			}
			if v != nil {
				sets[v]++
				made[v] = r != nil && fresh(r)
			}
		}
		var up []ast.Node
		ast.Inspect(f, func(n ast.Node) bool {
			if n == nil {
				if l, ok := up[len(up)-1].(*ast.FuncLit); ok && len(lits) > 0 && lits[len(lits)-1] == l {
					lits = lits[:len(lits)-1]
				}
				up = up[:len(up)-1]
				return true
			}
			up = append(up, n)
			switch x := n.(type) {
			case *ast.FuncLit:
				lits = append(lits, x)
			case *ast.ValueSpec:
				for i, l := range x.Names {
					if len(x.Values) == len(x.Names) {
						set(l, x.Values[i])
					} else {
						set(l, nil)
					}
				}
			case *ast.AssignStmt:
				for i, l := range x.Lhs {
					if len(x.Rhs) == len(x.Lhs) {
						set(l, x.Rhs[i])
					} else {
						set(l, nil)
					}
				}
			case *ast.RangeStmt:
				for _, l := range []ast.Expr{x.Key, x.Value} {
					if l != nil {
						set(l, nil)
					}
				}
			case *ast.UnaryExpr:
				if id, ok := ast.Unparen(x.X).(*ast.Ident); ok && x.Op == token.AND {
					if o, ok := info.Uses[id].(*types.Var); ok {
						lent[o] = true
					}
				}
			case *ast.TypeSwitchStmt:
				for _, v := range clauseVars(info, x) {
					sets[v]++
				}
			case *ast.FuncDecl:
				// its parameters are from outside (local)
			default:
				unlisted(x, kBinds) // only what sets a variable, or takes its address
			}
			return true
		})
	}
	maps.DeleteFunc(made, func(v *types.Var, ok bool) bool { return !ok || sets[v] != 1 || lent[v] })
	return made, lent
}

// crossing: a function of type t takes a realm first. Only its own realm or a
// call with cross runs it, so a panic of it is never recovered.
func crossing(t types.Type) bool {
	sig, ok := t.(*types.Signature)
	return ok && sig.Params().Len() > 0 && isRealmType(sig.Params().At(0).Type())
}

// namedVars is the package variables each function, or what it calls or
// mentions, names; nil collects those outside every function.
func (h *halves) namedVars(gofs []*ast.File) map[*types.Func]map[string]bool {
	out, to := map[*types.Func]map[string]bool{nil: {}}, map[*types.Func][]*types.Func{}
	for _, f := range gofs {
		for _, d := range f.Decls {
			var fn *types.Func
			if fd, ok := d.(*ast.FuncDecl); ok {
				fn, _ = h.info.Defs[fd.Name].(*types.Func)
			}
			if out[fn] == nil {
				out[fn] = map[string]bool{}
			}
			ast.Inspect(d, func(n ast.Node) bool {
				if x, ok := n.(*ast.CallExpr); ok && !h.info.Types[x.Fun].IsType() && callsBuiltin(h.info, x) == "" && namedFunc(h.info, x.Fun) == nil {
					for _, u := range h.values(h.info.TypeOf(x.Fun)) {
						to[fn] = append(to[fn], u.in)
					}
				}
				if id, ok := n.(*ast.Ident); ok {
					switch o := h.info.Uses[id].(type) {
					case *types.Var:
						if packageVar(o) && o.Pkg() == h.pkg {
							out[fn][o.Name()] = true
						}
					case *types.Func:
						to[fn] = append(to[fn], o)
						if r := o.Signature().Recv(); r != nil && types.IsInterface(r.Type()) {
							for _, u := range h.units {
								if u.fn != nil && u.fn.Id() == o.Id() && u.fn.Signature().Recv() != nil {
									to[fn] = append(to[fn], u.fn)
								}
							}
						}
					}
				}
				return true
			})
		}
	}
	for changed := true; changed; {
		changed = false
		for fn, callees := range to {
			for _, c := range callees {
				n := len(out[fn])
				maps.Copy(out[fn], out[c])
				changed = changed || len(out[fn]) != n
			}
		}
	}
	return out
}

// scan walks body in the order it is written: what it writes, and what was
// written when something may panic. A loop is walked twice.
func (h *halves) scan(body *ast.BlockStmt) (map[spot]bool, halfDone) {
	wrote, half := map[spot]bool{}, halfDone{wrote: map[spot]bool{}, into: map[libFunc]map[spot]bool{}}
	solid := map[followed]bool{} // what a statement before this one was let do
	jumpy := jumps(body)
	var gones []func(types.Object) bool
	forget := func(gone func(types.Object) bool) {
		maps.DeleteFunc(solid, func(f followed, _ bool) bool { return gone(f.o) })
		gones = append(gones, gone)
	}
	held := func(f followed) { // f.o is only set by name, and lines run as written
		if v, ok := f.o.(*types.Var); ok && !jumpy && !h.setElsewhere[v] {
			solid[f] = true
		}
	}
	panics := func(n ast.Node, more halfDone, lib libFunc) {
		if half.line == 0 && len(wrote)+len(more.wrote)+len(more.into) > 0 {
			half.line = h.fset.Position(n.Pos()).Line
		}
		if lib == (libFunc{}) {
			maps.Copy(half.wrote, wrote)
		} else if len(wrote) > 0 {
			more.into = map[libFunc]map[spot]bool{lib: wrote}
		}
		maps.Copy(half.wrote, more.wrote)
		for p, w := range more.into {
			if half.into[p] == nil {
				half.into[p] = map[spot]bool{}
			}
			maps.Copy(half.into[p], w)
		}
	}
	stop := func(n ast.Node) { panics(n, halfDone{}, libFunc{}) }
	write := func(l ast.Expr) {
		if id, ok := ast.Unparen(l).(*ast.Ident); ok {
			o := h.info.ObjectOf(id)
			forget(func(p types.Object) bool { return p == o })
		} else if p := h.owner(l); p == nil || !solid[followed{p, true}] {
			if !h.ours(l) {
				stop(l) // the VM stops a write to what another realm made
			}
			held(followed{p, true})
		}
		if ix, ok := ast.Unparen(l).(*ast.IndexExpr); ok && isMapType(h.info.TypeOf(ix.X)) {
			stop(l) // a nil map
		}
		maps.Copy(wrote, places(h.info, l))
	}
	var walk func(ast.Node) bool
	var later []ast.Node            // deferred calls
	tags := map[ast.Node]ast.Expr{} // what a case is compared with
	each := func(ns ...ast.Node) {
		for _, n := range ns {
			ast.Inspect(n, walk)
		}
	}
	// parts walks what an expression is made of, which runs before it can stop.
	parts := func(n ast.Node) {
		ast.Inspect(n, func(m ast.Node) bool {
			if m != nil && m != n {
				each(m)
			}
			return m == n
		})
	}
	// inside runs do for code that may not run, or stop halfway: what was solid
	// before still is, unless do sets it anywhere.
	inside := func(do func()) {
		outer, n := maps.Clone(solid), len(gones)
		do()
		solid = outer
		for _, gone := range gones[n:] {
			maps.DeleteFunc(solid, func(f followed, _ bool) bool { return gone(f.o) })
		}
	}
	maybe := func(n ast.Node) { inside(func() { each(n) }) }
	var turning ast.Node
	walk = func(n ast.Node) bool {
		if rs := h.retypes[n]; n != nil && n != turning && len(rs) > 0 { // what it is made of runs first
			outer := turning
			turning = n
			each(n)
			turning = outer
			e, _ := n.(ast.Expr)
			if r, ok := n.(*ast.RangeStmt); ok {
				e = r.X
			}
			if e == nil || slices.ContainsFunc(rs, func(r retype) bool { return h.mayNotConvert(e, r.to) }) {
				stop(n)
			}
			return false
		}
		switch x := n.(type) {
		case *ast.ForStmt:
			if x.Init != nil {
				each(x.Init)
			}
			if x.Cond != nil {
				each(x.Cond)
			}
			inside(func() {
				for range 2 {
					each(x.Body)
					if x.Post != nil {
						each(x.Post)
					}
					if x.Cond != nil {
						each(x.Cond)
					}
				}
			})
			return false
		case *ast.IfStmt:
			if x.Init != nil {
				each(x.Init)
			}
			each(x.Cond, x.Body)
			if x.Else != nil {
				maybe(x.Else)
			}
			return false
		case *ast.RangeStmt:
			each(x.X)
			if isPointerType(h.info.TypeOf(x.X)) {
				stop(x)
			}
			inside(func() {
				for range 2 {
					for _, l := range []ast.Expr{x.Key, x.Value} {
						if l != nil && x.Tok == token.ASSIGN {
							each(l)
							write(l)
							stop(l) // the other one, or the place of this one
						}
					}
					each(x.Body)
				}
			})
			return false
		case *ast.AssignStmt:
			for _, l := range x.Lhs { // the operands of a place come first, the place last
				parts(ast.Unparen(l))
			}
			for _, r := range x.Rhs {
				each(r)
			}
			for _, l := range x.Lhs {
				each(l)
			}
			switch x.Tok {
			case token.QUO_ASSIGN, token.REM_ASSIGN, token.SHL_ASSIGN, token.SHR_ASSIGN:
				if h.info.Types[x.Rhs[0]].Value == nil {
					stop(x)
				}
			}
			for _, l := range x.Lhs {
				write(l)
			}
			if slices.ContainsFunc(x.Lhs[1:], notName) || len(x.Lhs) > 1 && notName(x.Lhs[0]) {
				stop(x) // each place is looked up when its turn comes
			}
			return false
		case *ast.IncDecStmt:
			each(x.X)
			write(x.X)
			return false
		case *ast.BinaryExpr:
			if x.Op == token.LAND || x.Op == token.LOR {
				each(x.X)
				maybe(x.Y)
				return false
			}
			if (x.Op == token.QUO || x.Op == token.REM || x.Op == token.SHL || x.Op == token.SHR) && h.info.Types[x.Y].Value == nil {
				each(x.X, x.Y)
				stop(x)
				return false
			}
			if (x.Op == token.EQL || x.Op == token.NEQ) && h.mayNotCompare(x.X, x.Y) {
				each(x.X, x.Y)
				stop(x)
				return false
			}
		case *ast.SwitchStmt:
			for _, c := range x.Body.List {
				tags[c] = x.Tag
			}
		case *ast.DeferStmt:
			later = append(later, x.Call)
		case *ast.CompositeLit:
			parts(x)
			if isMapType(h.info.TypeOf(x)) && holdsAny(h.info.TypeOf(x).Underlying().(*types.Map).Key()) {
				stop(x)
			}
			return false
		case *ast.IndexExpr:
			parts(x)
			if m, ok := typeUnder(h.info.TypeOf(x.X)).(*types.Map); !ok || holdsAny(m.Key()) {
				stop(x)
			}
			return false
		case *ast.BlockStmt, *ast.CaseClause:
			if n != body {
				stmts := []ast.Stmt(nil)
				if b, ok := n.(*ast.BlockStmt); ok {
					stmts = b.List
				} else {
					c := n.(*ast.CaseClause)
					stmts = c.Body
					for _, e := range c.List { // the body may run without any one of them
						if maybe(e); tags[c] != nil && h.mayNotCompare(tags[c], e) {
							stop(e)
						}
					}
				}
				inside(func() {
					for _, s := range stmts {
						each(s)
					}
				})
				return false
			}
		case *ast.StarExpr:
			parts(x)
			if id, ok := ast.Unparen(x.X).(*ast.Ident); !ok || !solid[followed{h.info.Uses[id], false}] {
				stop(x)
			}
			return false
		case *ast.SliceExpr, *ast.TypeAssertExpr:
			parts(x)
			stop(x)
			return false
		case *ast.SelectorExpr:
			parts(x)
			if !throughPointer(h.info, x) {
				return false
			}
			id, ok := ast.Unparen(x.X).(*ast.Ident)
			if !ok || throughEmbedded(h.info.Selections[x]) || !solid[followed{h.info.Uses[id], false}] {
				stop(x)
			}
			if ok && isPointerType(h.info.TypeOf(id)) {
				held(followed{h.info.Uses[id], false})
			}
			return false
		case *ast.CallExpr:
			h.call(x, each, wrote, panics)
			forget(func(o types.Object) bool { v, ok := o.(*types.Var); return !ok || packageVar(v) || h.setElsewhere[v] })
			return false
		case nil, *ast.Ident, *ast.BasicLit, *ast.FuncLit, *ast.ParenExpr, *ast.UnaryExpr, *ast.KeyValueExpr,
			*ast.ArrayType, *ast.StructType, *ast.FuncType, *ast.InterfaceType, *ast.MapType, *ast.Ellipsis,
			*ast.Field, *ast.FieldList, *ast.DeclStmt, *ast.GenDecl, *ast.ValueSpec, *ast.TypeSpec,
			*ast.ExprStmt, *ast.TypeSwitchStmt, *ast.ReturnStmt, *ast.BranchStmt,
			*ast.LabeledStmt, *ast.EmptyStmt, *ast.Comment, *ast.CommentGroup:
			// these do nothing themselves that can stop
		default:
			stop(n)
		}
		return true
	}
	ast.Inspect(body, walk)
	if jumpy {
		ast.Inspect(body, walk)
	}
	for range 2 {
		clear(solid)
		each(later...) // they run last, in the other order, wherever the body stopped
	}
	return wrote, half
}

// followed is a pointer in o that was read through, or written through.
type followed struct {
	o     types.Object
	write bool
}

// owner is the local or package variable whose value names the object l is a
// part of: p in p.a.b = x and *p = x, or nil.
func (h *halves) owner(l ast.Expr) types.Object {
	for {
		switch x := ast.Unparen(l).(type) {
		case *ast.SelectorExpr:
			if throughPointer(h.info, x) {
				if throughEmbedded(h.info.Selections[x]) {
					return nil
				}
				l = &ast.StarExpr{X: x.X}
			} else {
				l = x.X
			}
		case *ast.StarExpr:
			id, _ := ast.Unparen(x.X).(*ast.Ident)
			if id == nil {
				return nil
			}
			return h.info.Uses[id]
		default:
			return nil
		}
	}
}

// ours: a write to l cannot stop for who made what l is in. In a realm the
// proof has to show that before each write (writeChecks). Elsewhere it is so
// for what lies in a variable by value and for an object made here.
func (h *halves) ours(l ast.Expr) bool {
	v, far := writeRoot(h.info, l)
	if h.othersPart(l, v) {
		return false
	}
	return !far || h.made[v] || h.realm
}

// othersPart: l is in a variable of another package, or in a value that the VM
// keeps read only though it lies in a variable here: one of a type another
// realm declares, or of a struct type without a name that came from one.
func (h *halves) othersPart(l ast.Expr, v *types.Var) bool {
	if v != nil && packageVar(v) && v.Pkg() != h.pkg {
		return true
	}
	for e := ast.Unparen(l); ; {
		switch x := e.(type) {
		case *ast.SelectorExpr:
			e = ast.Unparen(x.X)
		case *ast.IndexExpr:
			e = ast.Unparen(x.X)
		case *ast.SliceExpr:
			e = ast.Unparen(x.X)
		case *ast.UnaryExpr:
			e = ast.Unparen(x.X)
		case *ast.StarExpr:
			e = ast.Unparen(x.X)
			continue
		default:
			return false
		}
		if t := derefType(h.info.TypeOf(e)); h.othersValue(t) && !(namedType(t) == nil && (h.made[v] || h.fresh[v])) {
			return true
		}
	}
}

// othersValue: a struct or an array of type t may be another realm's wherever
// it lies. One with a type of a library is a copy that belongs to this realm.
func (h *halves) othersValue(t types.Type) bool {
	if n := namedType(t); n != nil {
		return n.Obj().Pkg() != nil && n.Obj().Pkg() != h.pkg && isRealmPath(n.Obj().Pkg().Path())
	}
	switch u := types.Unalias(t).(type) {
	case *types.Struct:
		return true
	case *types.Array:
		return h.othersValue(u.Elem())
	}
	return false
}

// declares: t is a named type of this package.
func (h *halves) declares(t types.Type) bool {
	n, ok := types.Unalias(t).(*types.Named)
	return ok && n.Obj().Pkg() == h.pkg
}

// mayNotConvert: the VM stops a conversion of e to a to when e is another
// realm's object, or was read from one.
func (h *halves) mayNotConvert(e ast.Expr, to types.Type) bool {
	e = ast.Unparen(e)
	from := h.info.TypeOf(e)
	if from == nil || to == nil || h.info.Types[e].IsNil() || types.Identical(from, to) {
		return false
	}
	switch u := from.Underlying().(type) {
	case *types.Basic, *types.Signature:
		return false
	case *types.Struct, *types.Array:
		if !h.othersValue(from) {
			return false
		}
	case *types.Pointer:
		if h.realm && h.declares(u.Elem()) {
			return false
		}
	case *types.Slice:
		if b, ok := u.Elem().Underlying().(*types.Basic); ok && (b.Kind() == types.Uint8 || b.Kind() == types.Int32) && isString(to) {
			return false
		}
	}
	if n, ok := types.Unalias(to).(*types.Named); h.realm && h.declares(from) && (!ok || n.Obj().Pkg() == h.pkg) {
		return false // another realm cannot make a value of this type
	}
	switch x := e.(type) {
	case *ast.CompositeLit:
		return false
	case *ast.UnaryExpr:
		_, lit := ast.Unparen(x.X).(*ast.CompositeLit)
		return !lit || x.Op != token.AND
	case *ast.Ident:
		v, _ := h.info.Uses[x].(*types.Var)
		return v == nil || !h.made[v] && !h.fresh[v]
	case *ast.CallExpr:
		if b := callsBuiltin(h.info, x); b == "make" || b == "new" {
			return false
		}
		if h.info.Types[x.Fun].IsType() && len(x.Args) == 1 {
			return h.mayNotConvert(x.Args[0], to)
		}
	default:
		unlisted(x, 0) // true: the VM may stop it
	}
	return true
}

func notName(e ast.Expr) bool { _, ok := ast.Unparen(e).(*ast.Ident); return !ok }

// jumps: body has a goto, so its lines run in another order than written.
func jumps(body *ast.BlockStmt) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		b, ok := n.(*ast.BranchStmt)
		found = found || ok && b.Tok == token.GOTO
		return true
	})
	return found
}

// mayNotCompare: a == b panics when both hold, say, a slice in an interface.
func (h *halves) mayNotCompare(a, b ast.Expr) bool {
	x, y := h.info.Types[a], h.info.Types[b]
	return !x.IsNil() && !y.IsNil() && x.Type != nil && y.Type != nil && holdsAny(x.Type) && holdsAny(y.Type)
}

// holdsAny: a value of type t is an interface, or has one inside it.
func holdsAny(t types.Type) bool { return valueHas(t, types.IsInterface) }

// valueHas: a value of type t is what want looks for, or has one inside it.
func valueHas(t types.Type, want func(types.Type) bool) bool {
	if want(t) {
		return true
	}
	switch u := t.Underlying().(type) {
	case *types.Array:
		return valueHas(u.Elem(), want)
	case *types.Struct:
		for i := range u.NumFields() {
			if valueHas(u.Field(i).Type(), want) {
				return true
			}
		}
	}
	return false
}

func (h *halves) call(x *ast.CallExpr, each func(...ast.Node), wrote map[spot]bool, panics func(ast.Node, halfDone, libFunc)) {
	each(x.Fun)
	for _, a := range x.Args {
		each(a)
	}
	if h.info.Types[x.Fun].IsType() {
		if len(x.Args) == 1 && h.mayNotConvert(x.Args[0], h.info.TypeOf(x.Fun)) {
			panics(x, halfDone{}, libFunc{})
		}
		return
	}
	reach := func(e ast.Expr) {
		maps.Copy(wrote, h.behind(e, h.info.TypeOf(e), nil))
	}
	switch b := callsBuiltin(h.info, x); b {
	case "":
	case "append":
		if !h.appendsToOwn(x) {
			if !h.ours(&ast.StarExpr{X: x.Args[0]}) {
				panics(x, halfDone{}, libFunc{})
			}
			reach(x.Args[0]) // room after its end may be another slice's items
		}
		return
	case "delete", "copy":
		if m, ok := typeUnder(h.info.TypeOf(x.Args[0])).(*types.Map); ok && holdsAny(m.Key()) {
			panics(x, halfDone{}, libFunc{})
		}
		if !h.ours(&ast.StarExpr{X: x.Args[0]}) {
			panics(x, halfDone{}, libFunc{})
		}
		reach(x.Args[0])
		return
	case "print", "println":
		for _, a := range x.Args {
			if typeMayDispatchPrint(h.info.TypeOf(a)) {
				panics(x, halfDone{}, libFunc{})
			}
			for _, c := range printCalls(h.info, a, h.info.TypeOf(a)) {
				h.call(c.(*ast.CallExpr), func(...ast.Node) {}, wrote, func(_ ast.Node, more halfDone, lib libFunc) { panics(x, more, lib) })
			}
		}
		return
	case "panic", "make", "revive":
		panics(x, halfDone{}, libFunc{})
		return
	case "len", "cap", "new", "recover", "min", "max":
		return
	case "cross": // a stale realm ends the whole run: no recover stops that
		return
	default:
		panics(x, halfDone{}, libFunc{})
		return
	}
	ran := func(units []*unit) {
		for _, u := range units {
			panics(x, u.half, libFunc{})
			maps.Copy(wrote, u.wrote)
		}
	}
	fn := staticCallee(h.info, x)
	if fn != nil && fn.Pkg() == h.pkg {
		for i, a := range x.Args {
			if ps := fn.Signature().Params(); i < ps.Len() && h.bound[ps.At(i).Name()] {
				if id, ok := ast.Unparen(a).(*ast.Ident); !ok || !fromOutside(h.varOf(id)) {
					ran(h.given(a))
				}
			}
		}
		panics(x, h.half[fn], libFunc{})
		maps.Copy(wrote, h.wrote[fn])
		return
	}
	if fn != nil {
		panics(x, halfDone{}, libFunc{fn.Pkg().Path(), fn.FullName(), fn})
	} else if own := h.implementations(x); own != nil {
		for _, m := range own {
			panics(x, h.half[m], libFunc{})
			maps.Copy(wrote, h.wrote[m])
		}
	} else if h.isBound(x) {
		panics(x, halfDone{}, libFunc{})
		if id, ok := ast.Unparen(x.Fun).(*ast.Ident); !ok || !fromOutside(h.varOf(id)) {
			ran(h.values(h.info.TypeOf(x.Fun))) // what a parameter does is its caller's
		}
	} else if !h.checkedBefore(x) {
		panics(x, halfDone{}, libFunc{})
	}
	var lib map[string]bool // nil: anything
	if fn != nil {
		if lib = h.s.mayWrite(fn.FullName()); len(lib) == 0 {
			return
		}
	}
	wrote[spot{call: x}] = true
	for _, a := range x.Args {
		maps.Copy(wrote, h.behind(a, h.info.TypeOf(a), lib))
	}
	if sel, ok := ast.Unparen(x.Fun).(*ast.SelectorExpr); ok && h.info.Selections[sel] != nil {
		t := h.info.TypeOf(sel.X)
		if fn != nil {
			if p, ok := fn.Signature().Recv().Type().(*types.Pointer); ok {
				t = p
			}
		}
		maps.Copy(wrote, h.behind(sel.X, t, lib))
	}
}

// lent lists the calls of f that hand a function to code with no body here, or
// call one kept in a package variable.
func (h *halves) lent(f *ast.File) (out []lentCode) {
	ast.Inspect(f, func(n ast.Node) bool {
		x, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		line := h.fset.Position(x.Pos()).Line
		if fn := staticCallee(h.info, x); fn != nil {
			for i, a := range x.Args {
				for _, u := range h.given(a) {
					out = append(out, lentCode{line: line, fn: fn.FullName(), arg: i, code: u.writes(line)})
				}
			}
		} else if id, ok := ast.Unparen(x.Fun).(*ast.Ident); ok {
			if v, ok := h.info.Uses[id].(*types.Var); ok && packageVar(v) {
				for _, u := range h.values(v.Type()) {
					out = append(out, lentCode{line: line, slot: v.Name(), code: u.writes(line)})
				}
			}
		}
		return true
	})
	return out
}

func (u *unit) writes(line int) halfDone {
	return halfDone{who: u.who, line: line, wrote: u.wrote, names: u.half.names}
}

func (h *halves) varOf(id *ast.Ident) *types.Var {
	v, _ := h.info.Uses[id].(*types.Var)
	return v
}

// given is the functions of the package that the argument a may be.
func (h *halves) given(a ast.Expr) []*unit {
	if valueKey(h.info.TypeOf(a)) == "" {
		return nil
	}
	fn := namedFunc(h.info, a)
	for _, u := range h.units {
		if l, ok := ast.Unparen(a).(*ast.FuncLit); ok && l.Body == u.body || fn != nil && u.fn == fn {
			return []*unit{u}
		}
	}
	return h.values(h.info.TypeOf(a))
}

// implementations is what x may run when it calls a hidden method through an
// interface: this package's methods of that name, for others have none.
func (h *halves) implementations(x *ast.CallExpr) (out []*types.Func) {
	f := namedFunc(h.info, x.Fun)
	if f == nil || f.Exported() || !openMethod(f) {
		return nil
	}
	for m := range h.wrote {
		if m.Id() == f.Id() && m.Signature().Recv() != nil {
			out = append(out, m)
		}
	}
	slices.SortFunc(out, func(a, b *types.Func) int { return int(a.Pos() - b.Pos()) })
	return out
}

// boundNames is every name the promises in texts bind to a contract, as in
// `requires f is C`; "" when they mark a field or variable as a slot.
func boundNames(texts []string) map[string]bool {
	out := map[string]bool{}
	for _, text := range texts {
		var says []string
		for _, line := range strings.Split(text, "\n") {
			if m := reNote.FindStringSubmatch(line); m != nil {
				says = append(says, m[1])
				if strings.HasPrefix(m[1], "slot") {
					out[""] = true
				}
			}
		}
		for _, m := range reBound.FindAllStringSubmatch(strings.Join(says, " "), -1) {
			out[m[1]] = true
		}
	}
	return out
}

var (
	reNote  = regexp.MustCompile(`//\s*@\s*(.*)`)
	reBound = regexp.MustCompile(`(\w+)\s+is\s`)
)

// isBound: x may run a function that owes a contract and not the rules, so
// nothing is asserted in front of x and the function may leave them broken.
func (h *halves) isBound(x *ast.CallExpr) bool {
	if namedFunc(h.info, x.Fun) != nil {
		return false
	}
	switch f := ast.Unparen(x.Fun).(type) {
	case *ast.Ident:
		v, ok := h.info.Uses[f].(*types.Var)
		return ok && !h.lits[v] && (h.bound[f.Name] || h.bound[""] && packageVar(v))
	case *ast.SelectorExpr:
		return h.bound[""]
	default:
		unlisted(f, 0) // it may be any function that is bound
	}
	return len(h.bound) > 0
}

// appendsToOwn: x is `v = append(v, ...)` in its reading of v, or v is nil or
// new here, so no other slice sees what x writes.
func (h *halves) appendsToOwn(x *ast.CallExpr) bool {
	id, ok := ast.Unparen(x.Args[0]).(*ast.Ident)
	if !ok {
		return h.info.Types[x.Args[0]].IsNil()
	}
	v, ok := h.info.Uses[id].(*types.Var)
	return !ok || h.grown[v]
}

// checkedBefore: x runs a function handed in or an open interface's method, so
// the rules are asserted in front of it already: the code it runs may re-enter.
func (h *halves) checkedBefore(x *ast.CallExpr) bool {
	if f := namedFunc(h.info, x.Fun); f != nil {
		return openMethod(f)
	}
	switch f := ast.Unparen(x.Fun).(type) {
	case *ast.Ident:
		v, ok := h.info.Uses[f].(*types.Var)
		return ok && !h.lits[v]
	case *ast.SelectorExpr:
		return true
	default:
		unlisted(f, 0) // false: the call counts as one that may panic
	}
	return false
}

// places is what an assignment to l changes besides a local variable.
func places(info *types.Info, l ast.Expr) map[spot]bool {
	v, far := writeRoot(info, l)
	if !far {
		return nil
	}
	if v != nil && packageVar(v) {
		_, name := ast.Unparen(l).(*ast.Ident)
		return map[spot]bool{{v: v, in: !name}: true}
	}
	out := map[spot]bool{}
	at := func(e ast.Expr) {
		if t := info.TypeOf(e); t != nil {
			if p, ok := t.Underlying().(*types.Pointer); ok {
				t = p.Elem()
			}
			for _, k := range spotTypes(t) {
				out[spot{typ: k, param: fromOutside(v), at: e}] = true
			}
		}
	}
	for { // p.a.b = x changes an A and the P around it
		switch x := ast.Unparen(l).(type) {
		case *ast.SelectorExpr:
			at(x.X)
			l = x.X
		case *ast.IndexExpr:
			at(x.X)
			l = x.X
		case *ast.SliceExpr:
			at(x.X)
			l = x.X
		case *ast.UnaryExpr:
			l = x.X
		case *ast.StarExpr:
			at(x.X)
			return out
		default:
			return out
		}
	}
}

// behind is what a callee given e as a t may change, if it writes only the
// types lib. A library knows no type of this package, so an interface leads
// nowhere: its methods are code of others.
func (h *halves) behind(e ast.Expr, t types.Type, lib map[string]bool) map[spot]bool {
	if t == nil || isRealmType(t) || !changeable(t) {
		return nil
	}
	v, _ := writeRoot(h.info, e)
	if h.fresh[v] && lib != nil {
		return nil
	}
	out := map[spot]bool{}
	eachLed(t, func(k string, at ledAs, u types.Type) {
		hit := at == ledWhole && (lib == nil || has(lib, k)) || at == ledPart && has(lib, throughKey+k)
		if a, ok := u.(*types.Array); ok && at != ledCopy { // x[:] leads to its elements
			hit = hit || has(lib, throughKey+spotType(types.NewSlice(a.Elem())))
		}
		if hit {
			out[spot{typ: k, param: fromOutside(v), at: e}] = true
		}
	})
	if len(out) > 0 && v != nil && packageVar(v) {
		return map[spot]bool{{v: v, in: true}: true}
	}
	return out
}

// throughKey marks, in swallows.writes, a type that a pointer or slice written
// through leads to: a pointer to a part of a value changes that value too.
const throughKey = "through "

// throughTypes is what the last pointer, slice or map on the way to the place l
// leads to: a P for p.a.b = x, a []T for s[i].a = x.
func throughTypes(info *types.Info, l ast.Expr) []string {
	for {
		var x ast.Expr
		switch e := ast.Unparen(l).(type) {
		case *ast.SelectorExpr:
			x = e.X
		case *ast.IndexExpr:
			x = e.X
		case *ast.StarExpr:
			x = e.X
		default:
			return nil
		}
		t := info.TypeOf(x)
		if t == nil {
			return nil
		}
		switch u := t.Underlying().(type) {
		case *types.Pointer:
			return spotTypes(u.Elem())
		case *types.Slice, *types.Map:
			return spotTypes(t)
		}
		l = x
	}
}

func fromOutside(v *types.Var) bool {
	return v != nil && (v.Kind() == types.ParamVar || v.Kind() == types.RecvVar)
}

// anyType is in leadsTo for a type that holds an interface.
const anyType = "any type"

func spotType(t types.Type) string { return types.TypeString(types.Unalias(t), nil) }

// spotTypes is t and, for a named slice, map or struct, the type under it: a
// conversion shares what is behind both, as sort.IntSlice(x) does.
func spotTypes(t types.Type) []string {
	out := []string{spotType(t)}
	switch u := t.Underlying().(type) {
	case *types.Slice, *types.Map, *types.Struct:
		if k := spotType(u); k != out[0] {
			out = append(out, k)
		}
	}
	return out
}

// leadsTo is every type a value of type t is made of or points to; true where
// a write can be to such a value as a whole, and not to a part of another.
func leadsTo(t types.Type) map[string]bool {
	out := map[string]bool{}
	eachLed(t, func(k string, at ledAs, _ types.Type) { out[k] = out[k] || at == ledWhole })
	return out
}

// eachLed calls on for each type leadsTo lists, maybe more than once, with how
// a value of it lies there and the type under it.
func eachLed(t types.Type, on func(k string, at ledAs, under types.Type)) {
	seen := map[string]ledAs{}
	var walk func(types.Type, ledAs)
	walk = func(t types.Type, at ledAs) {
		if seen[spotType(t)] >= at {
			return
		}
		u := t.Underlying()
		in := at // how its parts lie
		switch u.(type) {
		case *types.Slice, *types.Map:
			at, in = ledWhole, ledPart
		case *types.Pointer:
			in = ledWhole
		default:
			in = min(at, ledPart)
		}
		for _, k := range spotTypes(t) {
			seen[k] = max(seen[k], at)
			on(k, at, u)
		}
		switch u := u.(type) {
		case *types.Pointer:
			walk(u.Elem(), in)
		case *types.Slice:
			walk(u.Elem(), in)
		case *types.Array:
			walk(u.Elem(), in)
		case *types.Map:
			walk(u.Key(), in)
			walk(u.Elem(), in)
		case *types.Struct:
			for i := range u.NumFields() {
				walk(u.Field(i).Type(), in)
			}
		case *types.Interface, *types.Signature:
			on(anyType, in, u)
		}
	}
	walk(t, ledCopy)
}

// ledAs is how a value lies in what a t leads to: in the t itself, which the
// one it is handed to has a copy of; in memory behind a pointer, slice or map;
// or as all a pointer leads to, or a slice's or map's own elements.
type ledAs int

const (
	ledCopy ledAs = iota + 1
	ledPart
	ledWhole
)

// changeable: a callee given a t can change what it leads to.
func changeable(t types.Type) bool {
	switch u := t.Underlying().(type) {
	case *types.Pointer, *types.Slice, *types.Map:
		return true
	case *types.Struct:
		for i := range u.NumFields() {
			if changeable(u.Field(i).Type()) {
				return true
			}
		}
	case *types.Array:
		return changeable(u.Elem())
	}
	return false
}

// refuseSwallowed refuses the places of fd where others may stop a panic.
func (t *translator) refuseSwallowed(fd *gnolang.FuncDecl, tis []*typeIndex) {
	for i, ti := range tis {
		if ti == nil || ti.swallowed == nil {
			continue
		}
		for _, at := range ti.swallowed.always {
			if d := declAtLine(t.pkgFiles[i], at.line); d == fd || d == nil {
				t.errs = append(t.errs, fmt.Sprintf("%d: %s", at.line, at.msg))
			}
		}
		for _, at := range ti.swallowed.lent {
			if declAtLine(t.pkgFiles[i], at.line) != fd {
				continue
			}
			to := at.slot
			if t.slotGlobals[to] == "" {
				if to = at.fn; !t.boundArg[at.fn][at.arg] {
					continue
				}
			}
			if h, rule := t.halfDoneRule([]halfDone{at.code}); rule != "" {
				t.errs = append(t.errs, fmt.Sprintf("%d: running %s through %s is unsupported: it writes what `%s` reads, and the contract it runs under does not say the rule holds after it", at.line, h.who, strings.ReplaceAll(to, gnoBuiltinsPkg+".", ""), rule))
			}
		}
		for _, at := range ti.swallowed.foreign {
			if declAtLine(t.pkgFiles[i], at.line) != fd {
				continue
			}
			if h, rule := t.halfDoneRule(ti.swallowed.half); rule != "" {
				t.errs = append(t.errs, fmt.Sprintf("%d: a call of %s is unsupported: it may run %s, stop its panic at line %d and go on, though `%s` does not hold there", at.line, at.msg, h.who, h.line, rule))
			}
		}
	}
}

// noteHalfway prints that a function others can take as a value does not panic
// halfway: another realm may convert it to a library's function type, whose
// method runs in this realm and may recover.
func (t *translator) noteHalfway(tis []*typeIndex) {
	defer func(ti *typeIndex) { t.ti = ti }(t.ti)
	at := slices.IndexFunc(tis, func(ti *typeIndex) bool { return ti != nil && ti.swallowed != nil })
	if at < 0 {
		return
	}
	t.ti = tis[at]
	for _, h := range t.ti.swallowed.half { // the whole package's
		if !t.reachable(h) {
			continue
		}
		if _, rule := t.halfDoneRule([]halfDone{h}); rule != "" {
			t.notePremise(fmt.Sprintf("panics: %s does not panic after it writes what `%s` reads, or nobody recovers and uses the package again (`// @ nopanic` proves it)", h.who, rule))
		}
	}
}

// reachable: others may get h as a value, and nothing proves that it never panics.
func (t *translator) reachable(h halfDone) bool {
	if h.fn != nil {
		recv := ""
		if r := h.fn.Signature().Recv(); r != nil {
			recv = t.typeNameOf(deref(r.Type()))
		}
		name := methodName(recv, h.fn.Name())
		return (t.pt == nil || t.pt.outside[name]) && !(t.nopanic[name] && t.nopanicCond[name] == "")
	}
	if t.pt == nil {
		return true
	}
	at := t.ti.goFset.Position(h.lit)
	site := fmt.Sprintf("%s:%d:%d", strings.ReplaceAll(filepath.Base(at.Filename), ".", "_"), at.Line, at.Column)
	known := false
	for o := range t.pt.lits {
		if _, rest, ok := strings.Cut(o, site); ok && (rest == "" || rest[0] < '0' || rest[0] > '9') {
			if known = true; t.pt.exposed[o][0] != "" {
				return true
			}
		}
	}
	return !known
}

func has(set map[string]bool, k string) bool { _, ok := set[k]; return ok }

// ruleReads is what the rules of the package read: package variables, or for
// a rule about a type the type itself.
type ruleReads struct {
	rule  string
	names map[string]bool        // the variables
	leads map[string]bool        // leadsTo of the variables, or of the type; nil: only the variables count
	typ   string                 // the type, "" for a rule about variables
	objs  func() map[string]bool // the objects it reads, see objectsRead
}

// halfDoneRule is a function that may panic after it wrote what a rule of the
// package reads, and that rule.
func (t *translator) halfDoneRule(half []halfDone) (halfDone, string) {
	if t.ti == nil || t.ti.pkg == nil {
		return halfDone{}, ""
	}
	scope := t.ti.pkg.Scope()
	if t.rulesRead == nil {
		t.rulesRead = []ruleReads{}
		vars := func(rule, expr string) {
			r := ruleReads{rule: rule, names: t.ruleMentionedGlobals(expr), leads: map[string]bool{},
				objs: sync.OnceValue(func() map[string]bool { return t.objectsRead(expr, nil) })}
			for n := range r.names {
				if o := scope.Lookup(n); o != nil {
					maps.Copy(r.leads, leadsTo(o.Type()))
				}
			}
			t.rulesRead = append(t.rulesRead, r)
		}
		for _, inv := range t.invariants {
			vars("invariant "+strings.TrimSpace(inv), inv)
			if t.onlyTickets(inv) {
				t.rulesRead[len(t.rulesRead)-1].leads = nil
			}
		}
		for _, r := range t.entryRules {
			vars("rule "+r.expr, r.expr)
		}
		for _, inv := range t.tinv.invs {
			if o := scope.Lookup(inv.typ); o != nil {
				t.rulesRead = append(t.rulesRead, ruleReads{rule: "invariant " + inv.typ + "(" + inv.binder + "): " + inv.clause, leads: leadsTo(o.Type()), typ: spotType(o.Type()),
					objs: sync.OnceValue(func() map[string]bool { return t.objectsReadOf(inv) })})
			}
		}
	}
	may := map[string]map[string]bool{} // function -> what it calls after a write
	for _, r := range t.rulesRead {
		for _, h := range half {
			for p := range h.wrote {
				if t.breaksRule(r, h, p) {
					return h, r.rule
				}
			}
			for lib, w := range h.into {
				// The rule is owed at such a call, but not at one the model reads as a pure function.
				if _, checked := t.escInto[lib.pkg]; checked && !t.pure[t.viperForeignName(lib.fn)] {
					continue
				}
				for p := range w {
					if !t.breaksRule(r, h, p) {
						continue
					}
					if may[h.who] == nil {
						may[h.who] = map[string]bool{}
					}
					may[h.who][lib.name] = true
					break
				}
			}
		}
	}
	for _, who := range sortedKeys(may) {
		t.notePremise(fmt.Sprintf("panics: no call of %s in %s panics after a write there, or nobody recovers and goes on with what the package's rules read", strings.ReplaceAll(strings.Join(sortedKeys(may[who]), ", "), gnoBuiltinsPkg+".", ""), who))
	}
	return halfDone{}, ""
}

// onlyTickets: inv claims fields and bundles of the shipped library and nothing
// about what is in them (v != nil speaks of the variable v), so only a write to
// its variables breaks it. A longer
// path says of each pointer on the way that it is not nil, and whose it is.
func (t *translator) onlyTickets(inv string) bool {
	e, err := goTree(inv)
	return err == nil && t.isTicket(e)
}

func (t *translator) isTicket(e ast.Expr) bool {
	ident := func(e ast.Expr) bool { _, ok := e.(*ast.Ident); return ok }
	switch x := ast.Unparen(e).(type) {
	case *ast.BinaryExpr:
		if x.Op == token.LAND {
			return t.isTicket(x.X) && t.isTicket(x.Y)
		}
		if x.Op == token.NEQ && ident(x.X) && types.ExprString(x.Y) == "nil" {
			return true
		}
		size, cut := strings.CutPrefix(types.ExprString(x), "len(")
		v, room, _ := strings.Cut(size, ") <= cap(")
		return cut && token.IsIdentifier(v) && room == v+")" // true of every slice
	case *ast.CallExpr:
		kind, ok := x.Fun.(*ast.Ident)
		if !ok || len(x.Args) != 1 || kind.Name != "acc" && kind.Name != "owns" && kind.Name != "accAll" {
			return false
		}
		switch of := x.Args[0].(type) {
		case *ast.Ident:
			return true
		case *ast.CallExpr:
			return kind.Name != "accAll" && len(of.Args) == 1 && ident(of.Args[0]) && t.shippedPreds[types.ExprString(of.Fun)]
		case *ast.SelectorExpr:
			return kind.Name != "accAll" && ident(of.X) && t.ownField(of.X.(*ast.Ident).Name, of.Sel.Name)
		default:
			unlisted(of, 0) // false: the rule counts as one about what is inside
		}
	default:
		unlisted(x, 0) // false: the rule counts as one about what is inside
	}
	return false
}

// ownField: package variable v has the field name itself, not by embedding, and
// it is no map: a map's ticket also says that it is not nil.
func (t *translator) ownField(v, name string) bool {
	o := t.ti.pkg.Scope().Lookup(v)
	if o == nil {
		return false
	}
	f, index, _ := types.LookupFieldOrMethod(o.Type(), true, t.ti.pkg, name)
	if len(index) != 1 {
		return false
	}
	_, isMap := f.Type().Underlying().(*types.Map)
	return !isMap
}

// breaksRule: h leaves p changed, which may break the rule. A value behind a
// pointer is one the rule reads only if h can get at a variable of the rule, by
// its name or another's, was handed an object of this package, or has one from
// elsewhere. What a parameter of a rule's own type leads to is the "panics:"
// assumption's.
func (t *translator) breaksRule(r ruleReads, h halfDone, p spot) bool {
	if p.call != nil {
		return r.leads != nil && t.callMayWrite(p.call, r)
	}
	if r.typ != "" {
		if p.v != nil {
			to := leadsTo(p.v.Type())
			return has(to, r.typ) || has(to, anyType)
		}
		return !p.param && has(r.leads, p.typ)
	}
	if p.v != nil {
		if r.names[p.v.Name()] {
			return !(p.in && r.leads == nil)
		}
		return p.in && r.leads != nil && t.shareObjects(p.v.Name(), r.names)
	}
	if !has(r.leads, p.typ) && !has(r.leads, anyType) {
		return false
	}
	if p.param && strings.HasPrefix(p.typ, t.ti.pkg.Path()+".") {
		return true
	}
	for n := range h.names {
		if r.names[n] || t.shareObjects(n, r.names) {
			return true
		}
	}
	return t.mayLeadTo(p.at, r)
}

// mayLeadTo: what e is may be an object r reads, as the points-to flow tells it.
func (t *translator) mayLeadTo(e ast.Expr, r ruleReads) bool {
	if e == nil || t.pt == nil {
		return false
	}
	g, ti := t.gnoExpr(ast.Unparen(e))
	if g == nil {
		return false
	}
	defer func(ti *typeIndex) { t.ti = ti }(t.ti)
	t.ti = ti
	rule := r.objs()
	out := func(o string) bool { _, ok := t.pt.exposed[o]; return ok }
	for _, o := range t.pt.leadTo(t.launderObjects(g)) {
		if rule[o] || isExt(o) && slices.ContainsFunc(sortedKeys(rule), out) { // outside code may hand back what it got
			return true
		}
	}
	return false
}

// callMayWrite: what x runs may write an object r reads, as the points-to flow
// tells it (libMayWrite). A call of a file not translated here is judged by the
// types it hands over alone.
func (t *translator) callMayWrite(x *ast.CallExpr, r ruleReads) bool {
	if t.pt == nil {
		return false
	}
	g, ti := t.gnoExpr(x)
	c, ok := g.(*gnolang.CallExpr)
	if !ok {
		return false
	}
	defer func(ti *typeIndex) { t.ti = ti }(t.ti)
	t.ti = ti
	return t.libMayWrite(c, r.objs())
}

// gnoExpr is the same expression in the tree the translator walks, and the
// types of its file; nil for one in a file not translated here.
func (t *translator) gnoExpr(x ast.Expr) (gnolang.Expr, *typeIndex) {
	if t.exprAt == nil {
		t.exprAt = map[string]placedExpr{}
		for i, f := range t.pkgFiles {
			if ti := t.pkgTIs[i]; ti != nil {
				gnolang.Transcribe(f, func(_ []gnolang.Node, _ gnolang.TransField, _ int, n gnolang.Node, s gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
					if e, ok := n.(gnolang.Expr); ok && s == gnolang.TRANS_ENTER {
						sp := e.GetSpan()
						k := fmt.Sprint(ti.self, sp.Pos.Line, sp.Pos.Column, sp.End.Line, sp.End.Column)
						if _, outer := t.exprAt[k]; !outer {
							t.exprAt[k] = placedExpr{e, ti}
						}
					}
					return n, gnolang.TRANS_CONTINUE
				})
			}
		}
	}
	from, to := t.ti.goFset.Position(x.Pos()), t.ti.goFset.Position(x.End())
	e := t.exprAt[fmt.Sprint(filepath.Base(from.Filename), from.Line, from.Column, to.Line, to.Column)]
	return e.expr, e.ti
}

// placedExpr is an expression and the types of the file it is in.
type placedExpr struct {
	expr gnolang.Expr
	ti   *typeIndex
}

// shareObjects: package variable name may lead to an object one of others does.
func (t *translator) shareObjects(name string, others map[string]bool) bool {
	if t.pt == nil {
		return true
	}
	theirs := map[string]bool{}
	for n := range others {
		for _, o := range t.pt.leadTo(t.pt.objectsAt(n)) {
			theirs[o] = true
		}
	}
	return slices.ContainsFunc(t.pt.leadTo(t.pt.objectsAt(name)), func(o string) bool { return theirs[o] })
}
