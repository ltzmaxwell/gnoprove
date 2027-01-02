package main

// nopanic: the `// @ nopanic` clause. A function that carries it must
// return whenever its requires hold: no reachable panic, and it terminates.
// This file holds the rules T287c models; the rest are refused, never cut.

import (
	"cmp"
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
)

// nopanicOn reports whether the body being translated is a nopanic one.
func (t *translator) nopanicOn() bool { return t.nopanic[t.inMethod] }

// nopanicWho names the function in a refusal, as Gno writes it.
func (t *translator) nopanicWho() string {
	if t.curFD != nil {
		return gnoDisplayName(t.curFD)
	}
	return t.inMethod
}

// nopanicRefuse names a construct the clause does not model yet.
func (t *translator) nopanicRefuse(span gnolang.Span, what string) {
	t.errorf(span, "nopanic: %s in %s is unsupported", what, t.nopanicWho())
}

// nopanicPkg reports whether any file of the package carries the clause:
// its raw-text and declaration rules are package-wide (H2, N2).
func (t *translator) nopanicPkg() bool {
	for _, f := range t.nopanicFiles {
		if f.on {
			return true
		}
	}
	return false
}

// nopanicAssert emits one row's assert. Under a lazy && or || the assert is
// conditional, the way typeAssert's is; it is never dropped.
func (t *translator) nopanicAssert(cond, what string, pre *[]string, indent string) {
	if pre == nil {
		return
	}
	// The entry snapshot of C joins the guards here only: guardConds also
	// guard real code, which C must not skip (T293 C3).
	guards := t.guardConds
	bare := cond
	if t.npc != "" {
		guards = append([]string{t.npc}, guards...)
	}
	if len(guards) > 0 {
		cond = "(" + strings.Join(guards, " && ") + ") ==> " + cond
	}
	line := fmt.Sprintf("%sassert %s // nopanic: %s", indent, cond, what)
	if slices.Contains(*pre, line) {
		return
	}
	*pre = append(*pre, line)
	// Outside C a zero divisor or negative shift still panics: the path ends
	// where the operation runs, as it does unclaimed.
	if t.npc != "" && (what == "division" || what == "shift") {
		cut := "!(" + bare + ")"
		if len(t.guardConds) > 0 {
			cut = "(" + strings.Join(t.guardConds, " && ") + ") && " + cut
		}
		*pre = append(*pre, fmt.Sprintf("%sif (%s) { assume false } // panic", indent, cut))
	}
}

// nopanicNilGuard asserts a pointer base is not null before a dereference.
// A pointer-receiver CALL is exempt: Go lets it run with a nil receiver.
func (t *translator) nopanicNilGuard(x gnolang.Expr, base string, pre *[]string, indent string) {
	if pre == nil || x == nil || !t.nopanicOn() {
		return
	}
	typ := t.ti.at(x.GetSpan())
	if !isPointer(typ) && !isUntypedNil(typ) {
		tup, ok := typ.(*types.Tuple)
		if !ok || tup.Len() == 0 || !isPointer(tup.At(0).Type()) {
			return
		}
	}
	if t.pure[t.inMethod] {
		// In a Viper function, dereferencing a non-empty pointer emits a heap
		// field read whose acc(...) precondition already enforces base != null.
		// Only untyped nil or pointers to zero-field structs (`struct{}`) lower
		// to an ADT constructor with zero heap reads, so refuse those here.
		if isUntypedNil(typ) {
			t.nopanicRefuse(x.GetSpan(), "pointer dereference in pure function")
		} else if p, ok := nonNil(typ).(*types.Pointer); ok && isEmptyStruct(p.Elem()) {
			t.nopanicRefuse(x.GetSpan(), "pointer dereference in pure function")
		}
		return
	}
	t.nopanicAssert(base+" != null", "nil", pre, indent)
}

// nopanicCallee names a call the clause forbids; "" when it is allowed.
// The list is closed: own nopanic functions, and the builtins the expr
// switch already handles (len, cap, append, copy, min, max, new, conversions).
func (t *translator) nopanicCallee(call *gnolang.CallExpr) string {
	switch fn := call.Func.(type) {
	case *gnolang.NameExpr:
		name := string(fn.Name)
		if t.ti.isLocalVar(fn.GetSpan()) || t.locals[name] {
			return name
		}
		// Only what go/types resolves to the universe is the builtin: a
		// package variable named `max` is not, and calling it is the
		// dynamic case this clause refuses (H1, challenge6 N1).
		if t.ti.isBuiltin(fn.GetSpan()) {
			if (name == "print" || name == "println") && t.printMayDispatch(call) {
				return name
			}
			return ""
		}
		// A declared function is a *types.Func in package scope. A package
		// variable of function type is not, and a call through it is the
		// dynamic case the clause refuses (V7).
		if t.ti.pkg != nil {
			if obj := t.ti.pkg.Scope().Lookup(name); obj != nil {
				f, ok := obj.(*types.Func)
				if !ok {
					return name
				}
				if sig, ok := f.Type().(*types.Signature); ok && sig.Recv() != nil {
					return name
				}
				if t.nopanicObjs[foreignObjKey(f)] {
					t.nopanicEdge(ident(name))
					return ""
				}
				return name
			}
		}
		if t.ti.externFuncAt(fn.GetSpan(), name) != nil {
			return name
		}
		return name
	case *gnolang.SelectorExpr:
		if t.ti.isPackage(fn.X.GetSpan()) {
			pkg := ""
			if n, ok := fn.X.(*gnolang.NameExpr); ok {
				pkg = string(n.Name)
			}
			// A flagged speclib stub, bound by object, not by name.
			if pn, ok := t.ti.objectAt(fn.X.GetSpan()).(*types.PkgName); ok {
				if f, ok := pn.Imported().Scope().Lookup(string(fn.Sel)).(*types.Func); ok {
					if stub, ok := t.stubObjs[foreignObjKey(f)]; ok {
						t.nopanicEdge(stub)
						return ""
					}
				}
			}
			return pkg + "." + string(fn.Sel)
		}
		// A call through an interface dispatches to a value this cannot
		// name, so it is not a nopanic function whatever carries the name.
		if types.IsInterface(nonNil(t.ti.at(fn.X.GetSpan()))) {
			return string(fn.Sel)
		}
		if m := t.ti.methodOf(fn.GetSpan(), string(fn.Sel)); m != nil {
			sig, _ := m.Type().(*types.Signature)
			if sig == nil || sig.Recv() == nil || types.IsInterface(nonNil(sig.Recv().Type())) {
				return string(fn.Sel)
			}
			recv := t.typeNameOf(sig.Recv().Type())
			if recv != "" {
				gname := methodName(recv, string(fn.Sel))
				if stub, ok := t.stubObjs[foreignObjKey(m)]; ok {
					t.nopanicEdge(stub)
					return ""
				}
				if t.nopanicObjs[foreignObjKey(m)] {
					t.nopanicEdge(gname)
					return ""
				}
				return gname
			}
		}
		return string(fn.Sel)
	default:
		unlisted(fn, 0) // refused below
	}
	return "a function value"
}

// nopanicDecreases reads a decreases clause out of an annotation block:
// the measure it names, and whether it came through `raw`.
func nopanicDecreases(author []string) (measure string, raw bool) {
	for _, c := range author {
		c = strings.TrimSpace(c)
		if rest, ok := strings.CutPrefix(c, "decreases"); ok {
			return strings.TrimSpace(rest), false
		}
		if strings.HasPrefix(c, "raw ") && strings.Contains(c, "decreases") {
			return "", true
		}
	}
	return "", false
}

// nopanicRangeOK reports whether a range loop carries its own termination
// measure: slices, arrays, strings and integers do.
func (t *translator) nopanicRangeOK(x *gnolang.RangeStmt) bool {
	if x.IsArrayPtr {
		return true // rangeStmt refuses an array pointer already
	}
	typ := t.ti.at(x.X.GetSpan())
	return isSliceType(typ) || isArrayType(typ) || isStringy(typ) || isIntegral(typ)
}

// nopanicCheckTerm refuses a loop without a real decreases, a recursive call
// without one, and any measure a condition guards: the claim includes
// termination (N7).
func (t *translator) nopanicCheckTerm(fd *gnolang.FuncDecl) {
	if rec, _ := fd.GetAttribute(nopanicRecAttr).(bool); rec {
		m, raw := nopanicDecreases(t.annotationsAbove(fd.GetSpan().Pos.Line))
		if t.nopanicMeasureBad(fd.GetSpan(), m, raw) {
			// refused as a raw or conditional measure
		} else if m == "" || m == "_" || m == "*" {
			t.errorf(fd.GetSpan(), "nopanic needs a decreases clause on recursion in %s", t.nopanicWho())
		}
	}
	gnolang.Transcribe(&gnolang.BlockStmt{Body: fd.Body}, func(_ []gnolang.Node, _ gnolang.TransField, _ int, n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
		if stage != gnolang.TRANS_ENTER {
			return n, gnolang.TRANS_CONTINUE
		}
		switch x := n.(type) {
		case *gnolang.FuncLitExpr:
			return n, gnolang.TRANS_SKIP // its own function, and not nopanic
		case *gnolang.RangeStmt:
			m, raw := nopanicDecreases(t.annotationsAbove(n.GetSpan().Pos.Line))
			if t.nopanicMeasureBad(n.GetSpan(), m, raw) {
				return n, gnolang.TRANS_CONTINUE
			}
			// `decreases _` bounds nothing even on a loop that has its own
			// measure: the author wrote a claim that says no work (V7 minor).
			if m == "_" || m == "*" {
				t.errorf(n.GetSpan(), "nopanic: decreases %s in %s is unsupported", m, t.nopanicWho())
				return n, gnolang.TRANS_CONTINUE
			}
			if t.nopanicRangeOK(x) {
				return n, gnolang.TRANS_CONTINUE
			}
		case *gnolang.ForStmt:
			// a counter loop: the author has to give the measure
		default:
			return n, gnolang.TRANS_CONTINUE
		}
		m, raw := nopanicDecreases(t.annotationsAbove(n.GetSpan().Pos.Line))
		if t.nopanicMeasureBad(n.GetSpan(), m, raw) {
			return n, gnolang.TRANS_CONTINUE
		}
		switch {
		case m == "":
			t.errorf(n.GetSpan(), "nopanic needs a decreases clause on loop in %s", t.nopanicWho())
		case m == "_" || m == "*":
			t.errorf(n.GetSpan(), "nopanic: decreases %s in %s is unsupported", m, t.nopanicWho())
		}
		return n, gnolang.TRANS_CONTINUE
	})
}

// nopanicWalk is the one pre-translation pass over a nopanic body: the
// allow-list of AST forms the translator models, each with the check it
// emits. It only ever refuses more than the translator already does.
func (t *translator) nopanicWalk(fd *gnolang.FuncDecl) {
	if fd.Body == nil {
		return // nothing to walk
	}
	fn := t.nopanicGoFunc(fd)
	if fn == nil || fn.Body == nil {
		// A skipped walk let a same-line neighbour's body vouch for this
		// function, so a body that cannot be found is a refusal (C9-2).
		t.errorf(fd.GetSpan(), "nopanic: cannot locate body of %s", t.nopanicWho())
		return
	}
	bad := ""
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		if n == nil || bad != "" {
			return false
		}
		var ok bool
		bad, ok = nopanicFormOK(n, t.ti.goInfo)
		return ok
	})
	if bad != "" {
		t.nopanicRefuse(fd.GetSpan(), bad)
	}
	if at := cmp.Or(pointerLoop(t.ti.goFset, t.ti.goFiles, t.ti.goInfo), t.ti.libs.loops()); at != "" {
		t.nopanicRefuse(fd.GetSpan(), "a pointer that may lead back to itself ("+at+"; the VM dies when it reads one)")
	}
	ast.Inspect(fn, func(n ast.Node) bool {
		if looksIntoAny(t.ti.goInfo, n) && t.anyFromOutside() {
			t.notePremise("nopanic: no any that " + t.nopanicWho() + " reads leads back to itself through pointers alone: the VM dies when it reads one")
			return false
		}
		return true
	})
}

