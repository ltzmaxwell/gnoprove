package main

// Calls that name no function: through a variable, or a method of an
// interface. Such a call asserts nothing its callee requires.

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
)

// apartMark stands before what a function's tickets take for apart.
const apartMark = "(apart)"

// refuseOwedUnnamed refuses each function of owed, those with a requires beyond
// permission, that code in this run may call without naming it.
func (t *translator) refuseOwedUnnamed(owed []certRequire) {
	if t.ti == nil || t.ti.goFset == nil {
		return
	}
	for _, who := range slices.Sorted(maps.Keys(t.apart)) {
		owed = append(owed, certRequire{Func: who, Clause: apartMark + t.apart[who]})
	}
	if len(owed) == 0 {
		return
	}
	ix := t.ti.codeIndexOf()
	ran := t.interfaceCalls()
	done := map[string]bool{}
	for _, r := range owed {
		for fn, u := range ix.decls {
			fd, ok := u.node.(*ast.FuncDecl)
			if !ok || fn.Pkg() != t.ti.pkg || astDisplayName(fd) != r.Func || done[r.Func] {
				continue
			}
			how, sorted := ran[fn].how, ran[fn].sorted
			// An owned(p) the tool found itself is asked at each call of the value.
			if (how == "" || sorted) && ix.handed[t.viperNameOf(fn)] && !slices.Contains(t.ownedReq[r.Func], r.Clause) {
				how, sorted = "it is used as a value", false
			}
			what, apart := strings.CutPrefix(r.Clause, apartMark)
			if how == "" || !apart && t.owedAnyway(fd, r.Clause) || sorted && t.sortKeeps(fn, fd, r.Clause) {
				continue
			}
			done[r.Func] = true
			p := t.ti.goFset.Position(fd.Pos())
			at := gnolang.Pos{Line: p.Line, Column: p.Column}
			if apart {
				t.errorf(gnolang.Span{Pos: at, End: at}, "unsupported: the tickets %s asks for hold together only where %s, and %s, where no call checks that: call it by name there, or ask for less", r.Func, what, how)
				continue
			}
			t.errorf(gnolang.Span{Pos: at, End: at}, "unsupported: %s requires %s, and %s, where no call checks that: test it inside the function instead, and ask for its tickets where it holds", r.Func, r.Clause, how)
		}
	}
}

// refuseOwedStarts refuses a package variable's first value that calls a
// function with a requires: no method holds that call, so nothing checks it.
func (t *translator) refuseOwedStarts(paths []string) {
	if t.ti == nil || t.ti.goInfo == nil {
		return
	}
	owes := owedClauses(paths)
	ix := t.ti.codeIndexOf()
	for _, f := range t.ti.goFiles {
		if !slices.ContainsFunc(paths, func(p string) bool {
			return filepath.Base(p) == filepath.Base(t.ti.goFset.Position(f.Pos()).Filename)
		}) {
			continue
		}
		for _, d := range f.Decls {
			g, ok := d.(*ast.GenDecl)
			if !ok || g.Tok != token.VAR {
				continue
			}
			ast.Inspect(g, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				id, _ := ast.Unparen(call.Fun).(*ast.Ident)
				if sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr); ok {
					id = sel.Sel
				}
				if id == nil {
					return true
				}
				fn, _ := t.ti.objectOf(id).(*types.Func)
				if fn == nil || fn.Pkg() != t.ti.pkg || ix.decls[fn] == nil {
					return true
				}
				if r := owes[astDisplayName(ix.decls[fn].node.(*ast.FuncDecl))]; r != "" {
					p := t.ti.goFset.Position(call.Pos())
					at := gnolang.Pos{Line: p.Line, Column: p.Column}
					t.errorf(gnolang.Span{Pos: at, End: at}, "unsupported: a package variable's first value calls %s, which requires %s, and no call checks that there: give the variable its value in init()", fn.Name(), r)
				}
				return true
			})
		}
	}
}

