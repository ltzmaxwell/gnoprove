package main

// The exposed set, heap half (gnoprove-realms.md §3): the objects of this realm
// that reached a holder, by flow and cumulatively, named by access path from a
// package variable ("tree", "instances[*].token"). Ew are those of /p/ or unnamed
// type: at every re-entry point they are forgotten, and an invariant naming
// one is refused.

import (
	"fmt"
	"go/types"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
)

func (t *translator) globalObj(name string) types.Object {
	if t.ti == nil || t.ti.pkg == nil {
		return nil
	}
	o := t.ti.pkg.Scope().Lookup(name)
	if _, ok := o.(*types.Var); !ok {
		return nil
	}
	return o
}

func (t *translator) eachNode(body gnolang.Body, f func(ns []gnolang.Node, n gnolang.Node)) {
	gnolang.Transcribe(&gnolang.BlockStmt{Body: body}, func(ns []gnolang.Node, _ gnolang.TransField, _ int,
		n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
		if stage == gnolang.TRANS_ENTER {
			f(ns, n)
		}
		return n, gnolang.TRANS_CONTINUE
	})
}

// refType: a value of typ can point at an object (not a bare number or string).
func refType(typ types.Type) bool {
	if typ == nil {
		return false
	}
	switch u := typ.Underlying().(type) {
	case *types.Basic:
		return false
	case *types.Struct:
		for i := 0; i < u.NumFields(); i++ {
			if refType(u.Field(i).Type()) {
				return true
			}
		}
		return false
	case *types.Array:
		return refType(u.Elem())
	}
	return true
}

// handsOver names the callee when the call gives its arguments to code that
// keeps them: a realm's function, or a function or interface value.
func (t *translator) handsOver(call *gnolang.CallExpr) string {
	if t.ti.denotesType(call.Func.GetSpan()) {
		return ""
	}
	switch f := call.Func.(type) {
	case *gnolang.NameExpr:
		if t.ownStaticCallee(call) {
			return ""
		}
		if _, builtin := types.Universe.Lookup(t.ti.builtin(f)).(*types.Builtin); builtin {
			return ""
		}
		if typ := t.ti.at(f.GetSpan()); typ != nil {
			if _, fv := typ.Underlying().(*types.Signature); fv && (t.ti.isGlobal(f.GetSpan()) || t.ti.isLocalVar(f.GetSpan()) || !t.declared[ident(string(f.Name))]) {
				return string(f.Name) + ", a function value"
			}
		}
	case *gnolang.SelectorExpr:
		var fn *types.Func
		if t.ti.isPackage(f.X.GetSpan()) {
			fn = t.ti.externFuncAt(f.GetSpan(), string(f.Sel))
		} else {
			fn = t.ti.methodOf(f.GetSpan(), string(f.Sel))
			if fn != nil {
				if sig, _ := fn.Type().(*types.Signature); sig != nil && sig.Recv() != nil && types.IsInterface(sig.Recv().Type()) {
					return callText(f) + ", an interface call"
				}
			}
		}
		if fn != nil && fn.Pkg() != nil && fn.Pkg() != t.ti.pkg && isRealmPath(fn.Pkg().Path()) {
			return callText(f) + ", another realm"
		}
		if fn == nil {
			if typ := t.ti.at(f.GetSpan()); typ != nil {
				if _, fv := typ.Underlying().(*types.Signature); fv {
					return callText(f) + ", a function value"
				}
			}
		}
	}
	return ""
}

var reEachBinder = regexp.MustCompile(`for each (\w+)(?:\s*,\s*(\w+))?\s+in\s+([\w.]+)\s*:`)
var reChain = regexp.MustCompile(`((?:object|obj|stored|bstored)\(\s*([\w.]+)\s*,[^()]*\)|[A-Za-z_]\w*)((?:\.[A-Za-z_]\w*|\[[^\[\]]*\])*)(\s*\()?`)