// saw: e, of the body being translated, was read, with the checks it needs.
func (t *translator) saw(e gnolang.Expr) {
	if t.inMethod != "" && e != nil {
		if t.seen == nil {
			t.seen = map[[4]int]bool{}
		}
		s := e.GetSpan()
		t.seen[[4]int{s.Pos.Line, s.Pos.Column, s.End.Line, s.End.Column}] = true
	}
}

// leftOut refuses fd when its translation left out a call, or under nopanic
// anything that may panic: the VM runs it all the same.
func (t *translator) leftOut(fd *gnolang.FuncDecl, refused bool) {
	fn := t.nopanicGoFunc(fd)
	if refused || fn == nil || fn.Body == nil {
		return
	}
	info, left, called := t.ti.goInfo, "", map[ast.Expr]bool{}
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		if _, lit := n.(*ast.FuncLit); lit || left != "" {
			return false // a literal's body is a function of its own
		}
		e, ok := n.(ast.Expr)
		if !ok {
			return true
		}
		tv := info.Types[e]
		if tv.IsType() || tv.Value != nil && !measures(info, e) {
			return false
		}
		if tv.Value != nil {
			return true // len(p.a) is a constant to Go, and the VM reads p
		}
		c, call := e.(*ast.CallExpr)
		if call {
			called[ast.Unparen(c.Fun)] = true
			if !t.nopanicOn() {
				if callsBuiltin(info, c) == "panic" {
					return false // nothing after it is claimed
				}
				call = mayAct(info, c)
			}
		}
		if s, ok := e.(*ast.SelectorExpr); ok && called[e] && info.Selections[s] != nil && info.Selections[s].Kind() == types.MethodVal {
			return true // callTarget's
		}
		a, b := t.ti.goFset.Position(e.Pos()), t.ti.goFset.Position(e.End())
		if (call || t.nopanicOn() && mayStop(info, e)) && !t.seen[[4]int{a.Line, a.Column, b.Line, b.Column}] {
			left = fmt.Sprintf("`%s` at line %d", types.ExprString(e), a.Line)
		}
		return true
	})
	if left != "" {
		t.errorf(fd.GetSpan(), "%s in %s is unsupported: the translation leaves it out, and the VM runs it", left, gnoDisplayName(fd))
	}
}

// measures: e holds a len or a cap.
func measures(info *types.Info, e ast.Expr) bool {
	found := false
	ast.Inspect(e, func(n ast.Node) bool {
		if c, ok := n.(*ast.CallExpr); ok {
			b := callsBuiltin(info, c)
			found = found || b == "len" || b == "cap"
		}
		return !found
	})
	return found
}

// mayAct: c runs code that may write, so it cannot be left out unseen.
func mayAct(info *types.Info, c *ast.CallExpr) bool {
	fun := ast.Unparen(c.Fun)
	if info.Types[fun].IsType() {
		return false // a conversion
	}
	if _, lit := fun.(*ast.FuncLit); lit {
		return false // its body is read where it stands
	}
	switch b := callsBuiltin(info, c); b {
	case "":
	case "append", "copy", "delete", "clear", "recover", "revive":
		return true
	case "print", "println":
		return slices.ContainsFunc(c.Args, func(a ast.Expr) bool { return typeMayDispatchPrint(info.TypeOf(a)) })
	default:
		return false
	}
	if s, ok := fun.(*ast.SelectorExpr); ok {
		if f, ok := info.Uses[s.Sel].(*types.Func); ok && f.Pkg() != nil && strings.HasPrefix(f.Pkg().Path(), "chain/runtime") {
			return false // reads the call chain
		}
		return !isRealmValueType(info.TypeOf(s.X))
	}
	return true
}

// mayStop: e itself, and not only a part of it, may panic.
func mayStop(info *types.Info, e ast.Expr) bool {
	switch x := e.(type) {
	case *ast.StarExpr, *ast.IndexExpr, *ast.SliceExpr, *ast.CallExpr:
		return true
	case *ast.TypeAssertExpr:
		_, ok := info.TypeOf(e).(*types.Tuple) // v, ok := a.(T)
		return x.Type != nil && !ok
	case *ast.SelectorExpr:
		s := info.Selections[x]
		return s != nil && s.Kind() != types.MethodExpr && (s.Indirect() || isPointer(s.Recv()) || types.IsInterface(s.Recv()))
	case *ast.BinaryExpr:
		switch x.Op {
		case token.QUO, token.REM, token.SHL, token.SHR, token.EQL, token.NEQ:
			return true // == of two any may compare what has no ==
		}
	case *ast.CompositeLit: // a key behind an interface may be one that has no ==
		m, ok := typeUnder(info.TypeOf(x)).(*types.Map)
		if !ok {
			return false
		}
		_, plain := typeUnder(m.Key()).(*types.Basic)
		return !plain && !isPointer(m.Key())
	case *ast.Ident, *ast.UnaryExpr, *ast.ParenExpr, *ast.KeyValueExpr, *ast.FuncLit:
		// these only name, take or hold what their parts give
	default:
		unlisted(x, kValue|kRuns) // no other kind works out a value that can stop here
	}
	return false
}

// anyFromOutside: others may hand this package an any, as an argument or as
// what a call of their code returns.
func (t *translator) anyFromOutside() bool {
	holds := func(typ types.Type) bool { return typeReaches(typ, t.ti.pkg, isEmptyInterface) }
	found := false
	for _, f := range t.ti.goFiles {
		ast.Inspect(f, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.FuncDecl:
				fn, _ := t.ti.goInfo.Defs[x.Name].(*types.Func)
				if fn != nil && (fn.Exported() || len(t.ti.codeIndexOf().values[fn]) > 0) {
					sig := fn.Signature()
					found = found || holds(sig.Params()) || sig.Recv() != nil && holds(sig.Recv().Type())
				}
			case *ast.FuncLit:
				found = found || holds(t.ti.goInfo.TypeOf(x).(*types.Signature).Params())
			case *ast.CallExpr:
				fn := staticCallee(t.ti.goInfo, x)
				found = found || !t.ti.goInfo.Types[x.Fun].IsType() && callsBuiltin(t.ti.goInfo, x) == "" &&
					(fn == nil || fn.Pkg() != nil && isRealmPath(fn.Pkg().Path())) && holds(t.ti.goInfo.TypeOf(x))
			case *ast.SelectorExpr: // a variable of another realm
				v, ok := t.ti.goInfo.Uses[x.Sel].(*types.Var)
				found = found || ok && !v.IsField() && isRealmPath(v.Pkg().Path()) && holds(v.Type())
			case *ast.Ident, *ast.IndexExpr, *ast.StarExpr, *ast.ParenExpr, *ast.SliceExpr, *ast.TypeAssertExpr, *ast.UnaryExpr,
				*ast.AssignStmt, *ast.ValueSpec, *ast.RangeStmt, *ast.TypeSwitchStmt:
				// these move what came in by one of the above
			default:
				unlisted(x, kLeads|kBinds) // no other kind brings a value in
			}
			return !found
		})
	}
	return found
}

// looksIntoAny: at n the VM follows what an any, or a pointer to one, holds. It
// does so when it finds the place, to read or to write it, and when it compares
// or moves whole structs or arrays that hold one.
func looksIntoAny(info *types.Info, n ast.Node) bool {
	at := func(typ types.Type) bool { // *any and **any too: the VM goes on to the end
		seen := map[types.Type]bool{}
		for typ != nil && !seen[typ] {
			if isEmptyInterface(typ) {
				return true
			}
			seen[typ] = true
			p, ok := typeUnder(typ).(*types.Pointer)
			if !ok {
				return false
			}
			typ = types.Unalias(p.Elem())
		}
		return false
	}
	var within func(typ types.Type) bool
	within = func(typ types.Type) bool {
		switch u := typeUnder(typ).(type) {
		case *types.Struct:
			for i := range u.NumFields() {
				if within(u.Field(i).Type()) {
					return true
				}
			}
		case *types.Array:
			return within(u.Elem())
		case *types.Slice, *types.Map:
			return false
		}
		return at(typ)
	}
	whole := func(e ast.Expr) bool { typ := info.TypeOf(e); return typ != nil && within(typ) }
	switch x := n.(type) {
	case *ast.Ident:
		v, ok := info.Uses[x].(*types.Var)
		return ok && at(v.Type())
	case *ast.StarExpr:
		return info.Types[x].IsValue() && at(info.TypeOf(x))
	case *ast.IndexExpr:
		if m, ok := typeUnder(info.TypeOf(x.X)).(*types.Map); ok && within(m.Key()) {
			return true
		}
		typ := info.TypeOf(x)
		if tup, ok := typ.(*types.Tuple); ok { // v, ok := m[k]
			typ = tup.At(0).Type()
		}
		return info.Types[x].IsValue() && at(typ)
	case *ast.BinaryExpr:
		return (x.Op == token.EQL || x.Op == token.NEQ) && (whole(x.X) || whole(x.Y))
	case *ast.SwitchStmt: // it compares the tag with each case
		return x.Tag != nil && (whole(x.Tag) || slices.ContainsFunc(x.Body.List, func(c ast.Stmt) bool {
			return slices.ContainsFunc(c.(*ast.CaseClause).List, whole)
		}))
	case *ast.RangeStmt: // it reads each element it hands over
		k, v := rangeTypes(info.TypeOf(x.X))
		return x.Key != nil && k != nil && within(k) || x.Value != nil && v != nil && within(v)
	case *ast.CallExpr:
		switch callsBuiltin(info, x) {
		case "copy", "append", "delete":
			switch u := typeUnder(info.TypeOf(x.Args[0])).(type) {
			case *types.Slice:
				return within(u.Elem())
			case *types.Map:
				return within(u.Elem()) || within(u.Key())
			}
		}
	case *ast.SelectorExpr, *ast.ParenExpr, *ast.SliceExpr, *ast.TypeAssertExpr, *ast.UnaryExpr:
		// a field is an Ident of its own, and the rest find no place by themselves
	default:
		unlisted(x, kLeads|kRuns) // nothing else gives a value an interface held
	}
	return false
}

func identOf(n ast.Node) *ast.Ident { id, _ := n.(*ast.Ident); return id }

func isEmptyInterface(typ types.Type) bool {
	i, ok := typeUnder(typ).(*types.Interface)
	return ok && i.Empty()
}

// pointerLoop is where a file puts a pointer to an any into an any, or declares
// a pointer to itself. Only so can a pointer lead back to itself through nothing
// but pointers, and the VM dies when it reads such a one.
func pointerLoop(fset *token.FileSet, files []*ast.File, info *types.Info) string {
	loops := func(typ types.Type) (toAny, toSelf bool) {
		seen := map[types.Type]bool{}
		for !seen[typ] {
			seen[typ] = true
			p, ok := typeUnder(typ).(*types.Pointer)
			if !ok {
				return len(seen) > 1 && isEmptyInterface(typ), false
			}
			typ = types.Unalias(p.Elem())
		}
		return true, true
	}
	at := ""
	note := func(n ast.Node) {
		if p := fset.Position(n.Pos()); at == "" {
			at = fmt.Sprintf("%s:%d", filepath.Base(p.Filename), p.Line)
		}
	}
	for _, f := range files {
		eachPut(f, info, func(to, from types.Type, n ast.Node) {
			if toAny, _ := loops(from); toAny && isEmptyInterface(to) {
				note(n)
			}
		})
		ast.Inspect(f, func(n ast.Node) bool {
			if ts, ok := n.(*ast.TypeSpec); ok && info.Defs[ts.Name] != nil {
				if _, self := loops(info.Defs[ts.Name].Type()); self {
					note(n)
				}
			}
			return at == ""
		})
	}
	return at
}