// owedClauses is a requires of each function the files at paths give one.
func owedClauses(paths []string) map[string]string {
	owes := map[string]string{}
	for _, path := range append(slices.Clone(paths), splitSpecList(sidecarSpecFlag)...) {
		src, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		src = normalizeSpecCommentPrefix(src)
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, path, src, parser.SkipObjectResolution)
		if err != nil {
			continue
		}
		lines := strings.Split(string(src), "\n")
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok {
				continue
			}
			for _, c := range authorClauses(lines, fset.Position(fd.Pos()).Line) {
				if raw, ok := cutSpecKW(c, "raw"); ok {
					c = raw
				}
				for _, kw := range []string{"requires", "preserves"} {
					if r, ok := cutSpecKW(c, kw); ok {
						owes[astDisplayName(fd)] = r
					}
				}
			}
		}
	}
	return owes
}

// refuseRuledStarts refuses a package variable's first value that runs, or hands
// a library, code of ours that takes a rule as given: init() makes it true later.
func (t *translator) refuseRuledStarts(paths []string) {
	if t.ti == nil || t.ti.goInfo == nil || len(t.takesRule) == 0 {
		return
	}
	r := startRun{t, t.ti.goInfo, t.ti.codeIndexOf(), owedClauses(paths)}
	info := r.info
	for _, f := range t.ti.goFiles {
		if !slices.ContainsFunc(paths, func(p string) bool {
			return filepath.Base(p) == filepath.Base(t.ti.goFset.Position(f.Pos()).Filename)
		}) {
			continue
		}
		for _, d := range f.Decls {
			g, ok := d.(*ast.GenDecl)
			if !ok || g.Tok != token.VAR {
				continue
			}
			ast.Inspect(g, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok || info.Types[call.Fun].IsType() || info.Types[call.Fun].IsBuiltin() {
					return true
				}
				fn := namedFunc(info, call.Fun)
				seen := map[*ast.FuncDecl]bool{}
				if fn != nil && !openMethod(fn) && (fn.Pkg() == t.ti.pkg && !r.ruled(fn, seen) || fn.Pkg() != t.ti.pkg && !r.gives(call, seen)) {
					return true
				}
				p := t.ti.goFset.Position(call.Pos())
				at := gnolang.Pos{Line: p.Line, Column: p.Column}
				t.errorf(gnolang.Span{Pos: at, End: at}, "unsupported: a package variable's first value calls %s, which takes a rule of this package as given or may run code that does, and no rule holds there yet: give the variable its value in init()", types.ExprString(call.Fun))
				return true
			})
		}
	}
}

// startRun tells what a first value may run before any rule holds.
type startRun struct {
	t    *translator
	info *types.Info
	ix   *codeIndex
	owes map[string]string // what a function of ours requires
}

// ruled: fn is ours and may take a rule as given. One that promises nothing and
// is sealed cannot tell whether the rule holds.
func (r startRun) ruled(fn *types.Func, seen map[*ast.FuncDecl]bool) bool {
	at := r.ix.decls[fn.Origin()]
	if fn.Pkg() != r.t.ti.pkg || at == nil {
		return false
	}
	promises, takes := r.t.takesRule[astDisplayName(at.node.(*ast.FuncDecl))]
	return promises || takes && !r.sealed(at.node.(*ast.FuncDecl), seen)
}

// gives: call hands a library a value of a type of ours with a method that
// takes a rule, or a value that may hide one.
func (r startRun) gives(call *ast.CallExpr, seen map[*ast.FuncDecl]bool) bool {
	given := slices.Clone(call.Args)
	if sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr); ok && r.info.Selections[sel] != nil {
		given = append(given, sel.X)
	}
	hands := func(h types.Type) bool {
		if n, ok := types.Unalias(h).(*types.Named); ok && n.Obj().Pkg() == r.t.ti.pkg {
			for m := range types.NewMethodSet(types.NewPointer(n)).Methods() {
				if fn, _ := m.Obj().(*types.Func); fn != nil && r.ruled(fn, seen) {
					return true
				}
			}
		}
		return mayBeCode(h) && !isRealmType(h) && !isVMSealedInterface(h)
	}
	return slices.ContainsFunc(given, func(a ast.Expr) bool {
		tv := r.info.Types[a]
		return tv.Type != nil && !tv.IsNil() && typeReaches(tv.Type, nil, hands)
	})
}

