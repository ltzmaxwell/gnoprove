package main

// owned through contracts (T110): clauses inferred from the points-to result.
// An own object is one V's code allocated (a literal, new, make, a variadic
// slice) or a package variable's storage; ext, library results and &x are not.

import (
	"fmt"
	"go/types"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
)

// ownedPlan is what the inference decided for one package, before any body.
type ownedPlan struct {
	sites    map[string]bool              // allocation sites of V's own code
	params   map[string][]string          // declName -> parameters that owe owned(p), T102 and T110
	results  map[string][]int             // declName -> results inferred owned
	gno      map[string]string            // declName -> Gno name
	valCall  map[string]map[string]bool   // call site -> own functions a function-value call may run
	decls    map[string]*gnolang.FuncDecl // declName -> declaration
	why      map[string]string            // declName -> why T110 inferred nothing (tests)
	partial  bool                         // a file of the package is not in this translation
	dirty    map[string]bool              // cells library code may fill unseen (libDirty)
	libCalls map[string]bool              // library call sites -> an uncontracted method
	files    map[*gnolang.FuncDecl]*typeIndex
}

// siteKey is the walker's name for the node at sp in the file being translated.
func (t *translator) siteKey(sp gnolang.Span) string {
	return fmt.Sprintf("%s:%d:%d", strings.ReplaceAll(t.ti.self, ".", "_"), sp.Pos.Line, sp.Pos.Column)
}

// planOwned runs after the points-to solve: which parameters owe owned(p),
// which results are owned, and which function-value calls must assert it.
func (t *translator) planOwned(files []*gnolang.FileNode, srcs [][]string, tis []*typeIndex) {
	pl := &ownedPlan{sites: map[string]bool{}, params: map[string][]string{}, results: map[string][]int{},
		gno: map[string]string{}, valCall: map[string]map[string]bool{}, decls: map[string]*gnolang.FuncDecl{},
		why: map[string]string{}, files: map[*gnolang.FuncDecl]*typeIndex{}, libCalls: map[string]bool{}}
	t.owned = pl
	saveLines, saveTi := t.lines, t.ti
	defer func() { t.lines, t.ti = saveLines, saveTi }()
	calls := map[string]bool{}
	for i, f := range files {
		t.lines, t.ti = srcs[i], tis[i]
		if t.ti == nil || t.ti.pkg == nil || t.stampMode() != "r" {
			continue
		}
		gnolang.Transcribe(f, func(_ []gnolang.Node, _ gnolang.TransField, _ int, n gnolang.Node,
			stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
			if stage != gnolang.TRANS_ENTER {
				return n, gnolang.TRANS_CONTINUE
			}
			switch x := n.(type) {
			case *gnolang.CompositeLitExpr:
				pl.sites[t.siteKey(x.GetSpan())] = true
			case *gnolang.CallExpr:
				if b := t.ti.builtin(x.Func); b == "new" || b == "make" || b == "append" {
					pl.sites[t.siteKey(x.GetSpan())] = true
				} else {
					calls[t.siteKey(x.GetSpan())] = true
					if lib, unc := t.libCallSite(x); lib {
						pl.libCalls[t.siteKey(x.GetSpan())] = unc
					}
				}
			case *gnolang.FuncDecl:
				if x.Body != nil {
					pl.decls[t.declName(x)] = x
					pl.gno[t.declName(x)] = gnoDisplayName(x)
					pl.files[x] = t.ti
				}
			case *gnolang.KeyValueExpr, *gnolang.FuncLitExpr: // neither an object of a struct, list or map nor a call
			default:
				unlisted(n, kBuilds|kRuns) // only what makes an object or calls; parts are visited
			}
			return n, gnolang.TRANS_CONTINUE
		})
	}
	for s := range calls {
		delete(pl.sites, s) // a library call at the same position: its result is not V's
	}
	if t.pt == nil {
		return
	}
	for _, cv := range t.pt.callvals {
		site, ok := strings.CutPrefix(cv.res, "call:")
		if !ok {
			continue
		}
		site = strings.TrimSuffix(site[:strings.LastIndex(site, ":")], "@x")
		for o := range t.pt.pts[cv.fn] {
			if strings.HasPrefix(o, "fnval:") {
				if pl.valCall[site] == nil {
					pl.valCall[site] = map[string]bool{}
				}
				key := fnvalName(o)
				if recv, mv := t.pt.mvRecv[o]; mv && recv == "" {
					key += mexprMark // a method expression: the receiver is the first argument
				}
				pl.valCall[site][key] = true
			}
		}
	}
	pl.partial = t.partial()
	for _, name := range sortedKeys(pl.decls) {
		fd := pl.decls[name]
		t.ti = pl.files[fd]
		for i := range files {
			if tis[i] == t.ti {
				t.lines = srcs[i]
			}
		}
		pl.params[name] = t.ownedParams(fd)
		pl.results[name] = t.ownedResults(fd)
	}
}

