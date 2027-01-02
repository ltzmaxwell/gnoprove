package main

import (
	"fmt"
	"go/ast"
	"go/types"
	"maps"
	"slices"
	"strings"
	"unicode"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
)

// The spec modules read a chain.Coins through functions of its slice header
// alone (AmountOf, validCoins), so a write to an element changes nothing they
// say. This package's own writes are refused where they stand; a call that
// lets other code write one is refused here.

func reachesCoins(typ types.Type) bool {
	return typ != nil && holdsType(typ, isChainCoinsOrCoinSlice)
}

// refuseCoinsHanded refuses a call whose callee may write coins it is handed,
// and one that runs code of others beside coins they may hold.
func (t *translator) refuseCoinsHanded(callee string, call *gnolang.CallExpr, unknown bool) {
	if !t.chainCoinsPureActive() || t.ti == nil || t.stdlibCall(call) && !t.givenCode(call) {
		return
	}
	if unknown || t.noContract[callee] || t.sibling[callee] || t.assumedSib[callee] || t.mutatesArgs[callee] {
		given := slices.Clone(call.Args)
		if sel, ok := call.Func.(*gnolang.SelectorExpr); ok && t.ti.ownFunc(sel) == nil && !t.ti.isPackage(sel.X.GetSpan()) {
			given = append(given, sel.X)
		}
		for i, a := range given {
			if t.leadsToCoins(a) && (i >= len(call.Args) || !t.onlyReads(call, i)) {
				t.errorf(call.GetSpan(), "unsupported: handing the coins in %s to a call that may change them: AmountOf and validCoins are read off the slice, not its elements", exprSrc(a))
				return
			}
		}
	}
	if !unknown {
		return
	}
	at := t.coinsOfOthers(t.curFD)
	if at == "" {
		at = t.packageCoins()
	}
	if at != "" {
		t.errorf(call.GetSpan(), "unsupported: a call that may run code of others beside the coins in %s, which that code may hold and change: AmountOf and validCoins are read off the slice, not its elements", at)
	}
}

// leadsToCoins: e is, holds or points to coins, by its type or, behind an
// interface, by what was put there; what came from outside may be any coins
// this function reads.
func (t *translator) leadsToCoins(e gnolang.Expr) bool {
	typ := t.ti.at(e.GetSpan())
	if reachesCoins(typ) {
		return true
	}
	if t.pt == nil || typ == nil || !typeReaches(typ, nil, mayBeCode) {
		return false
	}
	for _, o := range t.pt.leadTo(t.launderObjects(e)) {
		if reachesCoins(t.pt.memory(o)) || isExt(o) && t.coinsOfOthers(t.curFD) != "" {
			return true
		}
	}
	return false
}

// givenCode: call hands over a function, or a value that may have methods the
// standard library did not write.
func (t *translator) givenCode(call *gnolang.CallExpr) bool {
	return slices.ContainsFunc(call.Args, func(a gnolang.Expr) bool {
		return typeReaches(t.ti.at(a.GetSpan()), nil, func(h types.Type) bool {
			n, ok := types.Unalias(h).(*types.Named)
			std := ok && (n.Obj().Pkg() == nil || !strings.Contains(n.Obj().Pkg().Path(), "."))
			return mayBeCode(h) || !std && runnable(h)
		})
	})
}

// packageCoins names a package variable that leads to coins and that a promise
// may read: a rule of the package names it, or a function the rules or the
// body name reads it.
func (t *translator) packageCoins() string {
	if t.ti.pkg == nil {
		return ""
	}
	words, rules := map[string]bool{}, len(t.sidecarAt)+len(t.sidecarGhosts) == 0
	for _, f := range t.ti.goFiles {
		for _, g := range f.Comments {
			for _, c := range g.List {
				if ruleComment(c.Text) {
					for _, w := range strings.FieldsFunc(c.Text, notNameRune) {
						words[w] = true
					}
				}
			}
		}
	}
	bodies := map[string][]*ast.BlockStmt{}
	for f, u := range t.ti.codeIndexOf().decls {
		if f.Pkg() == t.ti.pkg {
			bodies[f.Name()] = append(bodies[f.Name()], u.body)
		}
	}
	var read func(names map[string]bool)
	read = func(names map[string]bool) {
		for name := range names {
			for _, b := range bodies[name] {
				more := map[string]bool{}
				ast.Inspect(b, func(n ast.Node) bool {
					if id, ok := n.(*ast.Ident); ok && !words[id.Name] {
						words[id.Name], more[id.Name] = true, true
					}
					return true
				})
				read(more)
			}
		}
	}
	read(maps.Clone(words))
	if t.curFD != nil {
		read(map[string]bool{string(t.curFD.Name): true})
	}
	for _, name := range t.ti.pkg.Scope().Names() {
		if v, ok := t.ti.pkg.Scope().Lookup(name).(*types.Var); ok && (words[name] || !rules) && reachesCoins(v.Type()) {
			return name
		}
	}
	return ""
}

