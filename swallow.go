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
	// pointer, slice or map.
	writes map[string]map[string]bool
	tested []types.Type // interfaces some package asserts a value to be
	// handedOut is, by package path, the types it hands around (keeps.go).
	handedOut map[string]map[string]bool
	std       map[string]bool // paths the importer took from the standard library
}

func newSwallows() *swallows {
	return &swallows{direct: map[string]bool{}, deep: map[string]bool{}, writes: map[string]map[string]bool{}, handedOut: map[string]map[string]bool{}, std: map[string]bool{}}
}

// note adds the functions of one package. Its imports are already there.
func (s *swallows) note(gofs []*ast.File, info *types.Info, pkg *types.Package) {
	if pkg != nil {
		s.handedOut[pkg.Path()] = handedOut(gofs, info, pkg)
	}
	calls := map[string][]string{}
	for _, f := range gofs {
		s.tested = append(s.tested, testedIfaces(f, info)...)
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Body == nil {
				continue
			}
			fn, ok := info.Defs[fd.Name].(*types.Func)
			if !ok {
				continue
			}
			name, lits := fn.FullName(), 0
			wrote := map[string]bool{}
			s.writes[name] = wrote
			write := func(l ast.Expr) {
				for p := range places(info, l) {
					if p.v != nil {
						maps.Copy(wrote, leadsTo(p.v.Type()))
					}
					wrote[p.typ] = true
				}
			}
			var walk func(ast.Node) bool
			walk = func(n ast.Node) bool {
				switch x := n.(type) {
				case *ast.FuncLit:
					lits++
					ast.Inspect(x.Body, walk)
					lits--
					return false
				case *ast.AssignStmt:
					for _, l := range x.Lhs {
						write(l)
					}
				case *ast.IncDecStmt:
					write(x.X)
				case *ast.CallExpr:
					switch callsBuiltin(info, x) {
					case "recover", "revive":
						s.deep[name] = s.deep[name] || lits == 0 || runsCode(fd.Body, info)
						s.direct[name] = s.direct[name] || lits == 0
					case "delete", "copy", "append":
						if t := info.TypeOf(x.Args[0]); t != nil {
							wrote[spotType(t)] = true
						}
					}
					if to := staticCallee(info, x); to != nil {
						calls[name] = append(calls[name], to.FullName())
					}
				}
				return true
			}
			ast.Inspect(fd.Body, walk)
		}
	}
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
}

// libFunc is a library function: its package's path and its FullName.
type libFunc struct{ pkg, name string }

func (h halfDone) size() int {
	n := len(h.wrote)
	for _, w := range h.into {
		n += len(w) + 1
	}
	return n
}

// spot is what a write may have changed: a package variable, or a value of
// type typ behind a pointer, slice or map; param when that came in as a
// parameter or the receiver.
type spot struct {
	v     *types.Var
	typ   string
	param bool
	in    bool // something in v or behind it, not v as a whole
}

// findSwallowed fills swallowed for file self; half is of the whole package.
func findSwallowed(gofs []*ast.File, fset *token.FileSet, info *types.Info, pkg *types.Package, self string, s *swallows, heldRuns map[string]bool) *swallowed {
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
	h := &halves{info: info, fset: fset, pkg: pkg, s: s, wrote: map[*types.Func]map[spot]bool{}, half: map[*types.Func]halfDone{}, lits: map[*types.Var]bool{}, fresh: freshLocals(gofs, info, pkg)}
	out.half = h.find(gofs)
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
		to := tv.Type
		if p, ok := to.Underlying().(*types.Pointer); ok {
			to = p.Elem()
		}
		return holdsAny(to) || holdsCode(to, map[types.Type]bool{})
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
		}
		return true
	})
	maps.DeleteFunc(lit, func(v *types.Var, _ bool) bool { return other[v] || packageVar(v) })
	return lit
}