// libCallSite: x calls a /p/ or stdlib function or method (the walker's library
// rule); unc: a method with no assumed contract, which may keep its receiver.
func (t *translator) libCallSite(x *gnolang.CallExpr) (lib, unc bool) {
	sel, ok := x.Func.(*gnolang.SelectorExpr)
	if !ok {
		return false, false
	}
	if t.ti.isPackage(sel.X.GetSpan()) {
		return t.handsOver(x) == "", false
	}
	m := t.ti.methodOf(sel.GetSpan(), string(sel.Sel))
	if m == nil || m.Pkg() == nil || m.Pkg() == t.ti.pkg || t.isLocalPkg(m.Pkg()) || isRealmPath(m.Pkg().Path()) {
		return false, false
	}
	sig, _ := m.Type().(*types.Signature)
	if sig == nil || sig.Recv() == nil || types.IsInterface(sig.Recv().Type()) {
		return false, false
	}
	n := methodName(t.typeNameOf(sig.Recv().Type()), string(sel.Sel))
	return true, !t.assumedLib[n] && !t.assumedLib[n+"_g"]
}

// ownObj: o is an object V's own code allocated (§3.2: stamped V).
func (t *translator) ownObj(o string) bool {
	ob, known := t.pt.objs[o]
	if !known || isExt(o) {
		return false
	}
	if typ := ob.typ; typ != nil {
		if p, ok := typ.Underlying().(*types.Pointer); ok {
			typ = p.Elem()
		}
		if r := declaredRealm(typ); r != "" && isRealmPath(r) && !t.isLocalPkgPath(typ) {
			return false // a foreign /r/ type: stamped by its realm
		}
	}
	if i := strings.Index(o, "/"); i > 0 {
		return t.ownObj(o[:i]) // a struct or array held by value: part of its object
	}
	switch {
	case strings.HasPrefix(o, "gv:"), strings.HasPrefix(o, "va:"):
		return true
	}
	return t.owned.sites[strings.TrimSuffix(o, "@x")]
}

// isLocalPkgPath: typ is named in the package being translated.
func (t *translator) isLocalPkgPath(typ types.Type) bool {
	n, ok := types.Unalias(typ).(*types.Named)
	return ok && n.Obj().Pkg() != nil && (t.isLocalPkg(n.Obj().Pkg()) || n.Obj().Pkg() == t.ti.pkg)
}

// allOwn: the cells hold at least one object, and every one is own.
func (t *translator) allOwn(cells ...string) bool {
	n := 0
	for _, c := range cells {
		for o := range t.pt.pts[c] {
			if !t.ownObj(o) {
				return false
			}
			n++
		}
	}
	return n > 0
}

// writtenThrough are fd's parameters (and receiver) a write targets
// directly (p.f = v, *p = v, p[i] = v, p.f++), outside literals.
func (t *translator) writtenThrough(fd *gnolang.FuncDecl) (written, reassigned map[string]bool) {
	written, reassigned = map[string]bool{}, map[string]bool{}
	add := func(l gnolang.Expr) {
		if n, ok := l.(*gnolang.NameExpr); ok {
			reassigned[string(n.Name)] = true
			return
		}
		if w, ok := t.targetOf(l); ok {
			if n, isName := w.obj.(*gnolang.NameExpr); isName {
				written[string(n.Name)] = true
			}
		}
	}
	gnolang.Transcribe(fd, func(ns []gnolang.Node, ftype gnolang.TransField, index int,
		n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
		if stage != gnolang.TRANS_ENTER {
			return n, gnolang.TRANS_CONTINUE
		}
		switch x := n.(type) {
		case *gnolang.FuncLitExpr:
			return n, gnolang.TRANS_SKIP
		case *gnolang.AssignStmt:
			if x.Op != gnolang.DEFINE {
				for _, l := range x.Lhs {
					add(l)
				}
			}
		case *gnolang.IncDecStmt:
			add(x.X)
		default:
			unlisted(n, 0) // a write not seen infers no clause, and a clause is asserted at every call
		}
		return n, gnolang.TRANS_CONTINUE
	})
	return written, reassigned
}

// ownTypePtr: typ is a pointer to the realm's own struct or array type (T102).
func (t *translator) ownTypePtr(typ gnolang.Expr) bool {
	p, ok := nonNilRaw(t.ti.at(typ.GetSpan())).Underlying().(*types.Pointer)
	return ok && t.typeRealm(p.Elem()) == t.ownPath()
}