// sealed: fd names no package variable, states nothing in its body, and runs
// only builtins, library code that gets nothing of ours to run, and functions
// like itself that require nothing: a rule could be what shows a requires.
func (r startRun) sealed(fd *ast.FuncDecl, seen map[*ast.FuncDecl]bool) bool {
	if seen[fd] {
		return true
	}
	seen[fd] = true
	if promises := r.t.takesRule[astDisplayName(fd)]; promises || fd.Body == nil || len(r.t.ti.rulesIn(fd.Body)) > 0 {
		return false
	}
	ok := true
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.Ident:
			v, _ := r.info.Uses[x].(*types.Var)
			ok = ok && (v == nil || !packageVar(v))
		case *ast.CallExpr:
			if r.info.Types[x.Fun].IsType() || r.info.Types[x.Fun].IsBuiltin() {
				ok = ok && len(r.t.ti.printed(x)) == 0 // a print may run an Error method of ours
				return ok
			}
			fn := staticCallee(r.info, x)
			switch {
			case !ok || fn == nil:
				ok = false
			case fn.Pkg() != r.t.ti.pkg:
				ok = !r.gives(x, seen)
			default:
				at := r.ix.decls[fn.Origin()]
				ok = at != nil && r.owes[astDisplayName(at.node.(*ast.FuncDecl))] == "" && r.sealed(at.node.(*ast.FuncDecl), seen)
			}
		default:
			unlisted(n, kRuns) // only a call runs code, only a name reads a variable
		}
		return ok
	})
	return ok
}

// owedAnyway: a call that breaks clause gets nowhere, for fd panics on it first.
// What a ticket says beside itself is in owed on its own.
func (t *translator) owedAnyway(fd *ast.FuncDecl, clause string) bool {
	for _, conj := range splitClauseAt(clause, "&&") {
		if conditionalTop(clause) {
			conj = clause
		}
		conj = stripParens(conj)
		if i := indexTopLevel(conj, "==>"); i >= 0 {
			when := stripParens(conj[:i])
			conj = stripParens(conj[i+3:])
			if p, ok := strings.CutSuffix(conj, " != nil"); ok && reIdent.FindString(when) == when &&
				t.panicsFirst(fd, ticketFact{path: p, through: true, when: when}) {
				continue
			}
		} else if p, ok := strings.CutSuffix(conj, " != nil"); ok && t.panicsFirst(fd, ticketFact{path: p, through: true}) {
			continue
		} else if s, ok := strings.CutPrefix(conj, "len("); ok && strings.HasSuffix(s, ") > 0") &&
			t.panicsFirst(fd, ticketFact{path: strings.TrimSuffix(s, ") > 0") + "[0]"}) {
			continue
		}
		if !t.ticketsOnly(conj) {
			return false
		}
	}
	return true
}

// declNamed is the declaration of this package shown as name, or nil.
func (t *translator) declNamed(name string) *ast.FuncDecl {
	if t.ti == nil || t.ti.goFset == nil {
		return nil
	}
	for fn, u := range t.ti.codeIndexOf().decls {
		if fd, ok := u.node.(*ast.FuncDecl); ok && fn.Pkg() == t.ti.pkg && astDisplayName(fd) == name {
			return fd
		}
	}
	return nil
}

// viperNameOf is the name fn, declared in this package, is emitted under.
func (t *translator) viperNameOf(fn *types.Func) string {
	if r := fn.Type().(*types.Signature).Recv(); r != nil {
		return methodName(t.typeNameOf(r.Type()), fn.Name())
	}
	return ident(fn.Name())
}