// ownLit: e is a function literal, or a local variable that only holds them.
func ownLit(info *types.Info, e ast.Expr, lits map[*types.Var]bool) bool {
	switch x := ast.Unparen(e).(type) {
	case *ast.FuncLit:
		return true
	case *ast.Ident:
		v, ok := info.Uses[x].(*types.Var)
		return ok && lits[v]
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
	return !plainStd(tv.Type, std) && tv.Type != nil && !tv.IsNil() && tv.Value == nil && !isRealmType(tv.Type) && (runnable(tv.Type) || holdsCode(tv.Type, map[types.Type]bool{}))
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
		if !ownLit(info, x.Fun, lits) && slices.ContainsFunc(x.Args, func(a ast.Expr) bool { return carriesCode(info, a, s.std) }) {
			return "the function value " + name + ", which is given code"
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
		if _, isFunc := info.TypeOf(a).(*types.Signature); isFunc && !ownLit(info, a, lits) {
			if f := namedFunc(info, a); f == nil || f.Pkg() != pkg || openMethod(f) {
				return name + ", which is given a function of others"
			}
		}
	}
	return ""
}

// halves finds the functions that may panic between two writes.
type halves struct {
	info  *types.Info
	fset  *token.FileSet
	pkg   *types.Package
	s     *swallows
	wrote map[*types.Func]map[spot]bool
	half  map[*types.Func]halfDone
	fresh map[*types.Var]bool // see freshLocals
	lits  map[*types.Var]bool // locals that only hold literals: their calls are ours
}

func (h *halves) find(gofs []*ast.File) []halfDone {
	type unit struct {
		fn      *types.Func
		in      *types.Func // the function around a literal
		who     string
		body    *ast.BlockStmt
		exposed bool
	}
	var units []unit
	values := map[types.Object]bool{} // functions used as a value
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
				}
			case *ast.Ident:
				if fn, ok := h.info.Uses[x].(*types.Func); ok && !called[x] {
					values[fn] = true
				}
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
				units = append(units, unit{fn, fn, fn.Name(), fd.Body, !crossing(fn.Signature()) && (fn.Exported() || values[fn])})
			}
			ast.Inspect(d, func(n ast.Node) bool {
				if l, ok := n.(*ast.FuncLit); ok {
					units = append(units, unit{nil, outer, who, l.Body, !crossing(h.info.TypeOf(l))})
				}
				return true
			})
		}
	}
	names := h.namedVars(gofs)
	var out []halfDone
	for changed := true; changed; {
		changed, out = false, nil
		for _, u := range units {
			w, at := h.scan(u.body)
			at.who, at.names = u.who, names[u.in]
			if u.fn != nil && (len(w) != len(h.wrote[u.fn]) || at.size() != h.half[u.fn].size()) {
				h.wrote[u.fn], h.half[u.fn], changed = w, at, true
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
		if id, ok := ast.Unparen(e).(*ast.Ident); ok {
			v, _ := info.Uses[id].(*types.Var)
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
			}
			return true
		})
	}
	return out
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
				if id, ok := n.(*ast.Ident); ok {
					switch o := h.info.Uses[id].(type) {
					case *types.Var:
						if packageVar(o) && o.Pkg() == h.pkg {
							out[fn][o.Name()] = true
						}
					case *types.Func:
						to[fn] = append(to[fn], o)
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
	solid := map[types.Object]bool{} // pointers already followed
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
	walk = func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.ForStmt:
			if x.Init != nil {
				each(x.Init)
			}
			for range 2 {
				if x.Cond != nil {
					each(x.Cond)
				}
				each(x.Body)
				if x.Post != nil {
					each(x.Post)
				}
			}
			return false
		case *ast.RangeStmt:
			each(x.X)
			if isPointerType(h.info.TypeOf(x.X)) {
				stop(x)
			}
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
			return false
		case *ast.AssignStmt:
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
				if id, ok := ast.Unparen(l).(*ast.Ident); ok {
					delete(solid, h.info.ObjectOf(id))
				}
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
				outer := maps.Clone(solid)
				each(x.Y)
				solid = outer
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
			if isMapType(h.info.TypeOf(x)) && holdsAny(h.info.TypeOf(x).Underlying().(*types.Map).Key()) {
				stop(x)
			}
		case *ast.IndexExpr:
			if m, ok := typeUnder(h.info.TypeOf(x.X)).(*types.Map); !ok || holdsAny(m.Key()) {
				stop(x)
			}
		case *ast.BlockStmt, *ast.CaseClause:
			if n != body {
				outer := maps.Clone(solid)
				stmts := []ast.Stmt(nil)
				if b, ok := n.(*ast.BlockStmt); ok {
					stmts = b.List
				} else {
					c := n.(*ast.CaseClause)
					stmts = c.Body
					for _, e := range c.List {
						if each(e); tags[c] != nil && h.mayNotCompare(tags[c], e) {
							stop(e)
						}
					}
				}
				for _, s := range stmts {
					each(s)
				}
				solid = outer
				return false
			}
		case *ast.StarExpr:
			if id, ok := ast.Unparen(x.X).(*ast.Ident); !ok || !solid[h.info.Uses[id]] {
				panics(x, halfDone{}, libFunc{})
			}
		case *ast.SliceExpr, *ast.TypeAssertExpr:
			panics(n, halfDone{}, libFunc{})
		case *ast.SelectorExpr:
			if id, ok := ast.Unparen(x.X).(*ast.Ident); ok {
				if o := h.info.Uses[id]; throughPointer(h.info, x) && !solid[o] {
					panics(x, halfDone{}, libFunc{})
					solid[o] = true
				}
			} else if throughPointer(h.info, x) {
				panics(x, halfDone{}, libFunc{})
			}
		case *ast.CallExpr:
			h.call(x, each, wrote, panics)
			return false
		}
		return true
	}
	ast.Inspect(body, walk)
	if jumps(body) {
		ast.Inspect(body, walk)
	}
	for range 2 {
		each(later...) // they run last, in the other order
	}
	return wrote, half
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
func holdsAny(t types.Type) bool {
	switch u := t.Underlying().(type) {
	case *types.Interface:
		return true
	case *types.Array:
		return holdsAny(u.Elem())
	case *types.Struct:
		for i := range u.NumFields() {
			if holdsAny(u.Field(i).Type()) {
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
		return
	}
	reach := func(e ast.Expr) {
		maps.Copy(wrote, h.behind(e, h.info.TypeOf(e), nil))
	}
	switch b := callsBuiltin(h.info, x); b {
	case "":
	case "delete", "copy":
		if m, ok := typeUnder(h.info.TypeOf(x.Args[0])).(*types.Map); ok && holdsAny(m.Key()) {
			panics(x, halfDone{}, libFunc{})
		}
		reach(x.Args[0])
		return
	case "print", "println":
		if slices.ContainsFunc(x.Args, func(a ast.Expr) bool { return typeMayDispatchPrint(h.info.TypeOf(a)) }) {
			panics(x, halfDone{}, libFunc{})
		}
		return
	case "panic", "make", "revive":
		panics(x, halfDone{}, libFunc{})
		return
	default:
		return
	}
	fn := staticCallee(h.info, x)
	if fn != nil && fn.Pkg() == h.pkg {
		panics(x, h.half[fn], libFunc{})
		maps.Copy(wrote, h.wrote[fn])
		return
	}
	if fn != nil {
		panics(x, halfDone{}, libFunc{fn.Pkg().Path(), fn.FullName()})
	} else if own := h.implementations(x); own != nil {
		for _, m := range own {
			panics(x, h.half[m], libFunc{})
			maps.Copy(wrote, h.wrote[m])
		}
	} else if !h.checkedBefore(x) {
		panics(x, halfDone{}, libFunc{})
	}
	var lib map[string]bool // nil: anything
	if fn != nil {
		if lib = h.s.writes[fn.FullName()]; len(lib) == 0 {
			return
		}
	}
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
			out[spot{typ: spotType(t), param: fromOutside(v)}] = true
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
	for k, whole := range leadsTo(t) {
		if whole && (lib == nil || has(lib, k)) {
			if v != nil && packageVar(v) {
				return map[spot]bool{{v: v, in: true}: true}
			}
			out[spot{typ: k, param: fromOutside(v)}] = true
		}
	}
	return out
}

func fromOutside(v *types.Var) bool {
	return v != nil && (v.Kind() == types.ParamVar || v.Kind() == types.RecvVar)
}

// anyType is in leadsTo for a type that holds an interface.
const anyType = "any type"

func spotType(t types.Type) string { return types.TypeString(types.Unalias(t), nil) }

// leadsTo is every type a value of type t is made of or points to; true where
// a write can be to such a value as a whole, and not to a part of another.
func leadsTo(t types.Type) map[string]bool {
	out := map[string]bool{}
	var walk func(types.Type, bool)
	walk = func(t types.Type, whole bool) {
		k := spotType(t)
		if was, seen := out[k]; seen && (was || !whole) {
			return
		}
		out[k] = whole
		switch u := t.Underlying().(type) {
		case *types.Pointer:
			walk(u.Elem(), true)
		case *types.Slice:
			out[k] = true
			walk(u.Elem(), false)
		case *types.Array:
			walk(u.Elem(), false)
		case *types.Map:
			out[k] = true
			walk(u.Key(), false)
			walk(u.Elem(), false)
		case *types.Struct:
			for i := range u.NumFields() {
				walk(u.Field(i).Type(), false)
			}
		case *types.Interface, *types.Signature:
			out[anyType] = false
		}
	}
	walk(t, false)
	return out
}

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

func has(set map[string]bool, k string) bool { _, ok := set[k]; return ok }

// ruleReads is what the rules of the package read: package variables, or for
// a rule about a type the type itself.
type ruleReads struct {
	rule  string
	names map[string]bool // the variables
	leads map[string]bool // leadsTo of the variables, or of the type; nil: only the variables count
	typ   string          // the type, "" for a rule about variables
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
			r := ruleReads{rule: rule, names: t.ruleMentionedGlobals(expr), leads: map[string]bool{}}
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
				t.rulesRead = append(t.rulesRead, ruleReads{rule: "invariant " + inv.typ + "(" + inv.binder + "): " + inv.clause, leads: leadsTo(o.Type()), typ: spotType(o.Type())})
			}
		}
	}
	may := map[string]map[string]bool{} // function -> what it calls after a write
	for _, r := range t.rulesRead {
		for _, h := range half {
			for p := range h.wrote {
				if r.breaks(h, p, t.ti.pkg.Path()) {
					return h, r.rule
				}
			}
			for lib, w := range h.into {
				if _, checked := t.escInto[lib.pkg]; checked {
					continue
				}
				for p := range w {
					if !r.breaks(h, p, t.ti.pkg.Path()) {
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
// about what is in them, so only a write to its variables breaks it.
func (t *translator) onlyTickets(inv string) bool {
	return !slices.ContainsFunc(strings.Split(inv, "&&"), func(c string) bool {
		m := reTicket.FindStringSubmatch(strings.TrimSpace(c))
		return m == nil || m[1] != "" && !t.shippedPreds[m[1]]
	})
}

var reTicket = regexp.MustCompile(`^(?:acc|owns)\((?:(\w+)\([\w.]+\)|[\w.]+)\)$`)

// breaks: h leaves p changed, which may break the rule. A value behind a
// pointer is one the rule reads only if h can get at a variable of the rule,
// or was handed an object of this package. What a parameter of a rule's own
// type leads to is the "panics:" assumption's.
func (r ruleReads) breaks(h halfDone, p spot, own string) bool {
	if r.typ != "" {
		if p.v != nil {
			to := leadsTo(p.v.Type())
			return has(to, r.typ) || has(to, anyType)
		}
		return !p.param && has(r.leads, p.typ)
	}
	if p.v != nil {
		return r.names[p.v.Name()] && !(p.in && r.leads == nil)
	}
	if !has(r.leads, p.typ) && !has(r.leads, anyType) {
		return false
	}
	if p.param && strings.HasPrefix(p.typ, own+".") {
		return true
	}
	for n := range r.names {
		if h.names[n] {
			return true
		}
	}
	return false
}