// clauseObjects are the objects whose contents a clause reads, by path, each
// with its spelling in the clause.
func (t *translator) clauseObjects(clause string, bound map[string]string) [][2]string {
	binders := map[string]string{}
	for k, v := range bound {
		binders[k] = v
	}
	for _, m := range reEachBinder.FindAllStringSubmatch(clause, -1) {
		v := m[1]
		if m[2] != "" {
			v = m[2]
		}
		binders[v] = m[3] + "[*]"
	}
	var out [][2]string
	for _, m := range reChain.FindAllStringSubmatchIndex(clause, -1) {
		whole := clause[m[0]:m[1]]
		base, segs := clause[m[2]:m[3]], ""
		if m[6] >= 0 {
			segs = clause[m[6]:m[7]]
		}
		var path string
		switch {
		case m[4] >= 0:
			path = clause[m[4]:m[5]] + "[*]"
		case binders[base] != "":
			path = binders[base]
		case t.pkgVarNames[gnolang.Name(base)]:
			path = base
		default:
			continue
		}
		call := m[8] >= 0
		parts := regexp.MustCompile(`\.[A-Za-z_]\w*|\[[^\[\]]*\]`).FindAllString(segs, -1)
		if call && len(parts) > 0 && strings.HasPrefix(parts[len(parts)-1], ".") {
			parts = parts[:len(parts)-1] // a method: its receiver is read
		}
		spell := base
		reads := [][2]string{}
		for _, s := range parts {
			reads = append(reads, [2]string{path, spell})
			spell += s
			if strings.HasPrefix(s, "[") {
				path += "[*]"
			} else {
				path += s
			}
		}
		pre := strings.TrimRight(clause[:m[0]], " ")
		// the chain itself is read only as an argument (sum(tree)), not in a
		// comparison of the pointer (obj(t, k) != nil); len and cap read the header
		// for slices, EXCEPT len(m) on a map reads the mutable backing entry count.
		// owns(x.f) and the like name the field's location, which is x's
		loc := regexp.MustCompile(`\b(owns|reads|acc)\($`).MatchString(pre)
		isLen := strings.HasSuffix(pre, "len(")
		isCap := strings.HasSuffix(pre, "cap(")
		if arg := strings.HasSuffix(pre, "(") || strings.HasSuffix(pre, ","); arg && !loc && !isCap && (!isLen || t.pathMayBeMap(path, base, parts)) {
			reads = append(reads, [2]string{path, spell})
		}
		_ = whole
		out = append(out, reads...)
	}
	return out
}

// pathMayBeMap reports whether the expression path (root `base` followed by
// selector/index segments `parts`) may denote a Go map, whose `len(m)` reads
// the mutable backing map cardinality rather than an owned slice header.
func (t *translator) pathMayBeMap(path, base string, parts []string) bool {
	if t.pt != nil {
		for _, o := range t.pt.objectsAt(path) {
			if typ := t.pt.objs[o].typ; typ != nil {
				if _, isMap := nonNil(typ).(*types.Map); isMap {
					return true
				}
			}
		}
	}
	if t.ti != nil && t.ti.pkg != nil {
		if obj := t.ti.pkg.Scope().Lookup(base); obj != nil {
			cur := obj.Type()
			for _, p := range parts {
				if cur == nil {
					break
				}
				cur = nonNil(cur)
				if ptr, ok := cur.(*types.Pointer); ok {
					cur = nonNil(ptr.Elem())
				}
				if strings.HasPrefix(p, "[") {
					switch u := cur.(type) {
					case *types.Slice:
						cur = u.Elem()
					case *types.Array:
						cur = u.Elem()
					case *types.Map:
						cur = u.Elem()
					default:
						cur = nil
					}
				} else if fld, ok := strings.CutPrefix(p, "."); ok {
					if st, ok := cur.(*types.Struct); ok {
						var found types.Type
						for i := 0; i < st.NumFields(); i++ {
							if st.Field(i).Name() == fld {
								found = st.Field(i).Type()
								break
							}
						}
						cur = found
					} else {
						cur = nil
					}
				}
			}
			if cur != nil {
				if _, isMap := nonNil(cur).(*types.Map); isMap {
					return true
				}
			}
		}
	}
	return false
}

var reGlobLoc = regexp.MustCompile(`^(?:globals\(\)\.glob_(\w+)|glob_(\w+)\(\))$`)
var reAlocBase = regexp.MustCompile(`aloc\(([^,]+)\.slice_arr`)