// nopanicGoFunc is the go/ast function this Gno declaration is, so the
// walk sees the same body the translator does.
func (t *translator) nopanicGoFunc(fd *gnolang.FuncDecl) *ast.FuncDecl {
	if t.ti == nil || t.ti.goFset == nil {
		return nil
	}
	sp := fd.GetSpan()
	return t.nopanicGoFuncAt(sp.Pos.Line, sp.Pos.Column, string(fd.Name))
}

// nopanicGoFuncAt locates a body by the func keyword's line and column, so
// two functions on one line stay distinct; a line-only match let one
// function's body answer for another (C9-2).
func (t *translator) nopanicGoFuncAt(line, col int, name string) *ast.FuncDecl {
	var named []*ast.FuncDecl
	for _, f := range t.ti.goFiles {
		if filepath.Base(t.ti.goFset.Position(f.Pos()).Filename) != t.ti.self {
			continue
		}
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			p := t.ti.goFset.Position(fn.Pos())
			if p.Line != line {
				continue
			}
			if p.Column == col {
				return fn
			}
			if fn.Name != nil && fn.Name.Name == name {
				named = append(named, fn)
			}
		}
	}
	if len(named) == 1 {
		return named[0] // one candidate by name; a shared name needs the column
	}
	return nil
}

// nopanicFormOK decides one AST node against the allow-list: every case
// names the panic check the translator emits, or that it cannot panic.
// A form not listed falls through to the node-kind refusal.
func nopanicFormOK(n ast.Node, info *types.Info) (what string, ok bool) {
	switch x := n.(type) {
	case *ast.BlockStmt, *ast.ExprStmt, *ast.ReturnStmt, *ast.EmptyStmt: // cannot panic
		return "", true
	case *ast.CommentGroup, *ast.Comment: // a // @ line is ghost text, not a body form
		return "", true
	case *ast.LabeledStmt: // cannot panic; a goto or labelled branch is refused below
		return "", true
	case *ast.DeclStmt, *ast.GenDecl, *ast.ValueSpec, *ast.TypeSpec: // declarations cannot panic
		return "", true
	case *ast.AssignStmt: // store: nil/bounds/tag asserts; compound as expanded
		switch x.Tok {
		case token.ASSIGN, token.DEFINE,
			token.ADD_ASSIGN, token.SUB_ASSIGN, token.MUL_ASSIGN,
			token.QUO_ASSIGN, token.REM_ASSIGN, token.AND_ASSIGN,
			token.OR_ASSIGN, token.XOR_ASSIGN, token.SHL_ASSIGN,
			token.SHR_ASSIGN, token.AND_NOT_ASSIGN:
			return "", true
		}
		return "an assignment " + x.Tok.String(), false
	case *ast.IncDecStmt: // expanded store; its shift/division assert comes first
		if x.Tok == token.INC || x.Tok == token.DEC {
			return "", true
		}
		return "an increment " + x.Tok.String(), false
	case *ast.IfStmt: // no check; its condition carries the one it needs
		return "", true
	case *ast.ForStmt: // termination measure required (N1)
		return "", true
	case *ast.RangeStmt: // F10: snapshot plus the element's own checks
		return "", true
	case *ast.SwitchStmt: // tag comparisons; interface/float tags refused (row 19)
		return "", true
	case *ast.TypeSwitchStmt: // the row 8 tag assert
		if info == nil {
			return "", true
		}
		var from types.Type
		ast.Inspect(x.Assign, func(n ast.Node) bool {
			if a, ok := n.(*ast.TypeAssertExpr); ok && a.Type == nil {
				from = info.TypeOf(a.X)
			}
			return from == nil
		})
		for _, c := range x.Body.List {
			for _, e := range c.(*ast.CaseClause).List {
				if testMayCrash(from, info.TypeOf(e)) {
					return "a test of an any for the interface " + types.ExprString(e), false
				}
			}
		}
		return "", true
	case *ast.CaseClause: // no check
		return "", true
	case *ast.BranchStmt: // no check; goto and labelled branches are not modelled
		if x.Tok == token.GOTO {
			return "goto", false
		}
		if x.Label != nil {
			return "a labelled branch", false
		}
		return "", true
	case *ast.Ident, *ast.BasicLit, *ast.ParenExpr: // cannot panic
		return "", true
	case *ast.SelectorExpr: // root nil assert; an implicit embedded-pointer step is refused (C9-1)
		if info != nil {
			if sel := info.Selections[x]; sel != nil && nopanicImplicitStep(sel) {
				return "implicit pointer step in " + types.ExprString(x), false
			}
		}
		return "", true
	case *ast.StarExpr: // dereference: nil assert (N4)
		return "", true
	case *ast.UnaryExpr: // address-of, arithmetic, !: cannot panic; a receive is a channel op
		switch x.Op {
		case token.ADD, token.SUB, token.NOT, token.XOR, token.AND:
			return "", true
		}
		return "a unary " + x.Op.String(), false
	case *ast.BinaryExpr: // arithmetic and comparison; division/shift get asserts
		switch x.Op {
		case token.ADD, token.SUB, token.MUL, token.QUO, token.REM,
			token.AND, token.OR, token.XOR, token.SHL, token.SHR, token.AND_NOT,
			token.LAND, token.LOR, token.EQL, token.NEQ,
			token.LSS, token.LEQ, token.GTR, token.GEQ:
			return "", true
		}
		return "a binary " + x.Op.String(), false
	case *ast.CallExpr: // conversion or call; N3 and the conversion rows decide
		if !nopanicCallShape(x, info) {
			return "a function value call", false
		}
		return "", true
	case *ast.IndexExpr: // bounds assert, or the row 2/7 refusal
		return "", true
	case *ast.SliceExpr: // bounds assert unless the base is an array pointer
		if info != nil {
			if p, ok := nonNil(info.TypeOf(x.X)).(*types.Pointer); ok {
				if _, isArr := p.Elem().Underlying().(*types.Array); isArr {
					return "a slice of an array pointer", false
				}
			}
		}
		return "", true
	case *ast.CompositeLit, *ast.KeyValueExpr: // allocation; no check
		return "", true
	case *ast.ArrayType, *ast.MapType, *ast.StructType, *ast.FuncType,
		*ast.InterfaceType, *ast.Field, *ast.Ellipsis: // types; cannot panic
		return "", true
	case *ast.TypeAssertExpr: // row 8 tag assert
		if info != nil && x.Type != nil && testMayCrash(info.TypeOf(x.X), info.TypeOf(x.Type)) {
			return "a test of an any for the interface " + types.ExprString(x.Type), false
		}
		return "", true
	default: // any form not named above is refused
		return nopanicNodeKind(n), false
	}
}

// testMayCrash: the VM stops ("should not happen") when it looks for a method
// on a pointer to an interface or on a named pointer type, which only an
// interface without methods can hold.
func testMayCrash(from, to types.Type) bool {
	if from == nil || to == nil {
		return true
	}
	target, ok := to.Underlying().(*types.Interface)
	if !ok || target.NumMethods() == 0 {
		return false
	}
	held, ok := from.Underlying().(*types.Interface)
	return !ok || held.NumMethods() == 0
}

// nopanicImplicitStep reports a selector that steps through an embedded
// pointer the source leaves implicit: the translator guards only the root,
// so a nil there panics with no assert (C9-1, A131). A value method reached
// through such a pointer and a field read past it are both caught.
func nopanicImplicitStep(sel *types.Selection) bool {
	idx := sel.Index()
	typ := sel.Recv()
	method := sel.Kind() != types.FieldVal
	if method && len(idx) > 0 {
		idx = idx[:len(idx)-1] // the last index is the method itself
	}
	for i, k := range idx {
		if p, ok := typ.Underlying().(*types.Pointer); ok {
			if i > 0 {
				return true // a pointer field, not the guarded receiver
			}
			typ = p.Elem()
		}
		st, ok := typ.Underlying().(*types.Struct)
		if !ok || k < 0 || k >= st.NumFields() {
			return false
		}
		f := st.Field(k)
		if method && i == len(idx)-1 && isPointer(f.Type()) {
			if fn, ok := sel.Obj().(*types.Func); ok {
				if sig, ok := fn.Type().(*types.Signature); ok && sig.Recv() != nil &&
					!isPointer(sig.Recv().Type()) {
					return true
				}
			}
		}
		typ = f.Type()
	}
	return false
}

// nopanicCallShape accepts a conversion, a builtin or a resolved function
// or method; a call through a function value is refused (V7).
func nopanicCallShape(call *ast.CallExpr, info *types.Info) bool {
	if info == nil {
		return true
	}
	if tv, ok := info.Types[call.Fun]; ok && tv.IsType() {
		return true
	}
	fun := call.Fun
	for {
		p, ok := fun.(*ast.ParenExpr)
		if !ok {
			break
		}
		fun = p.X
	}
	switch fun.(type) {
	case *ast.ArrayType, *ast.StarExpr, *ast.MapType, *ast.StructType,
		*ast.FuncType, *ast.InterfaceType: // a type, so the call is a conversion
		return true
	default:
		unlisted(fun, kSpells) // writes no type
	}
	switch f := fun.(type) {
	case *ast.Ident:
		switch info.Uses[f].(type) {
		case *types.Builtin, *types.TypeName, *types.Func:
			return true
		}
	case *ast.SelectorExpr:
		if sel := info.Selections[f]; sel != nil {
			return sel.Kind() == types.MethodVal || sel.Kind() == types.MethodExpr
		}
		_, ok := info.Uses[f.Sel].(*types.Func)
		return ok
	default:
		unlisted(f, 0) // false: refused as a function value
	}
	return false
}

// nopanicNodeKind names a non-listed node in a refusal.
func nopanicNodeKind(n ast.Node) string {
	return strings.TrimPrefix(fmt.Sprintf("%T", n), "*ast.")
}

// nopanicConditional reports a measure a condition guards: it bounds the work
// only where the condition holds, which is not termination (N7).
func nopanicConditional(m string) bool {
	return slices.Contains(strings.Fields(m), "if")
}

// nopanicMeasureBad refuses a measure that cannot stand for termination and
// reports whether it did.
func (t *translator) nopanicMeasureBad(span gnolang.Span, m string, raw bool) bool {
	switch {
	case raw:
		t.errorf(span, "nopanic: a decreases given through raw in %s is unsupported", t.nopanicWho())
		return true
	case nopanicConditional(m):
		t.errorf(span, "nopanic: a conditional decreases in %s is unsupported", t.nopanicWho())
		return true
	}
	return false
}

// nopanicEdge records that the function being translated relies on a callee:
// the NOPANIC line needs the transitive closure (N8).
func (t *translator) nopanicEdge(callee string) { t.nopanicEdgeFrom(t.inMethod, callee) }

// nopanicEdgeFrom records one caller -> callee edge, whatever the callee is:
// a nopanic function, a raw-called lemma, or a ghost pure function (V4).
func (t *translator) nopanicEdgeFrom(caller, callee string) {
	if caller == "" || callee == "" || caller == callee {
		return
	}
	if !slices.Contains(t.nopanicCalls[caller], callee) {
		t.nopanicCalls[caller] = append(t.nopanicCalls[caller], callee)
	}
}

