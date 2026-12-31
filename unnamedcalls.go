package main

// Calls that name no function: through a variable, or a method of an
// interface. Such a call asserts nothing its callee requires.

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
)

// refuseOwedUnnamed refuses each function of owed, those with a requires beyond
// permission, that code in this run may call without naming it.
func (t *translator) refuseOwedUnnamed(owed []certRequire) {
	if t.ti == nil || t.ti.goFset == nil || len(owed) == 0 {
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
			how := ran[fn].how
			// An owned(p) the tool found itself is asked at each call of the value.
			if how == "" && ix.handed[t.viperNameOf(fn)] && !slices.Contains(t.ownedReq[r.Func], r.Clause) {
				how = "it is used as a value"
			}
			if how == "" || t.owedAnyway(fd, r.Clause) || ran[fn].sorted && t.sortKeeps(fn, fd, r.Clause) {
				continue
			}
			done[r.Func] = true
			p := t.ti.goFset.Position(fd.Pos())
			at := gnolang.Pos{Line: p.Line, Column: p.Column}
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
		if !permissionOnly(conj, t.preds) {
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
// whose length Len returns, holds. A receiver by value keeps that length.
func (t *translator) sortKeeps(fn *types.Func, fd *ast.FuncDecl, clause string) bool {
	sig := fn.Type().(*types.Signature)
	if conditionalTop(clause) || isPointer(sig.Recv().Type()) || len(fd.Recv.List[0].Names) == 0 {
		return false
	}
	length := ""
	for o, u := range t.ti.codeIndexOf().decls {
		r := o.Type().(*types.Signature).Recv()
		if o.Name() != "Len" || r == nil || !types.Identical(r.Type(), sig.Recv().Type()) || len(u.recv.List[0].Names) == 0 || len(u.body.List) != 1 {
			continue
		}
		if ret, ok := u.body.List[0].(*ast.ReturnStmt); ok && len(ret.Results) == 1 {
			length = types.ExprString(ret.Results[0])
			if path, ok := strings.CutPrefix(length, "len("+u.recv.List[0].Names[0].Name); ok {
				length = "len(" + fd.Recv.List[0].Names[0].Name + path
			} else {
				length = ""
			}
		}
	}
	kept := map[string]bool{}
	for i := range sig.Params().Len() {
		p := sig.Params().At(i).Name()
		kept["0 <= "+p], kept[p+" >= 0"], kept[p+" < "+length] = true, true, length != ""
	}
	for _, conj := range splitClauseAt(clause, "&&") {
		if conj = stripParens(conj); !kept[conj] && !permissionOnly(conj, t.preds) && !t.owedAnyway(fd, conj) {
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