// vprPath is the access path a Viper reference expression spells, or "".
func vprPath(e string) string {
	e = strings.TrimSpace(e)
	if m := reGlobLoc.FindStringSubmatch(e); m != nil {
		return m[1] + m[2]
	}
	i := strings.LastIndex(e, ".")
	if i < 0 || strings.HasSuffix(e, ")") {
		return ""
	}
	base, field := vprPath(e[:i]), e[i+1:]
	if base == "" || strings.HasPrefix(field, "slice_") || strings.HasPrefix(field, "map_") {
		return ""
	}
	if strings.HasPrefix(field, "ptr_") {
		return base
	}
	if j := strings.LastIndex(field, "_"); j >= 0 {
		field = field[j+1:]
	}
	return base + "." + field
}

// locObject is the path of the object a held location belongs to, or "": a
// package variable's own slot or a slice header is the realm's, not an object.
func locObject(loc string) string {
	if q, ok := strings.CutPrefix(loc, quantPrefix); ok {
		if m := reAlocBase.FindStringSubmatch(q); m != nil {
			return vprPath(m[1])
		}
		return ""
	}
	if m := rePredInst.FindStringSubmatch(loc); m != nil && strings.HasSuffix(loc, ")") && !strings.HasPrefix(loc, "globals()") {
		arg := loc[len(m[0]):]
		depth, cut := 0, len(arg)-1
		for i, r := range arg {
			if r == '(' {
				depth++
			} else if r == ')' {
				depth--
			} else if r == ',' && depth == 0 {
				cut = i
				break
			}
		}
		return vprPath(arg[:cut])
	}
	i := strings.LastIndex(loc, ".")
	if i < 0 {
		return ""
	}
	field := loc[i+1:]
	if strings.HasPrefix(field, "slice_") || strings.HasPrefix(field, "glob_") {
		return ""
	}
	if strings.HasPrefix(field, "map_") {
		return vprPath(loc[:i])
	}
	if strings.HasPrefix(field, "ptr_") {
		return ""
	}
	return vprPath(loc[:i])
}