// unattributedFailure reports a backend result that belongs to no
// declaration: a parse error at the top of the file proves nothing in it.
func unattributedFailure(text, vpr string) bool {
	ranges := declRanges(vpr)
	for _, line := range strings.Split(text, "\n") {
		if !strings.Contains(line, ".vpr@") || isViperWarningLine(line) {
			continue
		}
		// A file the backend could not parse, type-check or find consistent
		// verified nothing, however the position happens to be attributed.
		if strings.Contains(line, "Parse error") || strings.Contains(line, "Type error") || illFormed(line) {
			return true
		}
		m := posRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		n, err := strconv.Atoi(m[1])
		if err != nil {
			continue
		}
		found := false
		for _, r := range ranges {
			if r.start <= n && n <= r.end {
				found = true
				break
			}
		}
		if !found {
			return true
		}
	}
	return false
}

// nopanicProved is the set a certificate may claim: the nopanic functions
// that verified, less any whose nopanic callee is not itself in the set (N8).
// A failure the backend could not name drops every function.
func (t *translator) nopanicProved(failed map[string]bool, blocked bool) map[string]bool {
	ok := map[string]bool{}
	if blocked {
		return ok
	}
	for _, name := range t.emitted {
		if t.nopanic[name] && !failed[name] {
			ok[name] = true
		}
	}
	for changed := true; changed; {
		changed = false
		for name := range ok {
			for _, callee := range t.nopanicCalls[name] {
				// A nopanic callee must itself be listed; a lemma or ghost
				// function must not have failed (V4, N8).
				if _, stub := t.stubFlag[callee]; stub {
					// Proved by flag (an oracle row), never by !failed.
					if c := t.stubFlag[callee]; c != "" && failed["npif_"+callee] {
						delete(ok, name)
						changed = true
						break
					}
				} else if t.nopanic[callee] {
					if !ok[callee] {
						delete(ok, name)
						changed = true
						break
					}
				} else if failed[callee] {
					delete(ok, name)
					changed = true
					break
				}
			}
		}
	}
	return ok
}

// noteStores prints what the VM asks of a value from outside before it lets
// this package keep it: no realm value, and nothing a private realm made.
func (t *translator) noteStores() {
	if t.ti == nil || t.pt == nil || !slices.ContainsFunc(t.pt.leadTo(t.varObjects()), func(o string) bool { return isExt(o) || t.pt.hidden[o].keeps() }) {
		return
	}
	defer func(ti *typeIndex) { t.ti = ti }(t.ti)
	for _, name := range sortedKeys(t.nopanic) {
		fd := t.ptFuncs[name]
		if !t.nopanic[name] || fd == nil {
			continue
		}
		if ti := t.ptTi[name]; ti != nil {
			t.ti = ti
		}
		from := t.fromOutside(fd)
		if len(from) == 0 || !t.fnMayPersist(fd, true, map[fnPersistKey]bool{}) {
			continue
		}
		t.notePremise(fmt.Sprintf("nopanic: what %s gets from %s may be stored: it holds no realm value and nothing a private realm made (the VM stops at the end of the call)", gnoNameOr(t, name), strings.Join(from, ", ")))
	}
}

// varObjects is every object a package variable holds.
func (t *translator) varObjects() []string {
	objs := map[string]bool{}
	for _, v := range t.pt.vars {
		objs["gv:"+v] = true
		maps.Copy(objs, t.pt.pts["var:"+v])
	}
	return sortedKeys(objs)
}

