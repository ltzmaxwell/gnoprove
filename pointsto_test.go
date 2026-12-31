package main

import (
	"fmt"
	"go/types"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
)

// skipField: positions holding a type, a declared name or a label, not a value.
var skipField = map[gnolang.TransField]bool{
	gnolang.TRANS_TYPEASSERT_TYPE: true, gnolang.TRANS_COMPOSITE_TYPE: true, gnolang.TRANS_FUNCLIT_TYPE: true,
	gnolang.TRANS_FUNCLIT_HEAP_CAPTURE: true, gnolang.TRANS_FUNC_TYPE: true, gnolang.TRANS_FUNC_RECV: true,
	gnolang.TRANS_VAR_NAME: true, gnolang.TRANS_VAR_TYPE: true, gnolang.TRANS_CONST_TYPE: true,
	gnolang.TRANS_CONST_VALUE: true, gnolang.TRANS_TYPE_TYPE: true, gnolang.TRANS_IMPORT_PATH: true,
}

// TestWalkerComplete: over every -realms fixture and every corpus excerpt the
// walker runs on, every expression in a value position was evaluated (or sent
// out), and every call was wired, argument to parameter or to an exit.
func TestWalkerComplete(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping walker sweep in -short mode")
	}
	ptDebug = true
	defer func() { ptDebug = false }()
	var runs [][]string // each: the realms dir ("" for none) and the file
	dirs, _ := os.ReadDir("testdata/realms")
	for _, d := range dirs {
		if !d.IsDir() {
			continue
		}
		fs, _ := filepath.Glob(filepath.Join("testdata/realms", d.Name(), "*.gno"))
		for _, f := range fs {
			runs = append(runs, []string{filepath.Join("testdata/realms", d.Name()), f})
		}
	}
	for _, p := range corpusExcerpts() {
		runs = append(runs, []string{"", p})
	}
	checked := 0
	for _, r := range runs {
		if r[0] != "" {
			if _, err := loadRealms(r[0]); err != nil {
				continue // an oracle-only fixture with no PKGPATH lines
			}
		} else {
			realmFiles, realmFileSet = map[string]string{}, map[string]bool{}
		}
		_, tr, err := translatePackage([]string{r[1]}, false)
		if err != nil || tr.pt == nil || tr.pt.visited == nil || tr.stampMode() == "p" {
			continue // the walker did not run (a /p/ file): nothing to check
		}
		checked++
		if why := solvedUnwired(tr.pt); why != "" {
			t.Errorf("%s: %s", r[1], why)
		}
		if why := heldUnwired(tr, tr.pt); why != "" {
			t.Errorf("%s: %s", r[1], why)
		}
		for _, fn := range tr.ptFiles {
			ti := tr.ti
			for _, d := range fn.Decls {
				if vd, ok := d.(*gnolang.ValueDecl); ok && vd.Const {
					continue
				}
				if _, ok := d.(*gnolang.TypeDecl); ok {
					continue
				}
				if _, ok := d.(*gnolang.ImportDecl); ok {
					continue
				}
				bad := ""
				gnolang.Transcribe(d, func(ns []gnolang.Node, ft gnolang.TransField, _ int, n gnolang.Node,
					stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
					if stage != gnolang.TRANS_ENTER || bad != "" {
						return n, gnolang.TRANS_CONTINUE
					}
					if skipField[ft] {
						return n, gnolang.TRANS_SKIP
					}
					if why := keysUnwired(tr, n); why != "" {
						bad = n.GetSpan().String() + " " + why
						return n, gnolang.TRANS_EXIT
					}
					if _, decl := n.(gnolang.Decl); decl {
						return n, gnolang.TRANS_CONTINUE
					}
					e, ok := n.(gnolang.Expr)
					if !ok {
						return n, gnolang.TRANS_CONTINUE
					}
					if ti.denotesType(e.GetSpan()) || ti.isPackage(e.GetSpan()) {
						return n, gnolang.TRANS_SKIP
					}
					if tr.pt.visited[n] == 0 {
						bad = gnolang.Node(n).GetSpan().String() + " " + strings.TrimPrefix(strings.TrimPrefix(
							strings.Split(strings.TrimSpace(gnolang.Node(n).String()), "\n")[0], "&"), "*")
						return n, gnolang.TRANS_EXIT
					}
					if c, ok := n.(*gnolang.CallExpr); ok && !ti.denotesType(c.Func.GetSpan()) {
						if !tr.pt.called[c] || !tr.pt.wired[c] {
							bad = c.GetSpan().String() + " call not wired"
							return n, gnolang.TRANS_EXIT
						}
						if why := argsUnwired(tr, c); why != "" {
							bad = c.GetSpan().String() + " " + why
							return n, gnolang.TRANS_EXIT
						}
					}
					return n, gnolang.TRANS_CONTINUE
				})
				if bad != "" {
					t.Errorf("%s: %s: no visit", r[1], bad)
				}
			}
		}
	}
	minChecked := 10
	if wantCorpus() {
		minChecked = 50
	}
	if checked < minChecked {
		t.Errorf("only %d files checked", checked)
	}
}