// exposedObjects builds and solves the package's points-to system, and notes
// one EXPOSED entry per exposed object a package variable reaches.
func (t *translator) exposedObjects(files []*gnolang.FileNode, srcs [][]string, tis []*typeIndex) {
	p := newPointsTo()
	p.own = func(pk *types.Package) bool { return t.isLocalPkg(pk) || t.ti != nil && pk == t.ti.pkg }
	t.pt, t.ptFuncs, t.ptTi = p, map[string]*gnolang.FuncDecl{}, map[string]*typeIndex{}
	t.ownSitePrefixes = map[string]bool{}
	for _, ti := range tis {
		if ti != nil && ti.self != "" {
			t.ownSitePrefixes[strings.ReplaceAll(ti.self, ".", "_")+":"] = true
		}
	}
	p.litResults, p.funcs = map[string]int{}, t.ptFuncs
	if ptDebug {
		p.visited, p.called = map[gnolang.Node]int{}, map[*gnolang.CallExpr]bool{}
		p.wired, p.argWired = map[gnolang.Node]bool{}, map[string]bool{}
		p.ifaceLib, p.mvWired = map[*gnolang.CallExpr]bool{}, map[string]bool{}
		t.ptFiles = files
	}
	type fn struct {
		fd    *gnolang.FuncDecl
		lines []string
		ti    *typeIndex
	}
	var fns []fn
	var decls []fn // package-level ValueDecls, by file
	var vds []*gnolang.ValueDecl
	for i, f := range files {
		t.lines, t.ti = srcs[i], tis[i]
		if t.ti == nil || t.ti.pkg == nil || t.stampMode() == "p" {
			continue
		}
		for _, d := range f.Decls {
			switch x := d.(type) {
			case *gnolang.FuncDecl:
				if x.Body != nil {
					fns = append(fns, fn{x, srcs[i], tis[i]})
					t.ptFuncs[t.declName(x)] = x
					t.ptTi[t.declName(x)] = tis[i]
				}
			case *gnolang.ValueDecl:
				if !x.Const {
					decls = append(decls, fn{nil, srcs[i], tis[i]})
					vds = append(vds, x)
				}
			}
		}
	}
	if len(fns)+len(vds) == 0 {
		return
	}
	saveLocals := t.locals
	t.locals = map[string]bool{}
	defer func() { t.locals = saveLocals }()
	for k, vd := range vds {
		t.lines, t.ti = decls[k].lines, decls[k].ti
		w := &ptWalk{t: t, p: p, fn: "pkg", gno: "a package initializer"}
		for i := range vd.NameExprs {
			name := string(vd.NameExprs[i].Name)
			o := t.globalObj(name)
			if o == nil {
				if i < len(vd.Values) && len(vd.Values) == len(vd.NameExprs) {
					w.eval(vd.Values[i]) // `var _ T = v`: wired all the same
				}
				continue
			}
			p.vars = append(p.vars, name)
			p.alloc("var:"+name, "gv:"+name, o.Type()) // the variable's own storage
			if exported(name) {
				p.exits = append(p.exits, ptExit{"var:" + name, "an exported package variable"})
			}
			if i < len(vd.Values) && len(vd.Values) == len(vd.NameExprs) {
				p.copyTo("var:"+name, w.eval(vd.Values[i]))
			}
		}
		if len(vd.Values) == 1 && len(vd.NameExprs) > 1 {
			if call, ok := vd.Values[0].(*gnolang.CallExpr); ok {
				for i := range vd.NameExprs {
					p.copyTo("var:"+string(vd.NameExprs[i].Name), w.call(call, i))
				}
			}
		}
	}
	src := map[string]fn{}
	for _, f := range fns {
		t.lines, t.ti = f.lines, f.ti
		t.ptFunc(p, f.fd)
		src[t.declName(f.fd)] = f
	}
	p.solve()
	for t.ptHeld(p, func(name string) (*gnolang.FuncDecl, []string, *typeIndex) {
		f := src[name]
		return f.fd, f.lines, f.ti
	}) {
		p.solve()
	}
	t.tb = t.typeExits(files, srcs, tis) // measured beside the flow (typebound.go)
	if v := os.Getenv("GNOPROVE_TYPEBOUND"); v == "1" || v == "2" {
		t.applyTypeBound(p, t.tb) // the measurement of the type bound as the rule (oracle/T104_TYPEBOUND)
	}
	seen := map[string]bool{}
	for _, o := range sortedKeys(p.exposed) {
		e := p.exposed[o]
		if o == extObj || o == extFresh || e[1] == "" || seen[e[1]] {
			continue
		}
		seen[e[1]] = true
		t.noteExposed(fmt.Sprintf("%s (%s)", e[1], e[0]))
	}
}

// ptFunc wires one function: its body, its exits as an entry, and what leaves
// its frame (escaping literals' captures, &x, method-value receivers).
func (t *translator) ptFunc(p *pointsTo, fd *gnolang.FuncDecl) {
	name := t.declName(fd)
	gno := gnoDisplayName(fd)
	w := &ptWalk{t: t, p: p, fn: "fn:" + name, gno: gno}
	w.stmts(fd.Body, "fn:"+name+":result", &fd.Type)
	if exported(gno) || t.escapes[name] {
		t.ptOutside(p, fd, "returned by "+gno)
	}
	t.ptFrameExits(p, fd, w)
}

// ptOutside wires fd's copy as called from outside, once: what it allocates
// for an outside caller is not what the realm's own calls allocate.
func (t *translator) ptOutside(p *pointsTo, fd *gnolang.FuncDecl, how string) {
	name := t.declName(fd)
	if p.outside[name] {
		return
	}
	p.outside[name] = true
	x := &ptWalk{t: t, p: p, fn: "fx:" + name, gno: gnoDisplayName(fd), ctx: "@x"}
	x.stmts(fd.Body, "fx:"+name+":result", &fd.Type)
	for j := 0; j < max(len(fd.Type.Results), 1); j++ {
		p.exits = append(p.exits, ptExit{fmt.Sprintf("fx:%s:result:%d", name, j), how})
	}
	for _, q := range fd.Type.Params {
		p.add("fx:"+name+":"+string(q.Name), extFresh)
	}
	if fd.IsMethod {
		p.add("fx:"+name+":"+string(fd.Recv.Name), extFresh)
	}
	t.ptFrameExits(p, fd, x)
}