// fromOutside names the parameters of fd that lead to memory, and the calls in
// it of another realm's functions that return such a value.
func (t *translator) fromOutside(fd *gnolang.FuncDecl) []string {
	var out []string
	add := func(name string, typ types.Type) {
		if typ != nil && !isRealmValueType(typ) && reachesHeap(typ, map[types.Type]bool{}) && !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	params := fd.Type.Params
	if fd.IsMethod {
		params = append(gnolang.FieldTypeExprs{fd.Recv}, params...)
	}
	for _, f := range params {
		if f.Name != "" && f.Name != "_" {
			add(string(f.Name), t.ti.at(f.Type.GetSpan()))
		}
	}
	t.eachNode(gnolang.Body(fd.Body), func(_ []gnolang.Node, n gnolang.Node) {
		if call, ok := n.(*gnolang.CallExpr); ok {
			if f := t.calleeFunc(call); f != nil && f.Pkg() != nil && f.Pkg() != t.ti.pkg && isRealmPath(f.Pkg().Path()) {
				add(exprSrc(call.Func), f.Signature().Results())
			}
		}
	})
	return out
}

// nopanicReport is the NOPANIC line: the functions proved to return whenever
// their requires hold.
func (t *translator) nopanicReport(failed map[string]bool, blocked, verified bool) string {
	ok := t.nopanicProved(failed, blocked)
	var parts []string
	cond := false
	for _, name := range t.emitted {
		if !ok[name] {
			continue
		}
		g := gnoNameOr(t, name)
		notes := []string{}
		if c, ok := t.nopanicCond[name]; ok {
			notes = append(notes, "if "+c)
			cond = true
		}
		if t.nopanicVacuous[name] {
			notes = append(notes, "vacuous")
		}
		if st := t.stubsUnder(name); len(st) > 0 {
			notes = append(notes, "rests on stub flags: "+strings.Join(st, "; "))
		}
		if reqs := t.nopanicReq[name]; len(reqs) > 0 {
			notes = append(notes, "generated requires: "+strings.Join(reqs, "; "))
		} else {
			notes = append(notes, "no generated requires")
		}
		parts = append(parts, fmt.Sprintf("%s (%s)", g, strings.Join(notes, "; ")))
	}
	if len(parts) == 0 {
		return ""
	}
	head := "NOPANIC (translated; not verified): "
	if verified {
		head = "NOPANIC (proved to return whenever their requires hold): "
		if cond {
			head = "NOPANIC (proved to return whenever their requires and stated condition hold): "
		}
	}
	return head + strings.Join(parts, ", ")
}

// gnoNameOr is the Gno spelling of a Viper name when the run recorded it.
func gnoNameOr(t *translator, name string) string {
	if g, ok := t.gnoNames[name]; ok {
		return g
	}
	return name
}

// hasIface reports whether a type holds an interface anywhere a comparison
// or a map key would hash it: a struct field or array element counts (U3).
func hasIface(typ types.Type) bool {
	switch u := nonNil(typ).(type) {
	case *types.Interface:
		return true
	case *types.Struct:
		for i := 0; i < u.NumFields(); i++ {
			if hasIface(u.Field(i).Type()) {
				return true
			}
		}
	case *types.Array:
		return hasIface(u.Elem())
	}
	return false
}

// failedMethods names the Viper methods a backend run reported a failing
// assertion in: the NOPANIC line lists only what actually verified (M1).
func failedMethods(text, vpr string) map[string]bool {
	bad := map[string]bool{}
	ranges := declRanges(vpr)
	for _, line := range strings.Split(text, "\n") {
		if !strings.Contains(line, ".vpr@") || isViperWarningLine(line) {
			continue
		}
		m := posRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		n, err := strconv.Atoi(m[1])
		if err != nil {
			continue
		}
		for _, r := range ranges {
			if r.start <= n && n <= r.end {
				bad[r.name] = true
				break
			}
		}
	}
	return bad
}

// declRanges is methodRanges including a pure function, whose failures are
// reported against a `function` declaration (M1).
func declRanges(vpr string) []methodRange {
	var out []methodRange
	for i, line := range strings.Split(vpr, "\n") {
		name := ""
		if rest, ok := strings.CutPrefix(line, "method "); ok {
			name = rest
		} else if rest, ok := strings.CutPrefix(line, "function "); ok {
			name = rest
		} else if rest, ok := strings.CutPrefix(line, "predicate "); ok {
			name = rest
		} else {
			continue
		}
		if j := strings.IndexAny(name, "("); j >= 0 {
			name = name[:j]
		}
		if n := len(out); n > 0 {
			out[n-1].end = i
		}
		out = append(out, methodRange{name: name, start: i + 1, end: 1 << 30})
	}
	return out
}

// nopanicNames lists the nopanic functions that verified, in Gno spelling:
// the certificate records the clause it checked (N7, M2).
func (t *translator) nopanicNames(failed map[string]bool, blocked bool) []string {
	ok := t.nopanicProved(failed, blocked)
	out := []string{}
	for _, name := range t.emitted {
		if !ok[name] {
			continue
		}
		if c, has := t.nopanicCond[name]; has {
			out = append(out, gnoNameOr(t, name)+" if "+c) // never the name without its C
		} else {
			out = append(out, gnoNameOr(t, name))
		}
	}
	return out
}

// nopanicSpan is where a generated grant is refused: the function itself.
func (t *translator) nopanicSpan() gnolang.Span {
	if t.curFD != nil {
		return t.curFD.GetSpan()
	}
	return gnolang.Span{}
}

// nopanicGrantBase names the object a generated field grant opens: the text
// before the last dot outside parentheses and brackets.
func nopanicGrantBase(loc string) (string, bool) {
	depth, last := 0, -1
	for i := 0; i < len(loc); i++ {
		switch loc[i] {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		case '.':
			if depth == 0 {
				last = i
			}
		}
	}
	if last <= 0 {
		return "", false
	}
	return loc[:last], true
}

// nopanicGrant is one generated field grant. `base != null ==>` keeps the
// permission from proving the row-6 nil assert for free (F1).
func (t *translator) nopanicGrant(gno, loc, share string) string {
	term := "acc(" + loc + share + ")"
	if !t.nopanicOn() {
		return term
	}
	base, ok := nopanicGrantBase(loc)
	if !ok {
		t.nopanicRefuse(t.nopanicSpan(), "generated access to "+gno)
		return ""
	}
	return "(" + base + " != null ==> " + term + ")"
}

// nopanicGuardOwned guards an inferred-ownership clause by its pointer: the
// grant is a hidden ticket, so it holds only where the pointer is (F1).
func (t *translator) nopanicGuardOwned(fd *gnolang.FuncDecl, clauses []string) []string {
	if !t.nopanicOn() {
		return clauses
	}
	out := slices.Clone(clauses)
	for i, c := range clauses {
		kw, rest, ok := strings.Cut(strings.TrimSpace(c), " ")
		if !ok || (kw != "requires" && kw != "ensures") {
			continue
		}
		var names []string
		for _, m := range accNameRe.FindAllStringSubmatch(rest, -1) {
			names = append(names, m[1])
		}
		if len(names) == 0 {
			continue
		}
		root, same := names[0], true
		for _, n := range names {
			if n != root {
				same = false
				break
			}
		}
		if !same {
			t.nopanicRefuse(fd.GetSpan(), "generated access to "+root)
			continue
		}
		out[i] = kw + " " + root + " != null ==> (" + rest + ")"
	}
	return out
}

// nopanicCompound is the one check for every compound assignment shape.
// `l op= rhs` is exactly `l = l op rhs`, so each operator gets the panic
// check its binary form has; the rest wrap or cannot panic (rows 9, 10).
// An operator with no entry here is a bug, not a silent pass.
func (t *translator) nopanicCompound(op gnolang.Word, rhs string, pre *[]string, indent string) {
	if !t.nopanicOn() || pre == nil {
		return
	}
	switch op {
	case gnolang.SHL_ASSIGN, gnolang.SHR_ASSIGN:
		// A negative shift amount panics on the VM; `a <<= n` skipped the
		// binary form's row 18b check (C8-1).
		t.nopanicAssert(rhs+" >= 0", "shift", pre, indent)
	case gnolang.QUO_ASSIGN, gnolang.REM_ASSIGN:
		// `a /= b` and `a %= b` need the row-5 divisor assert under the
		// nopanic clause, not only gnoQuo's precondition.
		t.nopanicAssert(rhs+" != 0", "division", pre, indent)
	case gnolang.ADD_ASSIGN, gnolang.SUB_ASSIGN, gnolang.MUL_ASSIGN,
		gnolang.BAND_ASSIGN, gnolang.BOR_ASSIGN, gnolang.XOR_ASSIGN,
		gnolang.BAND_NOT_ASSIGN:
		// WrapI*/domain ops: the VM wraps and the model wraps with it.
	}
}

// nopanicMapKey names why a map key can panic in a nopanic body: hashing an
// interface whose dynamic type is uncomparable (row 19), or a [0]byte read back
// from storage. A float key is refused in every mode, because a lookup compares
// with Viper equality.
func (t *translator) nopanicMapKey(typ types.Type) string {
	m, ok := nonNil(typ).(*types.Map)
	if !ok {
		return ""
	}
	if hasIface(m.Key()) {
		return "interface-keyed map"
	}
	if valueHas(m.Key(), noBytes) {
		return "map keyed on an array of no bytes"
	}
	return ""
}

func noBytes(typ types.Type) bool {
	a, ok := typeUnder(typ).(*types.Array)
	return ok && a.Len() == 0 && intWidth(a.Elem()) == "U8"
}

// floatMapKey refuses a map whose key holds a float, or an interface that may
// hold an eqModeled type: a lookup is by Viper equality, not the VM's (C7-1, A175).
func (t *translator) floatMapKey(typ types.Type, span gnolang.Span) bool {
	m, ok := nonNil(typ).(*types.Map)
	if !ok {
		return false
	}
	if hasFloat(m.Key()) {
		t.errorf(span, "a map with a float key is unsupported: a lookup compares with Viper equality, where NaN is reflexive")
		return true
	}
	// A boxed key is a Ref, keyed by Viper equality: it sees `_` and a NaN is reflexive.
	if reachesModeled(m.Key(), t.modeledSet()) {
		t.errorf(span, "a map with an interface key that may hold a float or a blank field is unsupported: a lookup compares the boxed key with Viper equality")
		return true
	}
	// Any interface part may hold a foreign NaN its type does not name (T303).
	if hasIfacePart(m.Key()) {
		t.errorf(span, "a map with a key type holding an interface part is unsupported: a lookup compares the boxed key with Viper equality")
		return true
	}
	return false
}

// hasFloat reports whether a type holds a float where == would compare it:
// an array element or a struct field counts, and the VM's NaN is not
// reflexive while Viper's equality is (C7-1).
func hasFloat(typ types.Type) bool {
	switch u := nonNil(typ).Underlying().(type) {
	case *types.Basic:
		return u.Kind() == types.Float32 || u.Kind() == types.Float64
	case *types.Struct:
		for i := 0; i < u.NumFields(); i++ {
			if hasFloat(u.Field(i).Type()) {
				return true
			}
		}
	case *types.Array:
		return hasFloat(u.Elem())
	}
	return false
}

// hasBlankField reports whether a struct (or an array of one) has a blank
// field: the VM skips `_` when comparing, Viper compares it (C7-3).
func hasBlankField(typ types.Type) bool {
	switch u := nonNil(typ).Underlying().(type) {
	case *types.Struct:
		for i := 0; i < u.NumFields(); i++ {
			if u.Field(i).Name() == "_" || hasBlankField(u.Field(i).Type()) {
				return true
			}
		}
	case *types.Array:
		return hasBlankField(u.Elem())
	}
	return false
}

// kindOf is a type's basic kind through a named type's underlying one.
func kindOf(typ types.Type) types.BasicKind {
	if b, ok := nonNil(typ).Underlying().(*types.Basic); ok {
		return b.Kind()
	}
	return types.Invalid
}

// isFloat32Type reports a float32, named or not: converting to or from one
// is the identity here while the VM rounds (C7-2).
func isFloat32Type(typ types.Type) bool { return kindOf(typ) == types.Float32 }

// nopanicLine is one ghost line emitted in a nopanic body, held until the
// file is out: the raw allow-list needs the Viper declarations it names (N1-N6).
type nopanicLine struct {
	text   string // the Viper it emitted
	who    string // the Gno spelling, for the message
	caller string // the Viper name of the function whose body holds it
	span   gnolang.Span
	raw    bool // it reached rawStmt, so it is Viper text the author wrote
}

// nopanicFileInfo: one file of the package carries the clause, and where.
type nopanicFileInfo struct {
	on    bool
	name  string
	span  gnolang.Span
	spans []gnolang.Span // every nopanic function in the file
}

// nopanicSpecBlock is an author-written ghost declaration block, with the
// nopanic function of its file (V5).
type nopanicSpecBlock struct {
	who  string
	span gnolang.Span
	line int // 1-based line of the /*@ marker
	raw  bool
	text string
}

// nopanicInlineBlock is a /*@ block written inside a nopanic body, which the
// emitted method drops; it is refused rather than lost (W6).
type nopanicInlineBlock struct {
	who  string
	span gnolang.Span
}

var rawCallRe = regexp.MustCompile(`\b([A-Za-z_][A-Za-z0-9_]*)\s*\(`)

// nopanicCallForm reads one call and nothing else: `Name(args)`. A macro
// name, an assignment, a loop or a goto does not have this shape (N1-N5).
func nopanicCallForm(text string) (name, args string, ok bool) {
	text = strings.TrimSpace(text)
	m := regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_]*)\s*\(`).FindStringSubmatch(text)
	if m == nil {
		return "", "", false
	}
	open := strings.IndexByte(text, '(')
	closeAt := matchParen(text[open:])
	if closeAt < 0 || strings.TrimSpace(text[open+closeAt+1:]) != "" {
		return "", "", false
	}
	return m[1], strings.TrimSpace(text[open+1 : open+closeAt]), true
}

// nopanicRawWords may not be an identifier in raw ghost text: each is a Viper
// statement or declaration keyword, so a line holding one is not an expression.
var nopanicRawWords = map[string]bool{
	"goto": true, "label": true, "var": true, "while": true, "if": true,
	"else": true, "elseif": true, "inhale": true, "exhale": true,
	"assume": true, "assert": true, "fold": true, "unfold": true, "new": true,
	"return": true, "method": true, "function": true, "predicate": true,
	"domain": true, "axiom": true, "field": true, "import": true,
	"define": true, "package": true, "apply": true,
}

// viperWords are the Viper keywords and operators that look like calls to a
// line regex but are not declarations (R1).
var viperWords = map[string]bool{
	"assert": true, "assume": true, "inhale": true, "exhale": true,
	"fold": true, "unfold": true, "in": true, "forall": true, "exists": true,
	"old": true, "unfolding": true, "acc": true, "label": true,
	"true": true, "false": true, "null": true, "wildcard": true,
}

func rawIdentStart(c byte) bool {
	return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func rawIdentPart(c byte) bool {
	return rawIdentStart(c) || c >= '0' && c <= '9'
}

func rawIdentOK(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" || nopanicRawWords[s] {
		return false
	}
	for i := 0; i < len(s); i++ {
		if i == 0 && !rawIdentStart(s[i]) || i > 0 && !rawIdentPart(s[i]) {
			return false
		}
	}
	return true
}

// nopanicRawExprOK checks the closed token set of raw ghost expressions: no
// statement, no assignment, no comment, balanced brackets, and `{` only as a
// quantifier trigger after `forall`/`exists` (rev5, rev6).
func nopanicRawExprOK(s string) bool {
	if strings.TrimSpace(s) == "" || strings.ContainsAny(s, "\n\r;") {
		return false
	}
	if rawComment(s) {
		return false
	}
	var toks []string
	for i := 0; i < len(s); {
		c := s[i]
		switch {
		case c == ' ' || c == '\t':
			i++
		case c == '"':
			j := i + 1
			for j < len(s) && s[j] != '"' {
				if s[j] == '\\' {
					j++
				}
				j++
			}
			if j >= len(s) {
				return false
			}
			toks = append(toks, "str")
			i = j + 1
		case c >= '0' && c <= '9':
			j := i
			for j < len(s) && s[j] >= '0' && s[j] <= '9' {
				j++
			}
			toks = append(toks, "num")
			i = j
		case rawIdentStart(c):
			j := i + 1
			for j < len(s) && rawIdentPart(s[j]) {
				j++
			}
			word := s[i:j]
			if nopanicRawWords[word] {
				return false
			}
			toks = append(toks, word)
			i = j
		default:
			op := ""
			for _, o := range []string{"==>", "<==", "<=>", "==", "!=", "<=", ">=", "&&", "||", "::", ":="} {
				if strings.HasPrefix(s[i:], o) {
					op = o
					break
				}
			}
			if op == "" {
				switch c {
				case '!', '<', '>', '+', '-', '*', '/', '\\', '%', '?', ':', '.', ',', '(', ')', '[', ']', '{', '}':
					op = string(c)
				default:
					return false
				}
			}
			if op == ":=" {
				return false
			}
			toks = append(toks, op)
			i += len(op)
		}
	}
	return rawBracketsOK(toks)
}

// rawComment reports a comment marker anywhere in raw text: a `/*` hides the
// asserts after it and a `//` hides the rest of the line (W1, W2).
func rawComment(s string) bool {
	return strings.Contains(s, "//") || strings.Contains(s, "/*") || strings.Contains(s, "*/")
}

// rawIndexBase reports whether a `[` may follow token prev: an identifier
// (indexing or a type argument), `)` or `]` -- never an expression start.
func rawIndexBase(prev string) bool {
	if prev == ")" || prev == "]" {
		return true
	}
	switch prev {
	case "", "num", "str", "forall", "exists", "in", "::", ",", "(", "[", "{", "==", "!=", "<", "<=", ">", ">=", "==>", "<==", "<=>", "&&", "||", "!", "+", "-", "*", "/", "\\", "%", "?", ":":
		return false
	}
	return true
}

// rawBracketsOK balances the brackets of one expression, admitting `[` only
// as indexing and `{` only as the trigger after a quantifier's `::`.
func rawBracketsOK(toks []string) bool {
	var stack []byte
	quant, trigger := false, false
	for i, tok := range toks {
		switch tok {
		case "forall", "exists":
			quant = true
		case "::":
			if quant {
				trigger = true
			}
		case "(":
			stack = append(stack, '(')
		case ")":
			if len(stack) == 0 || stack[len(stack)-1] != '(' {
				return false
			}
			stack = stack[:len(stack)-1]
			trigger = false
		case "[":
			prev := ""
			if i > 0 {
				prev = toks[i-1]
			}
			if !rawIndexBase(prev) {
				return false
			}
			stack = append(stack, '[')
		case "]":
			if len(stack) == 0 || stack[len(stack)-1] != '[' {
				return false
			}
			stack = stack[:len(stack)-1]
			trigger = false
		case "{":
			if !trigger {
				return false
			}
			stack = append(stack, '{')
			trigger = false
		case "}":
			if len(stack) == 0 || stack[len(stack)-1] != '{' {
				return false
			}
			stack = stack[:len(stack)-1]
			trigger = true // a further trigger may follow
		}
	}
	return len(stack) == 0
}

// nopanicRawForm parses one raw ghost line: assert E, fold E, unfold E,
// label Ident, or Name(args), and nothing else. The whole line, call args
// included, is lexed; any comment marker is refused (rev5, rev6).
func nopanicRawForm(text string) (callee string, call, ok bool) {
	t := strings.TrimSpace(text)
	if t == "" || strings.ContainsAny(t, "\r\n") || rawComment(t) {
		return "", false, false
	}
	for _, form := range []string{"assert ", "fold ", "unfold "} {
		if rest, found := strings.CutPrefix(t, form); found {
			return "", false, nopanicRawExprOK(rest)
		}
	}
	if rest, found := strings.CutPrefix(t, "label "); found {
		return "", false, rawIdentOK(rest)
	}
	// A leading form keyword with no expression is not a call to a lemma.
	for _, form := range []string{"assert", "fold", "unfold", "label"} {
		if t == form || strings.HasPrefix(t, form+"(") {
			return "", false, false
		}
	}
	name, args, ok := nopanicCallForm(t)
	if !ok || args != "" && !nopanicRawExprOK(args) {
		return "", true, false
	}
	return name, true, true
}

// rawGhostClause reports whether a body annotation reached rawStmt, so its
// text is Viper the author wrote rather than a ghost statement.
func rawGhostClause(clause string) bool {
	c := strings.TrimSpace(clause)
	if _, ok := cutSpecKW(c, "raw"); ok {
		return true
	}
	for _, kw := range []string{"after", "label", "invariant", "decreases", "fold", "unfold", "assert", "assume", "inhale", "exhale"} {
		if _, ok := cutSpecKW(c, kw); ok {
			return false
		}
	}
	return true
}

// nopanicNoteLine records one ghost line of a nopanic body (N1-N6).
func (t *translator) nopanicNoteLine(text string, raw bool, fd *gnolang.FuncDecl) {
	if fd == nil {
		return
	}
	t.nopanicLines = append(t.nopanicLines, nopanicLine{
		text: strings.TrimSpace(text), who: t.nopanicWho(), caller: t.inMethod,
		span: fd.GetSpan(), raw: raw,
	})
}

// vprDecl is one declaration read out of the emitted Viper, so the rules
// below ask the program itself rather than a line pattern (V3, V5).
type vprDecl struct {
	kind    string // method, function or define
	name    string
	head    []string
	body    string
	hasBody bool
}

var vprDeclKeywords = []string{"method", "function", "predicate", "define"}

// vprDeclHead reads `method Name(` / `function Name(` / `define Name`.
func vprDeclHead(trim string) (string, string, bool) {
	for _, k := range vprDeclKeywords {
		rest, ok := strings.CutPrefix(trim, k+" ")
		if !ok {
			continue
		}
		rest = strings.TrimSpace(rest)
		if rest == "" {
			continue
		}
		name := rest
		if i := strings.IndexAny(name, "([:{ \t"); i >= 0 {
			name = name[:i]
		}
		if name != "" {
			return k, name, true
		}
	}
	return "", "", false
}

// vprContractLine reports a clause line, whose braces are quantifier
// triggers rather than the declaration's body.
func vprContractLine(trim string) bool {
	for _, kw := range []string{"requires", "ensures", "invariant", "decreases"} {
		if trim == kw || strings.HasPrefix(trim, kw+" ") {
			return true
		}
	}
	return false
}

// vprDecls reads every method, function and define in the emitted Viper,
// with its clause lines and body. Braces are counted, so a body that opens
// on the header line and one that opens on the next both read the same.
func vprDecls(vpr string) map[string]*vprDecl {
	out := map[string]*vprDecl{}
	src := reComment.ReplaceAllString(vpr, "")
	var cur *vprDecl
	depth := 0
	inBody := false
	finish := func() {
		if cur != nil {
			out[cur.name] = cur
		}
		cur, inBody, depth = nil, false, 0
	}
	start := func(kind, name, trim string) {
		cur = &vprDecl{kind: kind, name: name}
		line := trim
		if i := strings.IndexByte(trim, '{'); i >= 0 && !vprContractLine(trim) {
			line = strings.TrimSpace(trim[:i])
		}
		cur.head = append(cur.head, line)
		if !vprContractLine(trim) && strings.Contains(trim, "{") {
			cur.hasBody = true
			cur.body = trim[strings.IndexByte(trim, '{'):]
			depth = braceDelta(trim)
			if depth <= 0 {
				finish()
				return
			}
			inBody = true
		}
	}
	for _, raw := range strings.Split(src, "\n") {
		trim := strings.TrimSpace(raw)
		if trim == "" {
			continue
		}
		if !inBody {
			if kind, name, ok := vprDeclHead(trim); ok {
				finish()
				start(kind, name, trim)
				continue
			}
			// Any other top-level declaration ends a bodiless one, so the
			// next declaration's body is not taken for this one's.
			if cur != nil && reTopDecl.MatchString(trim) {
				finish()
				continue
			}
			if cur != nil {
				if !vprContractLine(trim) && strings.Contains(trim, "{") {
					cur.hasBody = true
					cur.body = trim[strings.IndexByte(trim, '{'):]
					depth = braceDelta(trim)
					if depth > 0 {
						inBody = true
					} else {
						finish()
					}
					continue
				}
				cur.head = append(cur.head, trim)
			}
			continue
		}
		cur.body += "\n" + trim
		depth += braceDelta(trim)
		if depth <= 0 {
			finish()
		}
	}
	finish()
	return out
}

// fieldIn reports whether the identifier w appears as a whole word in s.
func fieldIn(s, w string) bool {
	for _, f := range strings.FieldsFunc(s, func(r rune) bool {
		return !(r == '_' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9')
	}) {
		if f == w {
			return true
		}
	}
	return false
}

// measure gives the decreases measure of a declaration, and whether it has
// one at all.
func (d *vprDecl) measure() (string, bool) {
	for _, line := range d.head {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), "decreases"); ok {
			return strings.TrimSpace(rest), true
		}
	}
	return "", false
}