// argsUnwired: some argument value of c (each result of a multi-value call,
// each variadic element) reached no parameter, contents or exit; or a callback
// handed to a library call was shown nothing.
func argsUnwired(tr *translator, c *gnolang.CallExpr) string {
	if nm, ok := c.Func.(*gnolang.NameExpr); ok {
		if _, builtin := types.Universe.Lookup(string(nm.Name)).(*types.Builtin); builtin && tr.ti.pkg.Scope().Lookup(string(nm.Name)) == nil {
			return "" // a builtin: append's and copy's stores are their own
		}
	}
	n := len(c.Args)
	if inner, ok := soleCall(c); ok {
		if sig, _ := nonNil(tr.ti.at(inner.Func.GetSpan())).(*types.Signature); sig != nil && sig.Results().Len() > 1 {
			n = sig.Results().Len()
		}
	}
	for k := 0; k < n; k++ {
		if !tr.pt.argWired[fmt.Sprintf("%p#%d", c, k)] {
			return fmt.Sprintf("argument %d reaches no parameter, contents or exit", k)
		}
	}
	if tr.handsOver(c) == "" {
		for _, a := range c.Args {
			if _, fn := nonNil(tr.ti.at(a.GetSpan())).Underlying().(*types.Signature); fn && !tr.pt.wired[a] && !tr.ownStaticCallee(c) {
				return "a callback handed to a library call is shown nothing"
			}
		}
	}
	return ""
}

// keysUnwired: a map key (a literal's or an index assignment's) reached no key cell.
func keysUnwired(tr *translator, n gnolang.Node) string {
	switch x := n.(type) {
	case *gnolang.CompositeLitExpr:
		if _, isStruct := nonNil(tr.ti.at(x.GetSpan())).Underlying().(*types.Struct); isStruct {
			for i := range x.Elts {
				if !tr.pt.wired[&x.Elts[i]] {
					return "a struct literal's element lands in no named field"
				}
			}
		}
		if _, isMap := nonNil(tr.ti.at(x.GetSpan())).Underlying().(*types.Map); isMap {
			for _, kv := range x.Elts {
				if kv.Key != nil && !tr.pt.wired[kv.Key] {
					return "a map literal's key reaches no key cell"
				}
			}
		}
	case *gnolang.AssignStmt:
		for _, l := range x.Lhs {
			if ix, ok := l.(*gnolang.IndexExpr); ok {
				if _, isMap := nonNil(tr.ti.at(ix.X.GetSpan())).Underlying().(*types.Map); isMap && !tr.pt.wired[ix.Index] {
					return "a map index assignment's key reaches no key cell"
				}
			}
		}
	}
	return ""
}