func notNameRune(r rune) bool { return r != '_' && !unicode.IsLetter(r) && !unicode.IsDigit(r) }

// ruleComment: text is a rule for the prover, not a remark.
func ruleComment(text string) bool {
	body := strings.TrimLeft(strings.TrimPrefix(strings.TrimPrefix(text, "//"), "/*"), " \t")
	return strings.HasPrefix(body, "@")
}

// stdlibCall: call names a function or method of a standard library package,
// which writes no coins it is given.
func (t *translator) stdlibCall(call *gnolang.CallExpr) bool {
	sel, ok := call.Func.(*gnolang.SelectorExpr)
	if !ok {
		return false
	}
	var pkg *types.Package
	if t.ti.isPackage(sel.X.GetSpan()) {
		if f := t.ti.externFuncAt(sel.GetSpan(), string(sel.Sel)); f != nil {
			pkg = f.Pkg()
		}
	} else if m := t.ti.methodOf(sel.GetSpan(), string(sel.Sel)); m != nil {
		pkg = m.Pkg()
	}
	return pkg != nil && pkg != t.ti.pkg && !strings.Contains(pkg.Path(), ".")
}

// onlyReads: call runs a function of this package that neither writes through
// its i-th parameter nor keeps it.
func (t *translator) onlyReads(call *gnolang.CallExpr, i int) bool {
	f := t.ti.ownFunc(call.Func)
	u := t.ti.codeIndexOf().decls[f]
	if f == nil || u == nil || len(call.Args) != f.Type().(*types.Signature).Params().Len() || t.mayWrite(f, []int{i}, false, true) {
		return false
	}
	return t.writeKindsOf(f, i, false).none() && !t.ti.codeIndexOf().keepsParam(t.ti, u, i, false)
}

// returnsBankCoins: call runs a function of this package whose every return is
// a standard library call, so its result is new.
func (t *translator) returnsBankCoins(call *gnolang.CallExpr) bool {
	f := t.ti.ownFunc(call.Func)
	u := t.ti.codeIndexOf().decls[f]
	if f == nil || u == nil {
		return false
	}
	found, all := false, true
	ast.Inspect(u.body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.ReturnStmt:
			found = true
			all = all && len(x.Results) == 1 && t.ti.stdlibCallAST(x.Results[0])
		case *ast.DeferStmt: // it may set a named result after the return
			all = all && f.Signature().Results().Len() == 1 && f.Signature().Results().At(0).Name() == ""
		case *ast.BranchStmt, *ast.LabeledStmt:
			// where it goes on, a return is met
		default:
			unlisted(x, kJumps) // nothing else ends the function or runs after its return
		}
		return true
	})
	return found && all
}

func (ti *typeIndex) stdlibCallAST(e ast.Expr) bool {
	call, ok := ast.Unparen(e).(*ast.CallExpr)
	if !ok {
		return false
	}
	sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr)
	if !ok {
		return false
	}
	f, _ := ti.objectOf(sel.Sel).(*types.Func)
	return f != nil && f.Pkg() != nil && f.Pkg() != ti.pkg && !strings.Contains(f.Pkg().Path(), ".")
}

// othersHold: what e, a list made here, may be is kept by someone outside. The
// chain's own banker changes no coins it is sent.
func (t *translator) othersHold(e gnolang.Expr) bool {
	p := t.pt
	if p == nil {
		return false
	}
	if _, seen := p.at[e]; !seen {
		return true
	}
	mine := slices.DeleteFunc(t.launderObjects(e), func(o string) bool { return isExt(o) || !p.held[o] && !p.lent[o] })
	if len(mine) == 0 || len(p.toBank) == 0 {
		return len(mine) > 0
	}
	var out []string
	put := func(cell string) { out = append(out, sortedKeys(p.pts[cell])...) }
	for name := range p.ran {
		for j := range max(len(p.funcs[name].Type.Results), 1) {
			put(fmt.Sprintf("fx:%s:result:%d", name, j))
		}
	}
	for o, res := range p.litResults {
		for j := range res {
			put(fmt.Sprintf("lit:%s:%d", o, j))
		}
	}
	for _, x := range p.exits {
		if !p.toBank[x.cell] {
			put(x.cell)
		}
	}
	for o := range p.objs {
		if isExt(o) {
			out = append(out, o)
		}
	}
	out = p.leadTo(out)
	return slices.ContainsFunc(mine, func(o string) bool { return slices.Contains(out, o) })
}