// sortKeeps: package sort calls Less and Swap with places below what Len
// said, so a clause that asks 0 <= i && i < len(s) of them, of the very list
// whose length Len returns, holds. Only a length in the receiver's own copy stays.
func (t *translator) sortKeeps(fn *types.Func, fd *ast.FuncDecl, clause string) bool {
	sig := fn.Type().(*types.Signature)
	if conditionalTop(clause) || isPointer(sig.Recv().Type()) || len(fd.Recv.List[0].Names) == 0 || !t.sortsWithOwnLen(fn) {
		return false
	}
	length := ""
	for o, u := range t.ti.codeIndexOf().decls {
		r := o.Type().(*types.Signature).Recv()
		if o.Name() != "Len" || r == nil || !types.Identical(r.Type(), sig.Recv().Type()) || len(u.body.List) != 1 {
			continue
		}
		if ret, ok := u.body.List[0].(*ast.ReturnStmt); ok && len(ret.Results) == 1 {
			if path, ok := t.lengthInside(ret.Results[0], u.sig.Recv()); ok {
				length = "len(" + fd.Recv.List[0].Names[0].Name + path + ")"
			}
		}
	}
	kept := map[string]bool{}
	for i := range sig.Params().Len() {
		p := sig.Params().At(i).Name()
		kept["0 <= "+p], kept[p+" >= 0"], kept[p+" < "+length] = true, true, length != ""
	}
	for _, conj := range splitClauseAt(clause, "&&") {
		if conj = stripParens(conj); !kept[conj] && !t.ticketsOnly(conj) && !t.owedAnyway(fd, conj) {
			return false
		}
	}
	return true
}

// lengthInside: e is len(r.a.b) of the receiver r, with no pointer on the way
// and no map at the end, and path is .a.b.
func (t *translator) lengthInside(e ast.Expr, r *types.Var) (path string, ok bool) {
	call, isCall := ast.Unparen(e).(*ast.CallExpr)
	if !isCall || t.ti.builtinAST(call.Fun) != "len" || t.ti.direct(call.Args[0]) != types.Object(r) {
		return "", false
	}
	switch u := typeUnder(t.ti.typeOfAST(call.Args[0])).(type) {
	case *types.Slice, *types.Array:
	case *types.Basic:
		if u.Info()&types.IsString == 0 {
			return "", false
		}
	default:
		return "", false
	}
	for at := ast.Unparen(call.Args[0]); ; {
		sel, isSel := at.(*ast.SelectorExpr)
		if !isSel {
			_, isName := at.(*ast.Ident)
			return path, isName
		}
		at, path = ast.Unparen(sel.X), "."+sel.Sel.Name+path
	}
}

// sortsWithOwnLen: no type has fn, a method of its embedded part, beside a Len
// from elsewhere. Then the Len that package sort asks is the one next to fn.
func (t *translator) sortsWithOwnLen(fn *types.Func) bool {
	mixed := func(typ types.Type) bool {
		if st, ok := typeUnder(typ).(*types.Struct); !ok || st.NumFields() == 0 {
			return false
		}
		o, at, _ := types.LookupFieldOrMethod(typ, true, fn.Pkg(), fn.Name())
		_, atLen, _ := types.LookupFieldOrMethod(typ, true, fn.Pkg(), "Len")
		_, method := o.(*types.Func)
		return method && len(at) > 1 && len(atLen) > 0 && !slices.Equal(at[:len(at)-1], atLen[:len(atLen)-1])
	}
	for _, typ := range t.ti.codeIndexOf().withMethods() {
		if mixed(typ) {
			return false
		}
	}
	for _, tv := range t.ti.goInfo.Types {
		if tv.Type != nil && mixed(tv.Type) {
			return false
		}
	}
	return true
}

// mayRun is how code runs a method through an interface; sorted when only
// package sort does.
type mayRun struct {
	how    string
	sorted bool
}