// ptHeld is one round of the fixpoint between the flow and the exposure: a
// held own object is the receiver of its type's exported methods (rule #1:
// they run under V for the holder); a held function value may be called; a
// held literal's captures and results leave. True when it wired anything new.
func (t *translator) ptHeld(p *pointsTo, decl func(string) (*gnolang.FuncDecl, []string, *typeIndex)) bool {
	saveLines, saveTi := t.lines, t.ti
	defer func() { t.lines, t.ti = saveLines, saveTi }()
	changed := false
	outside := func(name, how string) *gnolang.FuncDecl {
		fd, lines, ti := decl(name)
		if fd == nil {
			return nil
		}
		if !p.outside[name] {
			t.lines, t.ti = lines, ti
			t.ptOutside(p, fd, how)
			changed = true
		}
		return fd
	}
	recvTo := func(fd *gnolang.FuncDecl, key, from string, obj bool) {
		if fd == nil || !fd.IsMethod || fd.Recv.Name == "" || fd.Recv.Name == "_" || p.live[key] {
			return
		}
		p.live[key], changed = true, true
		cell := "fx:" + t.declName(fd) + ":" + string(fd.Recv.Name)
		if obj {
			p.add(cell, from)
		} else {
			p.copyTo(cell, from)
		}
	}
	for _, cb := range p.callbacks { // a library calls a callback with what it likes
		for _, o := range sortedKeys(p.pts[cb.fn]) {
			for _, q := range p.heldParams(o) {
				changed = p.add(q, extFresh) || changed
			}
		}
	}
	for _, o := range sortedKeys(p.exposed) {
		if o == extObj || o == extFresh {
			continue
		}
		how := p.exposed[o][0]
		switch {
		case strings.HasPrefix(o, "fnval:"):
			fd := outside(fnvalName(o), "returned by "+fnvalName(o)+", a function value held outside")
			if recv, ok := p.mvRecv[o]; ok {
				recvTo(fd, "mv|"+o, recv, false)
			}
		case p.lits[o]:
			for _, q := range p.litParams[o] { // its holder calls it with anything
				changed = p.add(q, extFresh) || changed
			}
			if ex := p.litExits[o]; len(ex) > 0 && !p.live["lit|"+o] {
				p.live["lit|"+o], changed = true, true
				for _, e := range ex {
					p.exits = append(p.exits, ptExit{e.cell, e.how + ", and it left the realm by " + how})
				}
			}
		default:
			if p.ewHeld(o) { // a holder may write any of its fields (borrow rule #2): the Ew havoc
				for _, f := range p.allFields(o) {
					changed = p.add(p.fieldCell(o, f), extObj) || changed
				}
			}
			for _, r := range p.methodReceivers(o, 0) {
				n := p.namedOf(r)
				for i := 0; n != nil && i < n.NumMethods(); i++ {
					m := n.Method(i)
					sig, _ := m.Type().(*types.Signature)
					if !m.Exported() || sig == nil || sig.Recv() == nil {
						continue
					}
					name := methodName(t.typeNameOf(sig.Recv().Type()), m.Name())
					recvTo(outside(name, "returned by "+name), "recv|"+r+"|"+name, r, true)
				}
			}
		}
	}
	return changed
}

// ewHeld: o is an exposed object of a /p/ or unnamed type a holder can write.
func (p *pointsTo) ewHeld(o string) bool {
	if o == extObj || strings.HasPrefix(o, "fnval:") || p.lits[o] || p.ownTyped(o) {
		return false
	}
	typ := p.objs[o].typ
	if typ == nil {
		return false
	}
	if ptr, ok := typ.Underlying().(*types.Pointer); ok {
		typ = ptr.Elem()
	}
	switch typ.Underlying().(type) {
	case *types.Struct, *types.Array, *types.Slice, *types.Map:
		return true
	}
	return false
}

// allFields are o's field names, or its contents ("[*]", a map's keys "[k]").
func (p *pointsTo) allFields(o string) []string {
	typ := p.objs[o].typ
	if ptr, ok := typ.Underlying().(*types.Pointer); ok {
		typ = ptr.Elem()
	}
	switch u := typ.Underlying().(type) {
	case *types.Struct:
		var out []string
		for i := 0; i < u.NumFields(); i++ {
			out = append(out, u.Field(i).Name())
		}
		return out
	case *types.Map:
		return []string{"[*]", "[k]"}
	}
	return []string{"[*]"}
}