// solvedUnwired: in the solution, a called method value whose receiver never
// reached its method, or an interface call over a /p/ object whose contents
// never reached the result.
func solvedUnwired(p *pointsTo) string {
	called := append([]string{}, func() []string {
		var cs []string
		for _, cv := range p.callvals {
			cs = append(cs, cv.fn)
		}
		for _, cb := range p.callbacks {
			cs = append(cs, cb.fn)
		}
		return cs
	}()...)
	for _, c := range called {
		for o := range p.pts[c] {
			if strings.HasPrefix(o, "fnval:") && strings.Contains(o, "@") && !p.mvWired[o] {
				return "the method value " + o + " is called and its receiver reaches no method"
			}
		}
	}
	// a field or element store whose value carries objects lands in some
	// object's cell, the one a load of that path reads (c110b-valstruct)
	emptyRead := map[string]string{} // a field read off real objects that yields none
	for _, l := range p.loads {
		val := false // a value-typed path is part of its object: never empty (a nil pointer may be)
		for o := range p.pts[l.src] {
			val = val || valueAgg(p.fieldType(o, l.field))
		}
		if val && len(p.pts[l.dst]) == 0 {
			emptyRead[l.dst] = l.field
		}
	}
	for _, st := range p.stores {
		if f, ok := emptyRead[st.dst]; ok && len(p.pts[st.src]) > 0 {
			return fmt.Sprintf("a store of %s into .%s.%s lands in no object: the read of .%s yields none", st.src, f, st.field, f)
		}
	}
	// append's elements land in some backing array (c110c: append onto a nil field)
	for _, st := range p.stores {
		if strings.HasPrefix(st.dst, "call:") && st.field == "[*]" && len(p.pts[st.src]) > 0 && len(p.pts[st.dst]) == 0 {
			return fmt.Sprintf("append's element %s lands in no backing array (%s holds none)", st.src, st.dst)
		}
	}
	// a call through a value: each argument's objects reach the parameter of
	// every literal, function or method the value may hold (c110-litcap)
	for _, cv := range p.callvals {
		for o := range p.pts[cv.fn] {
			for k, q := range p.heldParams(o) {
				if k >= len(cv.args) {
					continue
				}
				for o2 := range p.pts[cv.args[k]] {
					if p.holds(q, o2) && !p.pts[q][o2] {
						return fmt.Sprintf("%s: argument %d of a call through %s reaches no parameter %s", cv.res, k, o, q)
					}
				}
			}
		}
	}
	for _, ic := range p.ifaces {
		for o := range p.pts[ic.recv] {
			if !isExt(o) && !p.ownTyped(o) && !strings.HasPrefix(o, "fnval:") && !p.lits[o] && !p.ifaceLib[ic.call] {
				return ic.call.GetSpan().String() + ": an interface call over the /p/ object " + o + " returns none of it"
			}
		}
	}
	return ""
}

// heldUnwired: in the solution, a held own object that is not the receiver of
// an exported method of its type in the outside copy (F1), a held function
// value whose results are no exit, or a held literal whose results are no
// exit (F2): what the holder calls under V's authority must reach it.
func heldUnwired(tr *translator, p *pointsTo) string {
	exit := map[string]bool{}
	for _, e := range p.exits {
		exit[e.cell] = true
	}
	for _, o := range sortedKeys(p.exposed) {
		// a holder writes an Ew object's fields and calls a held literal with anything (c110d)
		if p.held[o] && !isExt(o) && p.ewHeld(o) {
			for _, f := range p.allFields(o) {
				if ft := p.fieldType(o, f); ft != nil && !refType(ft) {
					continue // a number leads to nothing
				}
				if c := p.fieldCell(o, f); p.holds(c, extObj) && !p.pts[c][extObj] {
					return "the held /p/ object " + o + " has no ext in ." + f + " (a holder may write it)"
				}
			}
		}
		if p.lits[o] {
			for _, q := range p.litParams[o] {
				if p.holds(q, extObj) && !slices.ContainsFunc(sortedKeys(p.pts[q]), isExt) {
					return "the held literal " + o + " has no ext in its parameter " + q
				}
			}
		}
		switch {
		case isExt(o):
		case strings.HasPrefix(o, "fnval:"):
			fd := p.funcs[fnvalName(o)]
			if fd != nil && len(fd.Type.Results) > 0 && !exit["fx:"+fnvalName(o)+":result:0"] {
				return "the held function value " + o + " is called and its results are no exit"
			}
			if recv, ok := p.mvRecv[o]; ok && fd != nil && fd.Recv.Name != "" && fd.Recv.Name != "_" {
				for r := range p.pts[recv] {
					if !p.pts["fx:"+fnvalName(o)+":"+string(fd.Recv.Name)][r] {
						return "the held method value " + o + " runs with no receiver " + r
					}
				}
			}
		case p.lits[o]:
			for j := 0; j < p.litResults[o]; j++ {
				if !exit[fmt.Sprintf("lit:%s:%d", o, j)] {
					return "the held literal " + o + " returns to the holder and its results are no exit"
				}
			}
		default:
			for _, r := range p.methodReceivers(o, 0) {
				n := p.namedOf(r)
				for i := 0; i < n.NumMethods(); i++ {
					m := n.Method(i)
					sig, _ := m.Type().(*types.Signature)
					fd := p.funcs[methodName(tr.typeNameOf(sig.Recv().Type()), m.Name())]
					if !m.Exported() || fd == nil || fd.Recv.Name == "" || fd.Recv.Name == "_" {
						continue
					}
					if q := "fx:" + tr.declName(fd) + ":" + string(fd.Recv.Name); p.holds(q, r) && !p.pts[q][r] {
						return "the held object " + r + " is not the receiver of its exported method " + m.Name()
					}
				}
			}
		}
	}
	return ""
}