// hasMeasure reports a decreases that can bound work: not `*`, not `_`, and
// no condition. An empty measure (one step) is a measure (V3).
func (d *vprDecl) hasMeasure() bool {
	m, ok := d.measure()
	return ok && m != "_" && m != "*" && !nopanicConditional(m)
}

// realMeasure reports a measure a recursive function can be founded on: a
// non-empty one, not `*` or `_`, with no condition (V5, N7).
func (d *vprDecl) realMeasure() bool {
	m, ok := d.measure()
	return ok && m != "" && m != "_" && m != "*" && !nopanicConditional(m)
}

// hasEnsures reports a postcondition clause, on the header or the same line.
func (d *vprDecl) hasEnsures() bool {
	for _, line := range d.head {
		if fieldIn(line, "ensures") {
			return true
		}
	}
	return false
}

// declaredCalls names the declarations a body calls, by the emitted names.
func declaredCalls(body string, decls map[string]*vprDecl) []string {
	var out []string
	seen := map[string]bool{}
	for _, m := range rawCallRe.FindAllStringSubmatch(body, -1) {
		if viperWords[m[1]] {
			continue
		}
		if _, ok := decls[m[1]]; ok && !seen[m[1]] {
			seen[m[1]] = true
			out = append(out, m[1])
		}
	}
	return out
}

// nopanicIndexBracketsOK refuses a `[` that is not indexing: `[e1, e2]` is
// Viper's inhale-exhale pair, which inhales whatever the author wrote (W3).
func nopanicIndexBracketsOK(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] != '[' {
			continue
		}
		j := i - 1
		for j >= 0 && (s[j] == ' ' || s[j] == '\t' || s[j] == '\n' || s[j] == '\r') {
			j--
		}
		if j < 0 {
			return false
		}
		if s[j] == ')' || s[j] == ']' {
			continue
		}
		if !rawIdentPart(s[j]) {
			return false
		}
		k := j
		for k >= 0 && rawIdentPart(s[k]) {
			k--
		}
		switch s[k+1 : j+1] {
		case "requires", "ensures", "invariant", "decreases", "assert", "fold", "unfold", "assume", "inhale", "exhale", "in", "then", "else":
			return false
		}
	}
	return true
}