// ptFrameExits: what leaves fd's frame in w's copy (escaping literals'
// captures and results, &x, method-value receivers).
func (t *translator) ptFrameExits(p *pointsTo, fd *gnolang.FuncDecl, w *ptWalk) {
	t.escapeScan(fd)
	exitOut := func(cell, how string) {
		if cell != "" {
			p.exits = append(p.exits, ptExit{cell, how})
		}
	}
	out := exitOut
	for x, why := range t.litEsc {
		held := why == ""
		if held {
			// kept by an own callee: its exits wait for the flow to expose it
			why = "handed to an own function"
			out = func(cell, how string) {
				if cell != "" {
					p.litExits[w.site(x)] = append(p.litExits[w.site(x)], ptExit{cell, how})
				}
			}
		}
		at := fmt.Sprintf("captured by the literal at %s:%d, %s", t.ti.self, x.GetSpan().Pos.Line, why)
		inner := declaredIn(x)
		t.eachNode(x.Body, func(_ []gnolang.Node, n gnolang.Node) {
			if nm, ok := n.(*gnolang.NameExpr); ok && !inner[string(nm.Name)] {
				if c := w.localCell(nm); strings.HasPrefix(c, w.fn+":") {
					out(c, at) // a capture; a package variable is the realm's own
				}
			}
		})
		for j := 0; j < 4; j++ {
			out(fmt.Sprintf("lit:%s:%d", w.site(x), j), "returned by the literal at "+fmt.Sprintf("%s:%d, %s", t.ti.self, x.GetSpan().Pos.Line, why))
		}
		if held {
			out = exitOut
		}
	}
	for x, why := range t.refEsc {
		if why != "" {
			out(w.eval(x.X), "its address "+why)
		}
	}
	for x, why := range t.mvEsc {
		if why != "" {
			out(w.eval(x.X), "the receiver of the method value ."+string(x.Sel)+", "+why)
		}
	}
}

// ewObj: the object is exposed and of a /p/ or unnamed type (borrow rule #2
// lets a holder write it); its type for the message.
func (t *translator) ewObj(o string) (string, bool) {
	if t.pt == nil || o == extObj {
		return "", false
	}
	if _, out := t.pt.exposed[o]; !out {
		return "", false
	}
	typ := t.pt.objs[o].typ
	if typ == nil {
		return "", false
	}
	if ptr, ok := typ.Underlying().(*types.Pointer); ok {
		typ = ptr.Elem()
	}
	qual := func(q *types.Package) string { return q.Name() }
	if n, ok := types.Unalias(typ).(*types.Named); ok && n.Obj().Pkg() != nil {
		pk := n.Obj().Pkg()
		if t.isLocalPkg(pk) || pk == t.ti.pkg || isRealmPath(pk.Path()) {
			return "", false
		}
		return types.TypeString(n, qual), true
	}
	switch typ.Underlying().(type) {
	case *types.Basic, *types.Signature, *types.Interface:
		return "", false
	}
	return types.TypeString(typ, qual), true
}

// outWrites: a holder may write o itself, or have a library write it: an
// element of a slice, or what a pointer to a number or a string points to, by
// its address. Its type for the message.
func (t *translator) outWrites(o string) (string, bool) {
	if typ, ew := t.ewObj(o); ew {
		return typ, true
	}
	if t.pt == nil || o == extObj || t.pt.objs[o].typ == nil {
		return "", false
	}
	if _, out := t.pt.exposed[o]; !out {
		return "", false
	}
	typ := t.pt.objs[o].typ
	if ptr, ok := typ.Underlying().(*types.Pointer); ok {
		if _, basic := ptr.Elem().Underlying().(*types.Basic); basic {
			return t.shortType(typ), t.nameable(ptr.Elem())
		}
		typ = ptr.Elem()
	}
	sl, ok := typ.Underlying().(*types.Slice)
	return t.shortType(typ), ok && t.nameable(sl.Elem())
}