// ownedParams: T102 (an own-type pointer written through, any function) and
// T110 (any other pointer written through, in a helper every way into which
// asserts owned(p): never entered from outside, by a callback or an interface).
func (t *translator) ownedParams(fd *gnolang.FuncDecl) []string {
	written, reassigned := t.writtenThrough(fd)
	var out []string
	if fd.IsMethod && fd.Recv.Name != "" && written[string(fd.Recv.Name)] && t.ownTypePtr(fd.Recv.Type) {
		out = append(out, string(fd.Recv.Name))
	}
	why := t.unasserted(fd)
	for _, q := range fd.Type.Params {
		name := string(q.Name)
		if name == "" || name == "_" || q.Type == nil || !written[name] {
			continue
		}
		if t.ownTypePtr(q.Type) {
			out = append(out, name)
			continue
		}
		p, ok := nonNilRaw(t.ti.at(q.Type.GetSpan())).Underlying().(*types.Pointer)
		if !ok || reassigned[name] {
			continue
		}
		if r := t.typeRealm(p.Elem()); r != "" {
			continue // a foreign /r/ type: the type axiom decides the write
		}
		if why != "" {
			t.owned.why[t.declName(fd)] = why
			continue
		}
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// unasserted is why some way into fd would not assert its requires, or "".
func (t *translator) unasserted(fd *gnolang.FuncDecl) string {
	name := t.declName(fd)
	switch {
	case t.pt == nil:
		return "no points-to result"
	case t.owned.partial:
		return "the package is not translated whole"
	case exported(gnoDisplayName(fd)):
		return "called from outside" // its parameters hold ext
	}
	// held outside: the exposed set has its function or method value
	for o := range t.pt.exposed {
		if strings.HasPrefix(o, "fnval:") && fnvalName(o) == name {
			return "its value is held outside"
		}
	}
	for _, ps := range fd.Type.Params {
		if st, ok := ps.Type.(*gnolang.SliceTypeExpr); ok && st.Vrd {
			return "variadic"
		}
	}
	for _, cb := range t.pt.callbacks {
		for o := range t.pt.pts[cb.fn] {
			if strings.HasPrefix(o, "fnval:") && fnvalName(o) == name {
				return "a library callback" // a /p/ function calls it
			}
		}
	}
	if fd.IsMethod {
		for _, ic := range t.pt.ifaces {
			if sel, ok := ic.call.Func.(*gnolang.SelectorExpr); ok && sel.Sel == fd.Name {
				return "an interface call may run it"
			}
		}
		for o, recv := range t.pt.mvRecv {
			if recv == "" && fnvalName(o) == name {
				return "a method expression" // its receiver is an argument
			}
		}
	}
	return ""
}

// partial: some file of the package is outside this translation, so the
// points-to result misses its flows and its calls assert nothing.
func (t *translator) partial() bool {
	selves := map[string]bool{}
	for _, ti := range t.owned.files {
		selves[ti.self] = true
	}
	for _, ti := range t.owned.files {
		for _, s := range ti.siblings {
			if !selves[s] {
				return true
			}
		}
	}
	return false
}

// libDirty: cells that may hold objects library code made or keeps (its frozen
// package state), which the flow does not track: what reads an object a library
// call was handed (and what that reaches), a callback's parameters, an
// interface call's result over a /p/ object, and whatever copies them.
func (t *translator) libDirty() map[string]bool {
	p := t.pt
	objs, dirty := map[string]bool{}, map[string]bool{}
	for c, set := range p.pts { // an outside argument is never this realm's own
		if slices.ContainsFunc(sortedKeys(set), func(o string) bool { return isExt(o) && o != extObj }) {
			dirty[c] = true
		}
	}
	for site := range t.owned.libCalls {
		for _, l := range []string{site, site + "@x"} {
			for o := range p.pts[l+".[*]"] { // the arguments it was handed
				objs[o] = true
			}
		}
	}
	for _, st := range p.stores {
		if st.lib { // a library method's receiver, or an argument it stores into
			for o := range p.pts[st.dst] {
				objs[o] = true
			}
		}
	}
	for site, uncontracted := range t.owned.libCalls {
		if !uncontracted {
			continue
		}
		for c := range p.pts { // its result cells hold its receiver
			if strings.HasPrefix(c, "call:"+site+":") || strings.HasPrefix(c, "call:"+site+"@x:") {
				for o := range p.pts[c] {
					objs[o] = true
				}
			}
		}
	}
	for _, cb := range p.callbacks {
		for o := range p.pts[cb.fn] {
			switch {
			case p.lits[o]:
				for _, q := range p.litParams[o] {
					dirty[q] = true
				}
			case strings.HasPrefix(o, "fnval:"):
				if fd := p.funcs[fnvalName(o)]; fd != nil {
					for _, q := range fd.Type.Params {
						dirty["fn:"+fnvalName(o)+":"+string(q.Name)] = true
					}
				}
			}
		}
	}
	for _, ic := range p.ifaces {
		dirty[ic.res] = true
	}
	for changed := true; changed; { // what a handed object reaches, it may write too
		changed = false
		for c, set := range p.pts {
			if k := strings.LastIndex(c, "."); k > 0 && objs[c[:k]] {
				for o := range set {
					if !objs[o] {
						objs[o], changed = true, true
					}
				}
			}
		}
	}
	for changed := true; changed; {
		changed = false
		mark := func(c string) {
			if !dirty[c] {
				dirty[c], changed = true, true
			}
		}
		for dst, srcs := range p.copies {
			for _, s := range srcs {
				if dirty[s] {
					mark(dst)
				}
			}
		}
		for _, l := range p.loads {
			if dirty[l.src] {
				mark(l.dst)
				continue
			}
			for o := range p.pts[l.src] {
				if objs[o] {
					mark(l.dst)
					break
				}
			}
		}
	}
	return dirty
}

// ownedResults: the pointer results whose cell holds own objects only.
func (t *translator) ownedResults(fd *gnolang.FuncDecl) []int {
	if t.pt == nil || t.owned.partial {
		return nil
	}
	if ps := fd.Type.Params; len(ps) > 0 {
		if st, ok := ps[len(ps)-1].Type.(*gnolang.SliceTypeExpr); ok && st.Vrd {
			return nil // a value call's extra arguments reach no parameter cell
		}
	}
	if t.owned.dirty == nil {
		t.owned.dirty = t.libDirty()
	}
	var out []int
	for j, r := range fd.Type.Results {
		if r.Type == nil {
			continue
		}
		if _, ok := nonNilRaw(t.ti.at(r.Type.GetSpan())).Underlying().(*types.Pointer); !ok {
			continue
		}
		if c := fmt.Sprintf("fn:%s:result:%d", t.declName(fd), j); t.allOwn(c) && !t.owned.dirty[c] {
			out = append(out, j)
		}
	}
	return out
}

// ownedAfterCall: a call of an own function whose result is inferred owned.
func (t *translator) ownedAfterCall(name string, targets []string, indent string) []string {
	if t.owned == nil || noStamps {
		return nil
	}
	var out []string
	for _, j := range t.owned.results[name] {
		if j < len(targets) && t.types[targets[j]] == "Ref" {
			out = append(out, fmt.Sprintf("%sinhale %s != null ==> rlm(%s) == 1 // inferred: ensures owned(result) of %s, by the points-to result",
				indent, targets[j], targets[j], t.owned.gno[name]))
		}
	}
	return out
}

const mexprMark = "#mexpr"

// ownedAtValueCall asserts, at a call through a function or method value,
// owned(p) for each own function it may run that owes it.
func (t *translator) ownedAtValueCall(call *gnolang.CallExpr, args []string, pre *[]string, indent string) {
	if t.owned == nil || t.stampMode() != "r" {
		return
	}
	targets := t.owned.valCall[t.siteKey(call.GetSpan())]
	for _, key := range sortedKeys(targets) {
		fn, mexpr := strings.CutSuffix(key, mexprMark)
		fd := t.owned.decls[fn]
		if fd == nil {
			continue
		}
		if mexpr && fd.IsMethod && slices.Contains(t.owned.params[fn], string(fd.Recv.Name)) && len(args) > 0 && args[0] != "" {
			*pre = append(*pre, fmt.Sprintf("%sassert rlm(%s) == 1 // inferred: owned(%s) of %s, which this call may run",
				indent, args[0], fd.Recv.Name, t.owned.gno[fn]))
		}
		for k, q := range fd.Type.Params {
			if mexpr {
				k++
			}
			if !slices.Contains(t.owned.params[fn], string(q.Name)) || k >= len(args) || args[k] == "" {
				continue
			}
			*pre = append(*pre, fmt.Sprintf("%sassert rlm(%s) == 1 // inferred: owned(%s) of %s, which this call may run",
				indent, args[k], q.Name, t.owned.gno[fn]))
		}
	}
}

// ownedLoopInvariants: a local the loop reassigns and writes through, whose
// cell holds own objects only, keeps owned(x) as a checked invariant.
func (t *translator) ownedLoopInvariants(body gnolang.Body, fd *gnolang.FuncDecl) []string {
	if t.owned == nil || t.pt == nil || fd == nil || t.stampMode() != "r" || noStamps {
		return nil
	}
	assigned, defined, written := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, s := range body {
		gnolang.Transcribe(s, func(_ []gnolang.Node, _ gnolang.TransField, _ int, n gnolang.Node,
			stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
			if stage != gnolang.TRANS_ENTER {
				return n, gnolang.TRANS_CONTINUE
			}
			switch x := n.(type) {
			case *gnolang.FuncLitExpr:
				return n, gnolang.TRANS_SKIP
			case *gnolang.AssignStmt:
				for _, l := range x.Lhs {
					if nm, ok := l.(*gnolang.NameExpr); ok {
						if x.Op == gnolang.DEFINE {
							defined[string(nm.Name)] = true
						} else {
							assigned[string(nm.Name)] = true
						}
					} else if w, ok := t.targetOf(l); ok {
						if nm, isName := w.obj.(*gnolang.NameExpr); isName {
							written[string(nm.Name)] = true
						}
					}
				}
			case *gnolang.IncDecStmt:
				if w, ok := t.targetOf(x.X); ok {
					if nm, isName := w.obj.(*gnolang.NameExpr); isName {
						written[string(nm.Name)] = true
					}
				}
			default:
				unlisted(n, 0) // a write not seen infers no invariant, and the prover checks each one
			}
			return n, gnolang.TRANS_CONTINUE
		})
	}
	var out []string
	for _, name := range sortedKeys(written) {
		if !assigned[name] || defined[name] || !t.locals[name] {
			continue
		}
		v := ident(name)
		if r, ok := t.rename[name]; ok {
			v = r
		}
		if t.types[v] != "Ref" {
			continue
		}
		dn := t.declName(fd)
		if t.allOwn("fn:"+dn+":"+name, "fx:"+dn+":"+name) {
			out = append(out, fmt.Sprintf("invariant %s != null ==> rlm(%s) == 1 // inferred: owned(%s), by the points-to result", v, v, name))
		}
	}
	return out
}

// inferredLine is INFERRED: the owned clauses no author wrote.
func (t *translator) inferredLine() string {
	parts := t.inferredClauses()
	if len(parts) == 0 {
		return ""
	}
	return "INFERRED (owned clauses no author wrote: a requires is asserted at every call, a function or method value's included; an ensures holds by the points-to result): " +
		strings.Join(parts, "; ")
}

// inferredClauses are "F: requires owned(p)" and "F: ensures owned(result)".
func (t *translator) inferredClauses() []string {
	var out []string
	for _, fn := range sortedKeys(t.ownedReq) {
		for _, c := range t.ownedReq[fn] {
			out = append(out, fn+": requires "+c+" (inferred)")
		}
	}
	for _, fn := range sortedKeys(t.frameReq) {
		for _, c := range t.frameReq[fn] {
			out = append(out, fn+": requires "+c+" (inferred)")
		}
	}
	if t.owned != nil {
		for _, name := range sortedKeys(t.owned.results) {
			if len(t.owned.results[name]) > 0 && t.emittedName(name) {
				out = append(out, t.owned.gno[name]+": ensures owned(result) (inferred)")
			}
		}
	}
	sort.Strings(out)
	return out
}

// emittedName: the Viper method was translated (proved or assumed).
func (t *translator) emittedName(name string) bool {
	return slices.Contains(t.emitted, name)
}

var preOwnedRe = regexp.MustCompile(`The precondition of method (\w+) might not hold\. Assertion (.+?) might not hold`)

// ownedNote names an inferred owned clause a backend error is about, or "".
func ownedNote(line, generated, vpr string) string {
	if i := strings.Index(generated, "// inferred: "); i >= 0 && strings.Contains(generated, "owned(") {
		return " (" + strings.TrimSpace(generated[i+3:]) + ")"
	}
	m := preOwnedRe.FindStringSubmatch(line)
	if m == nil {
		return ""
	}
	for _, r := range methodRanges(vpr) {
		if r.name != m[1] {
			continue
		}
		lines := strings.Split(vpr, "\n")
		for n := r.start - 1; n < r.end && n < len(lines); n++ {
			l := strings.TrimSpace(lines[n])
			if l == "{" {
				break
			}
			if strings.HasPrefix(l, "requires "+m[2]+" // inferred: owned(") {
				return " (" + strings.TrimPrefix(l[strings.Index(l, "// ")+3:], "") + ", which " + m[1] + " owes)"
			}
		}
	}
	return ""
}