// nopanicTextDefine names a define (a Viper macro) anywhere in text: a macro
// can expand to a statement, so an expression may not hide one (W5).
func (t *translator) nopanicTextDefine(text string) string {
	for _, w := range strings.FieldsFunc(text, func(r rune) bool {
		return !(r == '_' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9')
	}) {
		if d := t.nopanicVpr[w]; d != nil && d.kind == "define" {
			return w
		}
	}
	return ""
}

// nopanicDeclSafe checks a whole declaration -- head and body -- against what
// a nopanic body may rely on: no assumption, jump, macro, or inhale-exhale.
// Lemmas, predicates and ghost functions come from speclib (rev6 item 1).
func (t *translator) nopanicDeclSafe(d *vprDecl) bool {
	text := strings.Join(d.head, "\n") + "\n" + d.body
	if ghostKeyword(text) != "" {
		return false
	}
	if fieldIn(text, "goto") || fieldIn(text, "label") {
		return false
	}
	if !nopanicIndexBracketsOK(text) {
		return false
	}
	return t.nopanicTextDefine(text) == ""
}

// nopanicLemmaCallees reports whether a raw-called name is a Viper method
// with a body and a measure whose transitive calls hold no assumption, jump,
// macro or inhale-exhale, and names every declaration that must also verify
// (V3, V4). A translated Gno name is never a lemma: Gno calls go through N3.
func (t *translator) nopanicLemmaCallees(name string) ([]string, bool) {
	d := t.nopanicVpr[name]
	if d == nil || d.kind != "method" || !d.hasBody || !d.hasMeasure() || !t.nopanicDeclSafe(d) {
		return nil, false
	}
	if _, gno := t.gnoNames[name]; gno {
		return nil, false
	}
	var callees []string
	seen := map[string]bool{name: true}
	stack := []string{name}
	for len(stack) > 0 {
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		dd := t.nopanicVpr[n]
		if dd == nil || !t.nopanicDeclSafe(dd) {
			return nil, false
		}
		for _, c := range declaredCalls(dd.body, t.nopanicVpr) {
			if seen[c] {
				continue
			}
			seen[c] = true
			callees = append(callees, c)
			cd := t.nopanicVpr[c]
			switch cd.kind {
			case "define":
				return nil, false
			case "method":
				if !cd.hasBody || !cd.hasMeasure() {
					return nil, false
				}
			case "predicate":
				// Its body is checked where the raw line folds or unfolds it.
				continue
			case "function":
				if !cd.hasBody && !preludeFuncs[c] {
					return nil, false
				}
			}
			stack = append(stack, c)
		}
	}
	return callees, true
}

// nopanicRawDefine names a macro anywhere in raw text: a bare define name is
// as much a statement as a call is, so every identifier is checked (W5).
func (t *translator) nopanicRawDefine(text string) string { return t.nopanicTextDefine(text) }

// nopanicRawMethods checks every Viper method a raw line names, skipping the
// one the call form already checked: an expression may not call a lemma whose
// measure or body the clause has not admitted (rev5).
func (t *translator) nopanicRawMethods(l nopanicLine, skip string) {
	for _, m := range rawCallRe.FindAllStringSubmatch(l.text, -1) {
		name := m[1]
		if name == skip || viperWords[name] {
			continue
		}
		d := t.nopanicVpr[name]
		if d == nil || d.kind != "method" {
			continue
		}
		callees, ok := t.nopanicLemmaCallees(name)
		if !ok {
			t.errorf(l.span, "nopanic: raw call to %s in %s is unsupported", name, l.who)
			continue
		}
		t.nopanicEdgeFrom(l.caller, name)
		for _, c := range callees {
			t.nopanicEdgeFrom(l.caller, c)
		}
	}
}

// nopanicRawPredicates checks every predicate a raw line folds or unfolds: a
// speclib predicate must have a body, and that body passes the same check as
// a lemma's (rev6 item 1).
func (t *translator) nopanicRawPredicates(l nopanicLine) {
	for _, m := range rawCallRe.FindAllStringSubmatch(l.text, -1) {
		d := t.nopanicVpr[m[1]]
		if d == nil || d.kind != "predicate" {
			continue
		}
		if !d.hasBody || !t.nopanicDeclSafe(d) {
			t.errorf(l.span, "nopanic: raw call to %s in %s is unsupported", m[1], l.who)
		}
	}
}

// nopanicCheckRaw is the allow-list: in a nopanic body, raw text is one of
// assert E, fold E, unfold E, label Ident, or one call to a terminating,
// bodied Viper method. Everything else is refused (N1-N5, V1, rev5, rev6).
func (t *translator) nopanicCheckRaw(vpr string) {
	t.nopanicVpr = vprDecls(vpr)
	seen := map[string]bool{}
	for _, l := range t.nopanicLines {
		if strings.TrimSpace(l.text) == "" {
			continue
		}
		if !nopanicIndexBracketsOK(stripViperComments(l.text)) {
			t.errorf(l.span, "nopanic: inhale-exhale expression in %s is unsupported", l.who)
			continue
		}
		if !l.raw {
			continue
		}
		key := fmt.Sprintf("%s:%d:%s", l.who, l.span.Pos.Line, l.text)
		if seen[key] {
			continue
		}
		seen[key] = true
		name, call, ok := nopanicRawForm(l.text)
		if !ok || call && nopanicRawWords[name] {
			t.errorf(l.span, "nopanic: raw text in %s is unsupported", l.who)
			continue
		}
		if macro := t.nopanicRawDefine(l.text); macro != "" {
			t.errorf(l.span, "nopanic: raw call to %s in %s is unsupported", macro, l.who)
			continue
		}
		if !call {
			t.nopanicRawMethods(l, "")
			t.nopanicRawPredicates(l)
			continue
		}
		callees, ok := t.nopanicLemmaCallees(name)
		if !ok {
			t.errorf(l.span, "nopanic: raw call to %s in %s is unsupported", name, l.who)
			continue
		}
		t.nopanicEdgeFrom(l.caller, name)
		for _, c := range callees {
			t.nopanicEdgeFrom(l.caller, c)
		}
		t.nopanicRawMethods(l, name)
	}
}

// preludeFuncs are the tool's own functions, which a nopanic body may call in
// ghost text: an unproved postcondition of the prelude is the tool's model.
var preludeFuncs = func() map[string]bool {
	out := map[string]bool{}
	for _, m := range regexp.MustCompile(`(?m)^function (\w+)\(`).FindAllStringSubmatch(prelude, -1) {
		out[m[1]] = true
	}
	return out
}()

// functionCallees names the declarations one emitted function's body calls,
// transitively (V4).
func (t *translator) functionCallees(name string) []string {
	var out []string
	seen := map[string]bool{name: true}
	stack := []string{name}
	for len(stack) > 0 {
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		d := t.nopanicVpr[n]
		if d == nil {
			continue
		}
		for _, c := range declaredCalls(d.body, t.nopanicVpr) {
			if seen[c] {
				continue
			}
			seen[c] = true
			out = append(out, c)
			stack = append(stack, c)
		}
	}
	return out
}

func recursiveCalls(calls map[string][]string, name string) bool {
	seen := map[string]bool{name: true}
	stack := append([]string{}, calls[name]...)
	for len(stack) > 0 {
		g := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if g == name {
			return true
		}
		if !seen[g] {
			seen[g] = true
			stack = append(stack, calls[g]...)
		}
	}
	return false
}

// nopanicUnproved names the user pure functions whose postcondition nothing
// checks: a bodiless one with an ensures (an axiom), or a recursive one with
// no real measure (partial correctness only). The prelude is exempt (N6).
func (t *translator) nopanicUnproved() map[string]bool {
	out := map[string]bool{}
	calls := map[string][]string{}
	for name, d := range t.nopanicVpr {
		if d.kind != "function" {
			continue
		}
		calls[name] = declaredCalls(d.body, t.nopanicVpr)
	}
	gen := t.generatedExempt()
	for name, d := range t.nopanicVpr {
		if d.kind != "function" || preludeFuncs[name] || t.ghostExempt[name] || gen[name] {
			continue
		}
		if !d.hasBody && d.hasEnsures() {
			out[name] = true
		}
		if d.hasBody && recursiveCalls(calls, name) && !d.realMeasure() {
			out[name] = true
		}
	}
	return out
}

// nopanicCheckGhost refuses ghost text that calls a pure function whose
// postcondition nothing checks (N6), and records every ghost function a
// nopanic body uses as a callee the fixpoint must see verified (V4).
func (t *translator) nopanicCheckGhost(vpr string) {
	bad := t.nopanicUnproved()
	seen := map[string]bool{}
	for _, l := range t.nopanicLines {
		for _, m := range rawCallRe.FindAllStringSubmatch(l.text, -1) {
			name := m[1]
			if viperWords[name] {
				continue
			}
			d := t.nopanicVpr[name]
			if d == nil || d.kind != "function" || preludeFuncs[name] {
				continue
			}
			t.nopanicEdgeFrom(l.caller, name)
			for _, c := range t.functionCallees(name) {
				t.nopanicEdgeFrom(l.caller, c)
			}
			if !bad[name] {
				continue
			}
			key := fmt.Sprintf("%s:%d:%s", l.who, l.span.Pos.Line, name)
			if !seen[key] {
				seen[key] = true
				t.errorf(l.span, "nopanic: call to %s in %s is unsupported", name, l.who)
			}
			break
		}
	}
}

// hasViperDecl reports whether an author block declares anything Viper knows:
// a lemma, predicate, function, macro, domain, axiom or field (rev6 item 1).
func hasViperDecl(text string) bool {
	for _, line := range strings.Split(text, "\n") {
		trim := strings.TrimSpace(line)
		if trim == "" || strings.HasPrefix(trim, "//") {
			continue
		}
		word := trim
		if i := strings.IndexAny(word, " \t(:"); i >= 0 {
			word = word[:i]
		}
		switch word {
		case "method", "predicate", "function", "define", "domain", "axiom", "field", "adt", "import":
			return true
		}
	}
	return false
}

// rawMarkerLine reports a line written as raw Viper: `// @ raw ...` or the
// start of a `/*@raw` block.
func rawMarkerLine(trim string) bool {
	if strings.HasPrefix(trim, "/*@raw") {
		return true
	}
	rest, ok := strings.CutPrefix(trim, "// @")
	if !ok {
		return false
	}
	rest = strings.TrimSpace(rest)
	return rest == "raw" || strings.HasPrefix(rest, "raw ")
}

// nopanicRawScan refuses raw text anywhere in a package that carries the
// clause, except the grammar lines inside a nopanic body (N2). Contracts,
// bodies and file-level text are all covered, including functions whose
// bodies are not translated, where no ghost statement would see the line.
func (t *translator) nopanicRawScan(files []*gnolang.FileNode, srcs [][]string) {
	if !t.nopanicPkg() {
		return
	}
	seen := map[string]bool{}
	for i := range files {
		owner := map[int]*gnolang.FuncDecl{}
		npBody := map[int]bool{}
		for _, d := range files[i].Decls {
			fd, ok := d.(*gnolang.FuncDecl)
			if !ok {
				continue
			}
			sp := fd.GetSpan()
			np := false
			for _, x := range t.nopanicFiles[i].spans {
				if x.Pos.Line == sp.Pos.Line {
					np = true
					break
				}
			}
			for ln := sp.Pos.Line; ln <= sp.End.Line && ln <= len(srcs[i]); ln++ {
				if np {
					npBody[ln] = true
				} else if owner[ln] == nil {
					owner[ln] = fd
				}
			}
			// The annotation block immediately above a function is its
			// contract: those lines belong to it too.
			for _, at := range annotationLines(srcs[i], sp.Pos.Line) {
				if owner[at+1] == nil {
					owner[at+1] = fd
				}
			}
		}
		for ln, text := range srcs[i] {
			line := ln + 1
			if npBody[line] || !rawMarkerLine(strings.TrimSpace(text)) {
				continue
			}
			who, span := "", lineSpan(line)
			if fd := owner[line]; fd != nil {
				who = gnoDisplayName(fd)
			} else if n, _, ok := t.nopanicPkgClause(); ok {
				who = n
			}
			if who == "" || seen[who] {
				continue
			}
			seen[who] = true
			t.errorf(span, "nopanic: raw text in %s is unsupported", who)
		}
	}
}

// nopanicPkgClause names the first nopanic function of the package, if any:
// the author-spec and module rules are package-wide, not file-wide (H2, H3).
func (t *translator) nopanicPkgClause() (string, gnolang.Span, bool) {
	for _, f := range t.nopanicFiles {
		if f.on {
			return f.name, f.span, true
		}
	}
	return "", gnolang.Span{}, false
}

// nopanicCheckSpec refuses author-written Viper declarations in a file that
// carries the clause, and a /*@ block written inside a nopanic body: lemmas,
// predicates and ghost functions must come from speclib or the encoding (V5,
// rev6 item 1). What the body names is checked where it names it.
func (t *translator) nopanicCheckSpec() {
	for _, b := range t.nopanicInline {
		t.errorf(b.span, "nopanic: raw text in %s is unsupported", b.who)
	}
	refused := false
	for _, b := range t.nopanicSpec {
		if (hasViperDecl(b.text) || len(vprDecls(b.text)) > 0) && !refused {
			t.errorf(b.span, "nopanic: Viper declarations in a file with nopanic functions are unsupported")
			refused = true
		}
	}
}

// noteNopanicRequires records the requires the tool generated for one proved
// function: the author's own clauses are the ones it did not write (N7).
func (t *translator) noteNopanicRequires(fd *gnolang.FuncDecl, author, contract []string) {
	own := map[string]bool{}
	for _, c := range author {
		if c = strings.TrimSpace(c); strings.HasPrefix(c, "requires ") {
			own[c] = true
		}
	}
	var gen []string
	for _, c := range contract {
		if c = strings.TrimSpace(c); strings.HasPrefix(c, "requires ") && !own[c] {
			gen = append(gen, c)
		}
	}
	t.nopanicReq[t.declName(fd)] = gen
}

// nopanicGuardClause guards one inferred clause by its pointer: the inferred
// permission is a hidden ticket, so it holds only where the pointer is (F1).
func (t *translator) nopanicGuardClause(clause string, fd *gnolang.FuncDecl) string {
	kw, rest, ok := strings.Cut(strings.TrimSpace(clause), " ")
	if !ok || (kw != "requires" && kw != "ensures") {
		return clause
	}
	var names []string
	for _, m := range accNameRe.FindAllStringSubmatch(rest, -1) {
		names = append(names, m[1])
	}
	if len(names) == 0 {
		return clause
	}
	root, same := names[0], true
	for _, n := range names {
		if n != root {
			same = false
			break
		}
	}
	if !same {
		t.nopanicRefuse(fd.GetSpan(), "generated access to "+root)
		return clause
	}
	return kw + " " + root + " != null ==> (" + strings.TrimSpace(rest) + ")"
}

// nopanicSmokeVerified asks whether the encoding proves false by itself: a
// method asserting false is added to the emitted file and run (challenge6).
func (t *translator) nopanicSmokeVerified(target, z3dir, vpr string) bool {
	if !t.nopanicPkg() {
		return false
	}
	path := strings.TrimSuffix(target, ".vpr") + ".smoke.vpr"
	text := vpr + "\nmethod __nopanic_smoke() {\n  assert false\n}\n"
	if err := writeVpr(path, []byte(text)); err != nil {
		fmt.Fprintf(os.Stderr, "gnoprove: %v\n", err)
		return true // unchecked, so claim nothing
	}
	defer os.Remove(path)
	return backendVerified(backendRun(path, z3dir))
}

// blankCanon is v of type typ with every blank `_` field zeroed, nested ones
// too: a map keys on it as the VM keys on the value without blanks (A163).
// ok is false for a shape it cannot rebuild; the caller refuses.
func (t *translator) blankCanon(typ types.Type, v string) (string, bool) {
	if !hasBlankField(typ) {
		return v, true
	}
	switch u := nonNil(typ).Underlying().(type) {
	case *types.Array:
		n := int(u.Len())
		if n > 64 || t.viperOf(typ) != "Seq["+t.viperOf(u.Elem())+"]" {
			return "", false
		}
		parts := make([]string, n)
		for i := range parts {
			p, ok := t.blankCanon(u.Elem(), fmt.Sprintf("%s[%d]", v, i))
			if !ok {
				return "", false
			}
			parts[i] = p
		}
		if n == 0 {
			return v, true
		}
		return "Seq(" + strings.Join(parts, ", ") + ")", true
	case *types.Struct:
		adt := t.adtFor(typ)
		if adt == "" || t.viperOf(typ) != adt {
			return "", false
		}
		owner := strings.TrimSuffix(adt, "_v")
		fields := t.fields[owner]
		if len(fields) != u.NumFields() {
			return "", false
		}
		parts := make([]string, len(fields))
		for i, f := range fields {
			ft := u.Field(i).Type()
			switch {
			case u.Field(i).Name() == "_":
				parts[i] = t.fieldZero(f)
			case hasBlankField(ft) && f.viper != t.viperOf(ft):
				return "", false // held as a Ref: no value to rebuild
			default:
				parts[i], _ = t.blankCanon(ft, fmt.Sprintf("%s.%s", v, destructor(owner, f.name)))
			}
			if parts[i] == "" {
				return "", false
			}
		}
		return fmt.Sprintf("%s(%s)", ctorName(owner), strings.Join(parts, ", ")), true
	}
	return "", false
}

// mapKey is a map's key as the model indexes it: blanks erased (A163). A key
// it cannot rebuild is refused, never keyed on Viper's whole value.
func (t *translator) mapKey(mapType types.Type, k string, span gnolang.Span) (string, bool) {
	m, ok := nonNil(mapType).Underlying().(*types.Map)
	if !ok {
		return k, true
	}
	c, ok := t.blankCanon(m.Key(), k)
	if !ok || len(c) > 20000 {
		t.errorf(span, "a map key holding a blank field is unsupported here: the key cannot be rebuilt without it")
		return "", false
	}
	return c, true
}

// nopanicIfInfo is one function's `nopanic if C` line: C as written, whether
// a second nopanic line sits in the block, and whether the function is pure.
type nopanicIfInfo struct {
	cond      string
	isIf, dup bool
	pure      bool
}

// npcVar is the method-local entry snapshot of C.
const npcVar = "npc_entry"

// npifForbids says what C uses that an entry condition may not, or "".
func npifForbids(c string) string {
	p := readPromise(c)
	switch {
	case !p.read:
		return "a condition that is not one expression"
	case len(p.bound) > 0:
		return "a quantifier"
	case p.names["CurrentRealm"] || p.names["PreviousRealm"] || p.fields["CurrentRealm"] || p.fields["PreviousRealm"]:
		return "a realm value"
	}
	for n := range p.names {
		if base := strings.TrimRight(n, "0123456789"); base == "result" || base == "res" && n != base {
			return "a result"
		}
	}
	what := ""
	_ = visitPromise(c, func(n ast.Node, _ map[string]bool) bool { // read above
		if call, ok := n.(*ast.CallExpr); ok {
			if id, ok := ast.Unparen(call.Fun).(*ast.Ident); ok {
				switch id.Name {
				case "old", "oldAt":
					what = "old(...)"
				case "acc", "accAll", "reads", "readsAll", "owns", "ownsAll", "Tree":
					what = "a permission (" + id.Name + ")"
				case "unfolding":
					what = "unfolding"
				}
			}
		}
		return what == ""
	})
	return what
}

// nopanicIfDecl checks a `nopanic if C` line against what C may say and
// records C; a refused one drops F from the nopanic set, so it is never
// listed without its condition.
func (t *translator) nopanicIfDecl(fd *gnolang.FuncDecl, info nopanicIfInfo) {
	name := t.declName(fd)
	what := ""
	c := info.cond
	switch {
	case info.dup:
		what = "a second nopanic line"
	case info.pure:
		what = "a pure function"
	case c == "":
		what = "an empty condition"
	case strings.HasPrefix(c, "raw "):
		what = "raw"
	case t.npifNamesRealm(fd, c):
		what = "a realm value"
	default:
		what = npifForbids(c)
	}
	if what != "" {
		t.errorf(fd.GetSpan(), "nopanic if: %s in %s is unsupported", what, gnoDisplayName(fd))
		delete(t.nopanic, name)
		if f := t.funcObject(fd); f != nil {
			delete(t.nopanicObjs, foreignObjKey(f))
		}
		return
	}
	t.nopanicCond[name] = oneBlank(c)
}

// npifNamesRealm reports whether C names a realm-typed receiver or parameter.
func (t *translator) npifNamesRealm(fd *gnolang.FuncDecl, c string) bool {
	fields := append([]gnolang.FieldTypeExpr(nil), fd.Type.Params...)
	if fd.IsMethod {
		fields = append(fields, fd.Recv)
	}
	for _, f := range fields {
		if f.Name == "" || f.Name == "_" || strings.TrimPrefix(gnoTypeString(f.Type), "*") != "realm" {
			continue
		}
		if readPromise(c).names[string(f.Name)] {
			return true
		}
	}
	return false
}

// nopanicIfEmit translates C for F: it returns `function npif_F(params): Bool`
// under F's requires, and sets the snapshot the body's rows read. A failure
// inside npif_F or a function C calls drops F (T293 C1).
func (t *translator) nopanicIfEmit(fd *gnolang.FuncDecl, cond string, sc *specScope, params, contract []string) (decl, snap string) {
	bad := ""
	_ = visitPromise(cond, func(n ast.Node, _ map[string]bool) bool { // read by nopanicIfDecl
		if call, ok := n.(*ast.CallExpr); ok && bad == "" {
			id, ok := ast.Unparen(call.Fun).(*ast.Ident)
			if !ok || !slices.Contains([]string{"len", "cap", "min", "max", "implies"}, id.Name) && !t.pure[ident(id.Name)] && !t.pure[id.Name] {
				bad = types.ExprString(call.Fun)
			}
		}
		return true
	})
	if bad != "" {
		t.errorf(fd.GetSpan(), "nopanic if: a call to %s in %s is unsupported", bad, gnoDisplayName(fd))
		return "", ""
	}
	t.specWrap = true // C is Gno, evaluated at entry: its arithmetic wraps
	out, ok := strings.CutPrefix(strings.TrimSpace(t.specClause("requires "+cond, sc, fd)), "requires ")
	t.specWrap = false
	if !ok || strings.TrimSpace(out) == "" {
		t.errorf(fd.GetSpan(), "nopanic if: the condition in %s does not translate", gnoDisplayName(fd))
		return "", ""
	}
	fname := "npif_" + t.inMethod
	var b strings.Builder
	fmt.Fprintf(&b, "\nfunction %s(%s): Bool\n", fname, strings.Join(params, ", "))
	for _, c := range orderContract(contract) {
		for _, l := range strings.Split(c, "\n") {
			if l = strings.TrimSpace(l); strings.HasPrefix(l, "requires ") {
				fmt.Fprintf(&b, "  %s\n", l)
			}
		}
	}
	fmt.Fprintf(&b, "{\n  %s\n}\n", strings.TrimSpace(out))
	var args []string
	for _, p := range params {
		n, _, _ := strings.Cut(p, ":")
		args = append(args, strings.TrimSpace(n))
	}
	t.nopanicEdge(fname)
	for _, m := range regexp.MustCompile(`\b([A-Za-z_][A-Za-z0-9_$]*)\(`).FindAllStringSubmatch(out, -1) {
		t.nopanicEdge(m[1])
	}
	t.npc = npcVar
	t.locals[npcVar] = true
	t.types[npcVar] = "Bool"
	snap = fmt.Sprintf("  var %s: Bool\n  %s := %s(%s)\n", npcVar, npcVar, fname, strings.Join(args, ", "))
	return b.String(), snap
}

// npifCallee names a conditional nopanic callee as Gno writes it, else "".
func (t *translator) npifCallee(call *gnolang.CallExpr) string {
	switch fn := call.Func.(type) {
	case *gnolang.NameExpr:
		if _, ok := t.nopanicCond[ident(string(fn.Name))]; ok && !t.ti.isBuiltin(fn.GetSpan()) {
			return string(fn.Name)
		}
	case *gnolang.SelectorExpr:
		if m := t.ti.methodOf(fn.GetSpan(), string(fn.Sel)); m != nil {
			if sig, _ := m.Type().(*types.Signature); sig != nil && sig.Recv() != nil {
				if recv := t.typeNameOf(sig.Recv().Type()); recv != "" {
					if _, ok := t.nopanicCond[methodName(recv, string(fn.Sel))]; ok {
						return string(fn.Sel)
					}
				}
			}
		}
	default:
		unlisted(fn, 0) // no name, so nopanicCallee refuses it
	}
	return ""
}

// npifCallAssert makes a nopanic caller prove a conditional callee's C on the
// call's own argument values and the state the call runs in (T293 C4); never
// deduplicated, since the state may differ between equal-looking calls.
func (t *translator) npifCallAssert(call *gnolang.CallExpr, name string, args []string, pre *[]string, indent string) {
	if pre == nil || !t.nopanicOn() {
		return
	}
	if _, ok := t.nopanicCond[name]; !ok && t.stubFlag[name] == "" {
		return
	}
	cond := fmt.Sprintf("npif_%s(%s)", name, strings.Join(args, ", "))
	guards := t.guardConds
	if t.npc != "" {
		guards = append([]string{t.npc}, guards...)
	}
	if len(args) > 0 && t.valueTreeRecv(call) {
		guards = append(append([]string{}, guards...), args[0]+" != null")
	}
	if len(guards) > 0 {
		cond = "(" + strings.Join(guards, " && ") + ") ==> " + cond
	}
	t.nopanicEdge("npif_" + name)
	*pre = append(*pre, fmt.Sprintf("%sassert %s // nopanic: callee condition", indent, cond))
}

// valueTreeRecv reports a call to a *avl.Tree method on a struct field or
// package variable declared as the value avl.Tree: Go takes its address,
// which is never nil (oracle avl_map, avl). An embedded tree gets no fact.
func (t *translator) valueTreeRecv(call *gnolang.CallExpr) bool {
	sel, ok := call.Func.(*gnolang.SelectorExpr)
	if !ok || t.ti == nil || t.ti.isPackage(sel.X.GetSpan()) || len(t.ti.embedPath(sel.GetSpan(), string(sel.Sel))) > 0 {
		return false
	}
	m := t.ti.methodOf(sel.GetSpan(), string(sel.Sel))
	if m == nil {
		return false
	}
	s, _ := m.Type().(*types.Signature)
	if s == nil || s.Recv() == nil {
		return false
	}
	if p, isPtr := s.Recv().Type().(*types.Pointer); !isPtr || !isValueAvlTree(p.Elem()) {
		return false
	}
	if !isValueAvlTree(t.ti.at(sel.X.GetSpan())) {
		return false
	}
	switch x := sel.X.(type) {
	case *gnolang.NameExpr:
		v, _ := t.ti.objectAt(x.GetSpan()).(*types.Var)
		return v != nil && v.Pkg() != nil && v.Parent() == v.Pkg().Scope() && isValueAvlTree(v.Type())
	case *gnolang.SelectorExpr:
		if t.ti.pkg == nil || t.ti.isPackage(x.X.GetSpan()) {
			return false
		}
		owner := nonNil(t.ti.at(x.X.GetSpan()))
		obj, idx, _ := types.LookupFieldOrMethod(owner, true, t.ti.pkg, string(x.Sel))
		v, _ := obj.(*types.Var)
		return v != nil && v.IsField() && len(idx) == 1 && isValueAvlTree(v.Type())
	default:
		unlisted(x, 0) // false: no fact about it is used
	}
	return false
}

// isValueAvlTree: typ is avl.Tree itself, not a pointer to it.
func isValueAvlTree(typ types.Type) bool {
	if typ == nil {
		return false
	}
	_, ptr := typ.(*types.Pointer)
	return !ptr && isAvlTree(typ)
}