// refuseEwInvariants refuses each realm invariant, type invariant, or rule
// (whether written inline, indented, in `/*@ ... @*/`, or in a sidecar `-spec`
// file) whose terms reach an exposed object of a /p/ or unnamed type.
func (t *translator) refuseEwInvariants() {
	if t.pt == nil {
		return
	}
	premised := map[string]bool{} // the fresh-argument premise, once per variable
	seenClause := map[string]bool{}
	checkClause := func(lineNo int, clause string) {
		clause = strings.TrimSpace(clause)
		if clause == "" || seenClause[clause] {
			return
		}
		seenClause[clause] = true
		bounds := []map[string]string{nil}
		body := clause
		if m := typeInvRe.FindStringSubmatch(clause); m != nil {
			bounds, body = nil, m[3]
			binder := m[2]
			if binder == "" {
				if sm := regexp.MustCompile(`\b([A-Za-z_]\w*)\.`).FindStringSubmatch(body); sm != nil {
					binder = sm[1]
				}
			}
			for _, o := range sortedKeys(t.pt.exposed) {
				if typ := t.pt.objs[o].typ; typ != nil && strings.TrimPrefix(t.typeNameOf(typ), "*") == m[1] {
					bounds = append(bounds, map[string]string{binder: "@" + o})
				}
			}
		}
		for _, b := range bounds {
			for _, c := range t.clauseObjects(body, b) {
				for _, o := range t.pt.objectsAt(c[0]) {
					if o == extObj {
						t.errorf(gnolang.Span{Pos: gnolang.Pos{Line: lineNo}},
							"unsupported: invariant %s names %s, which may hold an object from another realm (a library result, a realm call's result or a holder's write) that changes between transactions; drop it or restate it over what this realm allocates",
							clause, c[1])
						return
					}
					if o == extFresh {
						if !premised[c[1]] {
							premised[c[1]] = true
							p := fmt.Sprintf("%s: %s holds only objects passed to this realm's entries: unreal at entry and this realm's once stored (fresh-argument premise, gno-interrealm-v2 §3.2); a caller realm passing a persisted object of its own is outside this certificate", t.pkg, c[1])
							if freshOracleSrc != "" {
								if !slices.Contains(t.oracleChecked, p) {
									t.oracleChecked = append(t.oracleChecked, p)
								}
							} else if !slices.Contains(t.premises, p) {
								t.premises = append(t.premises, p)
							}
						}
						continue
					}
					typ, ew := t.outWrites(o)
					if !ew {
						continue
					}
					e := t.pt.exposed[o]
					how := e[0]
					if e[1] != "" && e[1] != c[1] && !strings.HasPrefix(e[0], "stored into") {
						how += " (as " + e[1] + ")"
					}
					t.errorf(gnolang.Span{Pos: gnolang.Pos{Line: lineNo}}, "unsupported: invariant %s names %s, which left the realm by %s and may change between transactions (borrow rule #2); state it as a type invariant of %s (T105+) or drop it",
						clause, c[1], how, typ)
					return
				}
			}
		}
	}
	for i, line := range t.lines {
		rest, ok := strings.CutPrefix(strings.TrimSpace(line), "// @")
		if !ok {
			continue
		}
		trimmed := strings.TrimSpace(rest)
		if clause, ok := strings.CutPrefix(trimmed, "invariant "); ok {
			checkClause(i+1, clause)
		} else if r, ok := parseEntryRule(trimmed, 0); ok {
			checkClause(i+1, r.expr)
		}
	}
	// Also inspect all parsed invariants, type invariants, and rules so
	// `/*@ ... @*/` blocks and sidecar `-spec` files can never bypass this check.
	for _, inv := range t.invariants {
		checkClause(0, inv)
	}
	for _, rule := range t.entryRules {
		checkClause(0, rule.expr)
	}
	for _, ti := range t.tinv.invs {
		checkClause(ti.line, fmt.Sprintf("%s(%s): %s", ti.typ, ti.binder, ti.clause))
	}
}

// ewHeld are the held locations that lie in an exposed object of Ew.
func (t *translator) ewHeld(held []string) []string {
	var out []string
	if t.pt == nil {
		return nil
	}
	for _, h := range held {
		loc := accLocation(h)
		if path := locObject(loc); path != "" {
			for _, o := range t.pt.objectsAt(path) {
				if _, ew := t.outWrites(o); ew {
					out = append(out, loc)
					break
				}
			}
		}
	}
	return out
}