// interfaceCalls is each method of this package that its own code may run
// through an interface, by itself or by a library it goes into, and how.
func (t *translator) interfaceCalls() map[*types.Func]mayRun {
	ix, out, seen := t.ti.codeIndexOf(), map[*types.Func]mayRun{}, map[types.Object]bool{}
	type part struct {
		body   ast.Node
		sorted bool
	}
	var work []part
	for _, u := range ix.own {
		work = append(work, part{u.body, false})
	}
	enter := func(fn *types.Func) {
		// Another realm calls as an outsider does, who is told what a call owes.
		if u := ix.decls[fn]; u != nil && !seen[fn] && (fn.Pkg() == t.ti.pkg || fn.Pkg() == nil || !isRealmPath(fn.Pkg().Path())) {
			seen[fn] = true
			work = append(work, part{u.body, fn.Pkg() != nil && fn.Pkg().Path() == "sort"})
		}
	}
	for len(work) > 0 {
		at := work[len(work)-1]
		work = work[:len(work)-1]
		ast.Inspect(at.body, func(n ast.Node) bool {
			if sel, ok := n.(*ast.SelectorExpr); ok {
				fn, _ := t.ti.objectOf(sel.Sel).(*types.Func)
				if fn == nil {
					return true
				}
				if r := fn.Type().(*types.Signature).Recv(); r == nil || !types.IsInterface(r.Type()) {
					return true
				}
				for _, m := range ix.methodsFor(fn) {
					if m.fn == nil {
						continue
					}
					if was := out[m.fn]; m.fn.Pkg() == t.ti.pkg && (was.how == "" || was.sorted && !at.sorted) {
						out[m.fn] = mayRun{types.ExprString(sel) + " may run it", at.sorted}
					}
					enter(m.fn)
				}
				return true
			}
			if call, ok := n.(*ast.CallExpr); ok {
				if b := t.ti.builtinAST(call.Fun); b == "print" || b == "println" {
					for _, a := range call.Args {
						for _, fn := range t.runByPrint(t.ti.typeOfAST(a)) {
							if fn.Pkg() == t.ti.pkg && (out[fn].how == "" || out[fn].sorted) {
								out[fn] = mayRun{b + " runs it", false}
							}
							enter(fn)
						}
					}
				}
			}
			id, ok := n.(*ast.Ident)
			if !ok {
				return true
			}
			switch o := t.ti.objectOf(id).(type) {
			case *types.Func:
				enter(o)
			case *types.Var: // what it was given, by whoever gave it
				if !seen[o] {
					seen[o] = true
					for _, e := range ix.given[o] {
						if e != nil {
							work = append(work, part{e, false})
						}
					}
				}
			}
			return true
		})
	}
	return out
}

// runByPrint is the String and Error methods that printing a typ may run.
func (t *translator) runByPrint(typ types.Type) (out []*types.Func) {
	if tup, ok := typ.(*types.Tuple); ok {
		for i := range tup.Len() {
			out = append(out, t.runByPrint(tup.At(i).Type())...)
		}
		return out
	}
	if !typeMayDispatchPrint(typ) {
		return nil
	}
	of := []types.Type{typ}
	if typ == nil || types.IsInterface(typ) {
		of = nil
		for _, typ := range t.ti.codeIndexOf().withMethods() {
			of = append(of, types.NewPointer(typ))
		}
	}
	for _, typ := range of {
		for _, name := range []string{"Error", "String"} {
			if o, _, _ := types.LookupFieldOrMethod(typ, true, t.ti.pkg, name); o != nil {
				fn, ok := o.(*types.Func)
				if ok && types.IsInterface(fn.Signature().Recv().Type()) { // an embedded interface's
					for _, m := range t.ti.codeIndexOf().methodsFor(fn) {
						if m.fn != nil {
							out = append(out, m.fn)
						}
					}
				} else if ok {
					out = append(out, fn)
				}
			}
		}
	}
	return out
}