// sendsCoins: call is Banker.SendCoins of chain/banker.
func (t *translator) sendsCoins(call *gnolang.CallExpr) bool {
	sel, ok := call.Func.(*gnolang.SelectorExpr)
	if !ok || t.ti.isPackage(sel.X.GetSpan()) {
		return false
	}
	m := t.ti.methodOf(sel.GetSpan(), string(sel.Sel))
	return m != nil && m.Name() == "SendCoins" && m.Pkg() != nil && m.Pkg().Path() == "chain/banker"
}

// coinsOfOthers names coins fd reads that it did not make itself, or "".
func (t *translator) coinsOfOthers(fd *gnolang.FuncDecl) string {
	if fd == nil {
		return ""
	}
	if sig := t.signatureOf(fd); sig != nil {
		vars := []*types.Var{sig.Recv()}
		for i := 0; i < sig.Params().Len(); i++ {
			vars = append(vars, sig.Params().At(i))
		}
		for _, v := range vars {
			if v != nil && reachesCoins(v.Type()) {
				return v.Name()
			}
		}
	}
	own, others := map[string]bool{}, ""
	made := func(e gnolang.Expr, name string) bool {
		switch x := e.(type) {
		case *gnolang.CompositeLitExpr:
			return true
		case *gnolang.CallExpr:
			switch t.ti.builtin(x.Func) {
			case "append":
				first, ok := x.Args[0].(*gnolang.NameExpr)
				return ok && string(first.Name) == name
			case "make":
				return true
			}
			return t.stdlibCall(x) || t.returnsBankCoins(x)
		default:
			unlisted(x, 0) // false: it may be someone else's
		}
		return false
	}
	each := func(visit func(ns []gnolang.Node, n gnolang.Node)) {
		gnolang.Transcribe(&gnolang.BlockStmt{Body: fd.Body}, func(ns []gnolang.Node, _ gnolang.TransField, _ int, n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
			if stage == gnolang.TRANS_ENTER {
				visit(ns, n)
			}
			return n, gnolang.TRANS_CONTINUE
		})
	}
	each(func(_ []gnolang.Node, n gnolang.Node) {
		as, ok := n.(*gnolang.AssignStmt)
		if !ok {
			return
		}
		for i, l := range as.Lhs {
			nm, ok := l.(*gnolang.NameExpr)
			if !ok || t.ti.isGlobal(nm.GetSpan()) || !reachesCoins(t.ti.at(nm.GetSpan())) {
				continue
			}
			mine := len(as.Lhs) == len(as.Rhs) && made(as.Rhs[i], string(nm.Name))
			if was, seen := own[string(nm.Name)]; seen {
				mine = mine && was
			}
			own[string(nm.Name)] = mine
		}
	})
	each(func(ns []gnolang.Node, n gnolang.Node) {
		e, ok := n.(gnolang.Expr)
		if !ok || others != "" {
			return
		}
		if as, ok := ns[len(ns)-1].(*gnolang.AssignStmt); ok && slices.Contains(as.Lhs, e) {
			if nm, ok := e.(*gnolang.NameExpr); ok && own[string(nm.Name)] {
				return // where it is set, nothing is read
			}
		}
		switch x := e.(type) {
		case *gnolang.NameExpr:
			if mine, seen := own[string(x.Name)]; seen && mine && !t.othersHold(x) || t.ti.denotesType(x.GetSpan()) || t.ti.isPackage(x.GetSpan()) {
				return
			}
		case *gnolang.SelectorExpr:
			if t.ti.denotesType(x.GetSpan()) {
				return
			}
		case *gnolang.CallExpr:
			if made(x, "") || t.ti.denotesType(x.Func.GetSpan()) {
				return
			}
		case *gnolang.TypeAssertExpr: // what it takes them out of shows no coins
		case *gnolang.IndexExpr, *gnolang.SliceExpr, *gnolang.StarExpr, *gnolang.RefExpr, *gnolang.CompositeLitExpr,
			*gnolang.KeyValueExpr, *gnolang.FuncLitExpr:
			return // the part it takes them from is asked
		default:
			unlisted(x, kValue|kRuns) // nothing else gives coins
			return
		}
		if reachesCoins(t.ti.at(e.GetSpan())) {
			others = exprSrc(e)
		}
	})
	return others
}
