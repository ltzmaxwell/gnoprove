package main

// The exposed set, frame half (gnoprove-realms.md §3): a literal or a local's
// address that leaves the frame is held by code that can run at any re-entry
// point, so there the captured cells and the escaped slots are forgotten.

import (
	"fmt"
	"go/types"
	"maps"
	"slices"
	"strings"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
)

// escCell is a local's slot whose address left the frame: loc is the cell
// location, gno the local, why how it left. sites are the calls it left by;
// none means it may have left anywhere.
type escCell struct {
	loc, gno, why string
	typ           types.Type
	sites         []gnolang.Expr
}

// escapeScan finds, in fd's body, each function literal and &local whose
// value may leave the frame, with how it left ("" when it stays).
func (t *translator) escapeScan(fd *gnolang.FuncDecl) {
	t.inCall = map[string]bool{}
	t.litEsc, t.refEsc = map[*gnolang.FuncLitExpr]string{}, map[*gnolang.RefExpr]string{}
	t.litStays = map[*gnolang.FuncLitExpr]bool{}
	t.mvEsc = map[*gnolang.SelectorExpr]string{}
	t.stmtOf, t.straight = map[gnolang.Expr]gnolang.Span{}, true
	t.escEnv, t.escCells = map[string]string{}, nil
	if fd == nil || fd.Body == nil || t.ti == nil {
		return
	}
	onlyLits := t.stampMode() == "p"
	fname := gnoDisplayName(fd)
	body := gnolang.Body(fd.Body)
	gnolang.Transcribe(&gnolang.BlockStmt{Body: body}, func(ns []gnolang.Node, ftype gnolang.TransField, idx int,
		n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
		if stage != gnolang.TRANS_ENTER {
			return n, gnolang.TRANS_CONTINUE
		}
		t.noteOrder(ns, n)
		switch x := n.(type) {
		case *gnolang.FuncLitExpr:
			t.litHanded = false
			t.litEsc[x] = t.valueFlow(ns, ftype, idx, body, fname, false, 0)
			if t.litEsc[x] == "" {
				t.litStays[x] = !t.litHanded
				t.litEsc[x] = t.litHeld(x) // an own callee kept it, and handed it out
			}
		case *gnolang.RefExpr:
			rootName := refRootName(x.X)
			if rootName != nil && !t.ti.isGlobal(rootName.GetSpan()) {
				why := t.valueFlow(ns, ftype, idx, body, fname, true, 0)
				if onlyLits && strings.HasPrefix(why, "returned by ") {
					why = ""
				}
				if why != "" {
					t.refEsc[x] = why
				}
			}
		case *gnolang.SelectorExpr:
			// a method value carries its receiver: &x for a pointer method on a local
			if ftype != gnolang.TRANS_CALL_FUNC && !t.ti.isPackage(x.X.GetSpan()) && t.ti.methodOf(x.GetSpan(), string(x.Sel)) != nil {
				why := t.valueFlow(ns, ftype, idx, body, fname, false, 0)
				if onlyLits && strings.HasPrefix(why, "returned by ") {
					why = ""
				}
				if why != "" {
					t.mvEsc[x] = why
				}
			} else if ftype == gnolang.TRANS_CALL_FUNC && !t.ti.isPackage(x.X.GetSpan()) {
				// Method call `s.Expose()` / `p.Expose()`: when a pointer-receiver method
				// may escape its receiver (an implicit `&s` passed to a foreign method, or
				// any local/pointer receiver passed to an own escaping method), mark it as
				// escaped even without an explicit `&` at the call site.
				if _, isRef := x.X.(*gnolang.RefExpr); !isRef {
					if m := t.ti.methodOf(x.GetSpan(), string(x.Sel)); m != nil {
						sig, _ := m.Type().(*types.Signature)
						if sig != nil && sig.Recv() != nil && (isPointer(sig.Recv().Type()) || isRefCarrying(sig.Recv().Type())) {
							implicitAddr := !isPointer(t.ti.at(x.X.GetSpan())) && isPointer(sig.Recv().Type())
							escapes := m.Pkg() != t.ti.pkg && implicitAddr
							if m.Pkg() == t.ti.pkg && len(ns) >= 1 {
								if call, ok := ns[len(ns)-1].(*gnolang.CallExpr); ok && call.Func == x {
									escapes = t.ownCalleeMayEscapeRecv(call)
								}
							}
							if escapes {
								if root := refRootName(x.X); root != nil && !t.ti.isGlobal(root.GetSpan()) {
									call, ok := ns[len(ns)-1].(*gnolang.CallExpr)
									t.mvEsc[x] = t.callWay("the receiver of "+callText(x), ok && (m.Pkg() == t.ti.pkg || t.libraryCall(call)))
								}
							}
						}
					}
				}
			}
		case *gnolang.NameExpr, *gnolang.IndexExpr, *gnolang.StarExpr, *gnolang.TypeAssertExpr, *gnolang.CallExpr:
			// these read a value, and give no slot of a local a second name
		case *gnolang.SliceExpr:
			// a sliced array lives in a header, which a call that may reach it refuses
		case *gnolang.CompositeLitExpr, *gnolang.KeyValueExpr:
			// each part is a value of its own, and is looked at
		default:
			unlisted(n, kValue) // only a value can hold a slot or a literal
		}
		return n, gnolang.TRANS_CONTINUE
	})
}

// noteOrder records the statement each call and selector sits in, and whether
// the body runs straight down: with a loop, a goto, a defer or a literal, what
// is written later may run earlier.
func (t *translator) noteOrder(ns []gnolang.Node, n gnolang.Node) {
	switch x := n.(type) {
	case *gnolang.ForStmt, *gnolang.RangeStmt, *gnolang.DeferStmt, *gnolang.FuncLitExpr:
		t.straight = false
	case *gnolang.BranchStmt:
		if x.Op == gnolang.GOTO {
			t.straight = false
		}
	case *gnolang.ReturnStmt: // no line runs after it
	case *gnolang.CallExpr, *gnolang.SelectorExpr:
		for i := len(ns) - 1; i >= 0; i-- {
			if st, ok := ns[i].(gnolang.Stmt); ok {
				t.stmtOf[n.(gnolang.Expr)] = st.GetSpan()
				return
			}
		}
	default:
		unlisted(n, kLoops|kJumps) // only what runs a line before one above it
	}
}

// leftBefore: the cell may have left the frame when call runs. Only a leak in
// a later statement of a straight body is still to come.
func (t *translator) leftBefore(c escCell, call *gnolang.CallExpr) bool {
	at, ok := t.stmtOf[call]
	if !t.straight || !ok || at.IsZero() || len(c.sites) == 0 {
		return true
	}
	return slices.ContainsFunc(c.sites, func(site gnolang.Expr) bool {
		s, ok := t.stmtOf[site]
		return !ok || s.IsZero() || at.End.Compare(s.Pos) > 0
	})
}

// addEscCell notes a slot that left the frame by site (nil: anywhere).
func (t *translator) addEscCell(c escCell, site gnolang.Expr) {
	i := slices.IndexFunc(t.escCells, func(e escCell) bool { return e.loc == c.loc })
	switch {
	case i < 0:
		if site != nil {
			c.sites = []gnolang.Expr{site}
		}
		t.escCells = append(t.escCells, c)
	case site == nil:
		t.escCells[i].sites = nil
	case len(t.escCells[i].sites) > 0:
		t.escCells[i].sites = append(t.escCells[i].sites, site)
	}
}

// refRootName returns the root local *NameExpr under a RefExpr target (such as
// x in &x, b in &b.f, or s in &s[i]), or nil if none.
func refRootName(e gnolang.Expr) *gnolang.NameExpr {
	for {
		switch x := e.(type) {
		case *gnolang.NameExpr:
			return x
		case *gnolang.SelectorExpr:
			e = x.X
		case *gnolang.IndexExpr:
			e = x.X
		case *gnolang.RefExpr:
			e = x.X
		case *gnolang.StarExpr:
			e = x.X
		default:
			return nil
		}
	}
}

// litHeld is how the literal x left the realm by the points-to flow, though
// its frame only handed it to an own function; "" when it stays.
func (t *translator) litHeld(x *gnolang.FuncLitExpr) string {
	if t.pt == nil {
		return ""
	}
	sp := x.GetSpan()
	for _, ctx := range []string{"", "@x"} {
		o := fmt.Sprintf("%s:%d:%d%s", strings.ReplaceAll(t.ti.self, ".", "_"), sp.Pos.Line, sp.Pos.Column, ctx)
		if t.pt.live["lit|"+o] {
			return "handed to an own function, and it left the realm by " + t.pt.exposed[o][0]
		}
	}
	return ""
}

// valueFlow is how the value at the end of ns leaves the frame, or "": called
// in place, passed to this package's own function, or bound to a local whose
// every use keeps it. ptr: the value is a pointer, which a deref or a field
// access through keeps.
func (t *translator) valueFlow(ns []gnolang.Node, ftype gnolang.TransField, idx int, body gnolang.Body,
	fname string, ptr bool, depth int) string {
	if len(ns) == 0 {
		return "used as a value"
	}
	at := func(n gnolang.Node) string {
		return fmt.Sprintf("%s:%d", t.ti.self, n.GetSpan().Pos.Line)
	}
	switch p := ns[len(ns)-1].(type) {
	case *gnolang.CallExpr:
		if ftype == gnolang.TRANS_CALL_FUNC {
			return ""
		}
		if t.ownStaticCallee(p) {
			if ptr && t.ownCalleeMayEscapePtr(p) || !ptr && t.ownCalleeMayEscapeFunc(p, idx) {
				return t.callWay("handed to "+callText(p.Func), true)
			}
			t.litHanded = true
			return "" // its contract carries what it is handed
		}
		// a library function may store it in an object a holder reaches
		return t.callWay("handed to "+callText(p.Func), t.libraryCall(p))
	case *gnolang.StarExpr:
		if ptr {
			return ""
		}
	case *gnolang.SelectorExpr:
		if ptr && ftype == gnolang.TRANS_SELECTOR_X {
			if m := t.ti.methodOf(p.GetSpan(), string(p.Sel)); m != nil {
				if m.Pkg() != t.ti.pkg {
					lib := false
					if len(ns) >= 2 {
						call, ok := ns[len(ns)-2].(*gnolang.CallExpr)
						lib = ok && call.Func == p && t.libraryCall(call)
					}
					return t.callWay("the receiver of "+callText(p), lib)
				}
				if len(ns) >= 2 {
					if call, ok := ns[len(ns)-2].(*gnolang.CallExpr); ok && call.Func == p {
						if t.ownCalleeMayEscapeRecv(call) {
							return t.callWay("the receiver of "+callText(p), true)
						}
						return ""
					}
				}
				return "the receiver of " + callText(p)
			}
			return ""
		}
	case *gnolang.ReturnStmt:
		return "returned by " + fname
	case *gnolang.AssignStmt:
		if ftype == gnolang.TRANS_ASSIGN_RHS && len(p.Lhs) == len(p.Rhs) && idx < len(p.Lhs) {
			if nm, ok := p.Lhs[idx].(*gnolang.NameExpr); ok && !t.ti.isGlobal(nm.GetSpan()) {
				if nm.Name == "_" {
					return ""
				}
				return t.localFlow(string(nm.Name), nm, body, fname, ptr, depth)
			}
			return "stored into " + exprSrc(p.Lhs[idx]) + " at " + at(p)
		}
	case *gnolang.ValueDecl:
		if !p.Const && len(p.NameExprs) == len(p.Values) && idx < len(p.NameExprs) {
			nm := &p.NameExprs[idx]
			return t.localFlow(string(nm.Name), nm, body, fname, ptr, depth)
		}
	default:
		unlisted(p, 0) // "used as a value": it may leave
	}
	return "used as a value at " + at(ns[len(ns)-1])
}

// libraryCall: call runs the code of one /p/ function or method, known here.
func (t *translator) libraryCall(call *gnolang.CallExpr) bool {
	sel, ok := call.Func.(*gnolang.SelectorExpr)
	if !ok || t.handsOver(call) != "" {
		return false
	}
	fn := t.ti.methodOf(sel.GetSpan(), string(sel.Sel))
	if t.ti.isPackage(sel.X.GetSpan()) {
		fn = t.ti.externFuncAt(sel.GetSpan(), string(sel.Sel))
	}
	return fn != nil && fn.Pkg() != nil && fn.Pkg() != t.ti.pkg && !isRealmPath(fn.Pkg().Path())
}

// callWay is why; it notes whether every value that left so went into a call the
// flow follows: of our own function, whose exits are looked at in its body, or
// of a library, which keeps nothing (ptLib).
func (t *translator) callWay(why string, followed bool) string {
	was, seen := t.inCall[why]
	t.inCall[why] = followed && (was || !seen)
	return why
}

// localFlow is valueFlow for a value bound to the local name: the first use
// of it that lets the value go.
func (t *translator) localFlow(name string, def *gnolang.NameExpr, body gnolang.Body, fname string, ptr bool, depth int) string {
	if depth > 3 {
		return "bound to " + name
	}
	why := ""
	gnolang.Transcribe(&gnolang.BlockStmt{Body: body}, func(ns []gnolang.Node, ftype gnolang.TransField, idx int,
		n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
		if why != "" && !t.inCall[why] || stage != gnolang.TRANS_ENTER {
			return n, gnolang.TRANS_CONTINUE
		}
		x, ok := n.(*gnolang.NameExpr)
		if !ok || string(x.Name) != name || x.GetSpan() == def.GetSpan() || ftype == gnolang.TRANS_ASSIGN_LHS {
			return n, gnolang.TRANS_CONTINUE
		}
		if w := t.valueFlow(ns, ftype, idx, body, fname, ptr, depth+1); w != "" && (why == "" || !t.inCall[w]) {
			why = w
		}
		return n, gnolang.TRANS_CONTINUE
	})
	return why
}

// ownCalleeMayEscapeRecv: calling this own method may let its receiver out. It
// cannot when the body only ever reads plain values through the receiver's name.
func (t *translator) ownCalleeMayEscapeRecv(call *gnolang.CallExpr) bool {
	if sel, ok := call.Func.(*gnolang.SelectorExpr); ok && !t.ti.denotesType(sel.X.GetSpan()) {
		callee := t.methodCallee(sel)
		for _, f := range t.pkgFiles {
			for _, d := range f.Decls {
				if fd, ok := d.(*gnolang.FuncDecl); ok && fd.IsMethod && t.declName(fd) == callee && t.recvReadPlain(fd) {
					return false
				}
			}
		}
	}
	return t.ownCalleeMayEscapePtr(call)
}

// recvReadPlain: every use of fd's receiver is a field path r.a.b ending in a
// basic value, outside any literal and never under &.
func (t *translator) recvReadPlain(fd *gnolang.FuncDecl) bool {
	if len(fd.Body) == 0 {
		return false
	}
	plain := true
	gnolang.Transcribe(&gnolang.BlockStmt{Body: fd.Body}, func(ns []gnolang.Node, _ gnolang.TransField, _ int,
		n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
		nm, ok := n.(*gnolang.NameExpr)
		if stage != gnolang.TRANS_ENTER || !ok || nm.Name != fd.Recv.Name {
			return n, gnolang.TRANS_CONTINUE
		}
		i, top := len(ns)-1, gnolang.Expr(nm)
		for ; i >= 0; i-- {
			sel, ok := ns[i].(*gnolang.SelectorExpr)
			if !ok || sel.X != top || t.ti.methodOf(sel.GetSpan(), string(sel.Sel)) != nil {
				break
			}
			top = sel
		}
		typ := t.ti.at(top.GetSpan())
		_, field := top.(*gnolang.SelectorExpr)
		if !field || typ == nil || i < 0 {
			plain = false
			return n, gnolang.TRANS_CONTINUE
		}
		_, basic := typ.Underlying().(*types.Basic)
		_, addr := ns[i].(*gnolang.RefExpr)
		_, method := ns[i].(*gnolang.SelectorExpr)
		if !basic || isRefCarrying(typ) || addr || method ||
			slices.ContainsFunc(ns, func(p gnolang.Node) bool { _, lit := p.(*gnolang.FuncLitExpr); return lit }) {
			plain = false
		}
		return n, gnolang.TRANS_CONTINUE
	})
	return plain
}

// placeKeeps: a write to the place l may keep a pointer, in it or as the key of
// a map entry.
func (t *translator) placeKeeps(l gnolang.Expr) bool {
	if ix, ok := l.(*gnolang.IndexExpr); ok {
		if kt := t.ti.at(ix.Index.GetSpan()); kt == nil || isRefCarrying(kt) {
			return true
		}
	}
	lt := t.ti.at(l.GetSpan())
	return lt == nil || isRefCarrying(lt)
}

// ownCalleeMayEscapePtr reports whether calling an own static function/method
// with a local pointer argument (&x) may store, return, capture, or forward
// that pointer beyond the call frame.
func (t *translator) ownCalleeMayEscapePtr(call *gnolang.CallExpr) bool {
	if call == nil || t.ti == nil || len(t.pkgFiles) == 0 {
		return true
	}
	findDecl := func(c *gnolang.CallExpr) *gnolang.FuncDecl {
		switch fn := c.Func.(type) {
		case *gnolang.NameExpr:
			for _, f := range t.pkgFiles {
				for _, d := range f.Decls {
					if fd, ok := d.(*gnolang.FuncDecl); ok && !fd.IsMethod && fd.Name == fn.Name {
						return fd
					}
				}
			}
		case *gnolang.SelectorExpr:
			callee := t.methodCallee(fn)
			for _, f := range t.pkgFiles {
				for _, d := range f.Decls {
					if fd, ok := d.(*gnolang.FuncDecl); ok && fd.IsMethod && t.declName(fd) == callee {
						return fd
					}
				}
			}
		default:
			unlisted(fn, 0) // no callee: what it is handed may leave
		}
		return nil
	}
	visited := map[*gnolang.FuncDecl]bool{}
	var checkFD func(fd *gnolang.FuncDecl) bool
	checkFD = func(fd *gnolang.FuncDecl) bool {
		if fd == nil {
			return true
		}
		if visited[fd] {
			return false
		}
		visited[fd] = true
		if len(fd.Body) == 0 {
			return true
		}
		escapes := false
		gnolang.Transcribe(&gnolang.BlockStmt{Body: fd.Body}, func(ns []gnolang.Node, ftype gnolang.TransField, _ int,
			n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
			if stage != gnolang.TRANS_ENTER || escapes {
				return n, gnolang.TRANS_CONTINUE
			}
			switch x := n.(type) {
			case *gnolang.FuncLitExpr:
				escapes = true
			case *gnolang.AssignStmt:
				for _, l := range x.Lhs {
					switch lh := l.(type) {
					case *gnolang.NameExpr:
						if t.pkgVarNames[lh.Name] {
							escapes = true
						}
					case *gnolang.SelectorExpr, *gnolang.IndexExpr, *gnolang.StarExpr:
						if t.placeKeeps(lh) {
							escapes = true
						}
					default:
						unlisted(lh, kAny) // nothing else stands on the left
					}
				}
			case *gnolang.IncDecStmt: // m[p]++ keeps p
				if _, ok := x.X.(*gnolang.IndexExpr); ok && t.placeKeeps(x.X) {
					escapes = true
				}
			case *gnolang.RangeStmt:
				for _, l := range []gnolang.Expr{x.Key, x.Value} {
					switch lh := l.(type) {
					case *gnolang.NameExpr:
						if t.pkgVarNames[lh.Name] {
							escapes = true
						}
					case *gnolang.SelectorExpr, *gnolang.IndexExpr, *gnolang.StarExpr:
						if t.placeKeeps(lh) {
							escapes = true
						}
					default:
						unlisted(lh, kAny) // nothing else is a range's key or value
					}
				}
			case *gnolang.ReturnStmt:
				for _, r := range x.Results {
					if rt := t.ti.at(r.GetSpan()); rt == nil || isRefCarrying(rt) {
						escapes = true
						return n, gnolang.TRANS_CONTINUE
					}
				}
				if len(x.Results) == 0 && fd.Type.Results != nil {
					for _, res := range fd.Type.Results {
						if rt := t.ti.at(res.GetSpan()); rt == nil || isRefCarrying(rt) {
							escapes = true
							return n, gnolang.TRANS_CONTINUE
						}
					}
				}
			case *gnolang.CallExpr:
				switch t.ti.builtin(x.Func) {
				case "len", "cap", "panic", "min", "max":
					return n, gnolang.TRANS_CONTINUE
				}
				if sub := findDecl(x); sub != nil {
					if checkFD(sub) {
						escapes = true
					}
				} else {
					escapes = true
				}
			default:
				unlisted(n, kWrites|kHands) // only what stores or hands over; a local name stays
			}
			return n, gnolang.TRANS_CONTINUE
		})
		return escapes
	}
	return checkFD(findDecl(call))
}

// ownCalleeMayEscapeFunc reports whether passing a closure/function value as
// argument argIdx to own static call may cause it to outlive the call (stored
// into a package global, struct field, slice/array/map, returned, captured by
// another closure, or forwarded to any call that does not solely invoke it).
func (t *translator) ownCalleeMayEscapeFunc(call *gnolang.CallExpr, argIdx int) bool {
	if call == nil || t.ti == nil || len(t.pkgFiles) == 0 {
		return true
	}
	findDecl := func(c *gnolang.CallExpr) *gnolang.FuncDecl {
		switch fn := c.Func.(type) {
		case *gnolang.NameExpr:
			for _, f := range t.pkgFiles {
				for _, d := range f.Decls {
					if fd, ok := d.(*gnolang.FuncDecl); ok && !fd.IsMethod && fd.Name == fn.Name {
						return fd
					}
				}
			}
		case *gnolang.SelectorExpr:
			callee := t.methodCallee(fn)
			for _, f := range t.pkgFiles {
				for _, d := range f.Decls {
					if fd, ok := d.(*gnolang.FuncDecl); ok && fd.IsMethod && t.declName(fd) == callee {
						return fd
					}
				}
			}
		default:
			unlisted(fn, 0) // no callee: what it is handed may leave
		}
		return nil
	}
	paramNameAt := func(fd *gnolang.FuncDecl, idx int) string {
		if fd == nil {
			return ""
		}
		if idx == -1 && fd.IsMethod {
			return string(fd.Recv.Name)
		}
		if idx < 0 || idx >= len(fd.Type.Params) {
			return ""
		}
		return string(fd.Type.Params[idx].Name)
	}
	// On a method expression `(*S).store(s, cb)`, Args[0] is the receiver
	// (param index -1) and formal parameter k sits at Args[k+1].
	callParamIdx := func(c *gnolang.CallExpr, rawArgIdx int) int {
		if fn, ok := c.Func.(*gnolang.SelectorExpr); ok && t.ti != nil && t.ti.denotesType(fn.X.GetSpan()) {
			return rawArgIdx - 1
		}
		return rawArgIdx
	}
	visited := map[string]bool{}
	var check func(fd *gnolang.FuncDecl, idx int) bool
	check = func(fd *gnolang.FuncDecl, idx int) bool {
		if fd == nil || len(fd.Body) == 0 {
			return true
		}
		key := fmt.Sprintf("%s#%d", t.declName(fd), idx)
		if visited[key] {
			return false
		}
		visited[key] = true
		pname := paramNameAt(fd, idx)
		if pname == "" || pname == "_" {
			return false
		}
		aliases := map[string]bool{pname: true}
		blk := &gnolang.BlockStmt{Body: fd.Body}
		// Fixed-point propagate local aliases of the function parameter.
		for changed := true; changed; {
			changed = false
			gnolang.Transcribe(blk, func(_ []gnolang.Node, _ gnolang.TransField, _ int, n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
				if stage != gnolang.TRANS_ENTER {
					return n, gnolang.TRANS_CONTINUE
				}
				switch x := n.(type) {
				case *gnolang.AssignStmt:
					for i, l := range x.Lhs {
						if nm, ok := l.(*gnolang.NameExpr); ok && !t.pkgVarNames[nm.Name] && i < len(x.Rhs) {
							if rnm, ok := x.Rhs[i].(*gnolang.NameExpr); ok && aliases[string(rnm.Name)] && !aliases[string(nm.Name)] {
								aliases[string(nm.Name)] = true
								changed = true
							}
						}
					}
				case *gnolang.ValueDecl:
					for i, nm := range x.NameExprs {
						if i < len(x.Values) {
							if rnm, ok := x.Values[i].(*gnolang.NameExpr); ok && aliases[string(rnm.Name)] && !aliases[string(nm.Name)] {
								aliases[string(nm.Name)] = true
								changed = true
							}
						}
					}
				case *gnolang.RangeStmt, *gnolang.SwitchStmt, *gnolang.FuncLitExpr:
					// what they name comes from a list, an interface or an argument: uses, below
				default:
					unlisted(x, kBinds) // gives no name the function
				}
				return n, gnolang.TRANS_CONTINUE
			})
		}
		escapes := false
		gnolang.Transcribe(blk, func(ns []gnolang.Node, ftype gnolang.TransField, aidx int, n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
			if stage != gnolang.TRANS_ENTER || escapes {
				return n, gnolang.TRANS_CONTINUE
			}
			nm, ok := n.(*gnolang.NameExpr)
			if !ok || !aliases[string(nm.Name)] || len(ns) == 0 {
				return n, gnolang.TRANS_CONTINUE
			}
			parent := ns[len(ns)-1]
			switch p := parent.(type) {
			case *gnolang.CallExpr:
				if ftype == gnolang.TRANS_CALL_FUNC {
					return n, gnolang.TRANS_CONTINUE // direct call `f(...)` does not escape
				}
				if sub := findDecl(p); sub != nil {
					if check(sub, callParamIdx(p, aidx)) {
						escapes = true
					}
				} else {
					escapes = true
				}
			case *gnolang.BinaryExpr:
				// `f == nil` / `f != nil` does not escape.
				if p.Op == gnolang.EQL || p.Op == gnolang.NEQ {
					return n, gnolang.TRANS_CONTINUE
				}
				escapes = true
			case *gnolang.AssignStmt:
				if ftype == gnolang.TRANS_ASSIGN_LHS {
					return n, gnolang.TRANS_CONTINUE
				}
				// Reassignment to a non-global local alias was propagated above;
				// anything else (global, field, index, deref) escapes.
				if ftype == gnolang.TRANS_ASSIGN_RHS && len(p.Lhs) == len(p.Rhs) && aidx < len(p.Lhs) {
					if lnm, ok := p.Lhs[aidx].(*gnolang.NameExpr); ok && !t.pkgVarNames[lnm.Name] {
						return n, gnolang.TRANS_CONTINUE
					}
				}
				escapes = true
			case *gnolang.ValueDecl:
				if ftype == gnolang.TRANS_VAR_VALUE && len(p.NameExprs) == len(p.Values) && aidx < len(p.NameExprs) {
					return n, gnolang.TRANS_CONTINUE
				}
				escapes = true
			default:
				// ReturnStmt, CompositeLitExpr, FuncLitExpr capture, etc. all escape.
				escapes = true
			}
			return n, gnolang.TRANS_CONTINUE
		})
		return escapes
	}
	return check(findDecl(call), callParamIdx(call, argIdx))
}

// ownStaticCallee: call goes to a function or method this package declares,
// whose contract carries what it is handed.
func (t *translator) ownStaticCallee(call *gnolang.CallExpr) bool {
	switch f := call.Func.(type) {
	case *gnolang.NameExpr:
		if t.ti.isGlobal(f.GetSpan()) || t.locals[string(f.Name)] || t.ti.isLocalVar(f.GetSpan()) {
			return false
		}
		fn := t.ti.externFuncAt(f.GetSpan(), string(f.Name))
		return fn == nil && t.declared[ident(string(f.Name))] || fn != nil && fn.Pkg() == t.ti.pkg
	case *gnolang.SelectorExpr:
		if t.ti.isPackage(f.X.GetSpan()) {
			return false
		}
		m := t.ti.methodOf(f.GetSpan(), string(f.Sel))
		if m == nil || m.Pkg() != t.ti.pkg {
			return false
		}
		sig, _ := m.Type().(*types.Signature)
		return sig != nil && sig.Recv() != nil && !types.IsInterface(sig.Recv().Type())
	default:
		unlisted(f, 0) // not our own: it may keep what it is handed
	}
	return false
}

// callText is a callee as written: pkg.F, x.M, f.
func callText(e gnolang.Expr) string {
	switch x := e.(type) {
	case *gnolang.NameExpr:
		return string(x.Name)
	case *gnolang.SelectorExpr:
		return exprSrc(x.X) + "." + string(x.Sel)
	default:
		unlisted(x, 0) // words of a message only
	}
	return "a function value"
}

// exprSrc is a short rendering of a store target.
func exprSrc(e gnolang.Expr) string {
	switch x := e.(type) {
	case *gnolang.NameExpr:
		return string(x.Name)
	case *gnolang.SelectorExpr:
		return exprSrc(x.X) + "." + string(x.Sel)
	case *gnolang.IndexExpr:
		return exprSrc(x.X) + "[...]"
	case *gnolang.StarExpr:
		return "*" + exprSrc(x.X)
	case *gnolang.CallExpr:
		return callText(x.Func) + "(...)"
	default:
		unlisted(x, 0) // words of a message only
	}
	return "a value"
}

// noteExposed records one EXPOSED entry, once.
func (t *translator) noteExposed(entry string) {
	if !slices.Contains(t.exposed, entry) {
		t.exposed = append(t.exposed, entry)
	}
}

// exposedLine is the EXPOSED line: every object that left the realm, and how.
func (t *translator) exposedLine() string {
	if len(t.exposed) == 0 {
		return ""
	}
	return "EXPOSED (left the realm; forgotten at every re-entry point): " + strings.Join(t.exposed, "; ")
}

// litEscaped notes, as the literal x is lifted into obj, that it leaves the
// frame: its env is lent at every re-entry point, its captured cells with it.
func (t *translator) litEscaped(x *gnolang.FuncLitExpr, obj string, reads []string) {
	why := t.litEsc[x]
	if why == "" {
		return
	}
	for _, r := range reads {
		if len(t.cellLocs(r)) == 0 {
			continue // a copy: nothing the holder can write
		}
		t.escEnv[obj] = why
		t.noteExposed(fmt.Sprintf("%s (captured by the literal at %s:%d, %s)", r, t.ti.self, x.GetSpan().Pos.Line, why))
	}
}

type escLoc struct {
	loc string
	typ types.Type
}

// refEscaped notes &x (or &b.f) leaving the frame: x's slot is forgotten at
// every re-entry point. loc is the cell's location.
func (t *translator) refEscaped(x *gnolang.RefExpr, locs []string) {
	typed := make([]escLoc, 0, len(locs))
	typ := t.ti.at(x.X.GetSpan())
	for _, l := range locs {
		typed = append(typed, escLoc{loc: l, typ: typ})
	}
	t.refEscapedTyped(x, typed)
}

func (t *translator) refEscapedTyped(x *gnolang.RefExpr, locs []escLoc) {
	why := t.refEsc[x]
	nm := refRootName(x.X)
	if why == "" || nm == nil {
		return
	}
	for _, el := range locs {
		t.addEscCell(escCell{loc: el.loc, gno: string(nm.Name), why: why, typ: el.typ}, nil)
	}
	t.noteExposed(fmt.Sprintf("%s (its address, taken at %s:%d, %s)", exprSrc(x.X), t.ti.self, x.GetSpan().Pos.Line, why))
}

// envEscapes: the closure obj left the frame, or holds a cell whose address did.
func (t *translator) envEscapes(obj string) bool {
	if _, ok := t.escEnv[obj]; ok {
		return true
	}
	for _, c := range t.envCaps[obj] {
		for _, e := range t.escCells {
			if e.gno == c.gno {
				return true
			}
		}
	}
	return false
}

// lendKind is why a call lends: it may run a literal sharing a cell (runLit),
// it is a re-entry point (re), its callee is a stub needing nothing (stub).
type lendKind struct {
	runLit, re, stub bool
	call             *gnolang.CallExpr
}

// lent is what one lend marker gives up.
type lent struct {
	objs  map[string]bool
	all   bool // the shared cells go too
	cells []escCell
}

func (l lent) shared(s []sharedCell) []sharedCell {
	if l.all {
		return s
	}
	return nil
}

// lentAt decides, for lend marker n, which closures and slots it lends.
func (t *translator) lentAt(n int) lent {
	k, ok := t.lendKind[n]
	if !ok {
		k = lendKind{runLit: true}
	}
	skip := t.lendSkip[n]
	out := lent{objs: map[string]bool{}, all: k.runLit}
	for _, e := range t.envObjs {
		if k.runLit && !skip[e.obj] || k.re && t.envEscapes(e.obj) && (!skip[e.obj] || k.stub) {
			out.objs[e.obj] = true
			if k.re && t.envEscapes(e.obj) {
				out.all = true
			}
		}
	}
	if k.re {
		for _, c := range t.escCells {
			if k.call == nil || t.leftBefore(c, k.call) {
				out.cells = append(out.cells, c)
			}
		}
	}
	return out
}

// reentryCall: the call is a re-entry point, or reaches one in this package.
// Any contracted callback call (`C_call`) invokes an arbitrary caller-supplied
// or slot-bound function value, so it can invoke closures, method values, or
// pointers exposed from the current frame.
func (t *translator) reentryCall(name string, call *gnolang.CallExpr) bool {
	return t.dynamic[name] || t.reenterCalls[call] || t.passesOwnFunc(call) || t.callsIntoFor(name, call) != "" ||
		strings.HasSuffix(name, "_call") || t.reentReach[name] ||
		t.opaqueCall(name) && !t.isPrimitiveUfmtCall(name, call)
}

// cellLocs are the locations of the local name's slot when it lives in a
// cell or a box: what a holder of its address, or of a closure, can write.
func (t *translator) cellLocs(name string) []string {
	typed := t.cellLocsTyped(name, nil)
	out := make([]string, 0, len(typed))
	for _, el := range typed {
		out = append(out, el.loc)
	}
	return out
}

func (t *translator) cellLocsTyped(name string, wholeTyp types.Type) []escLoc {
	if r, ok := t.rename[name]; ok && strings.Contains(r, ".") {
		if _, boxed := t.boxedStruct[name]; !boxed {
			return []escLoc{{loc: r, typ: wholeTyp}} // a capture of the enclosing literal: its cell
		}
	}
	if cell, ok := t.boxed[name]; ok {
		return []escLoc{{loc: t.cellName(name) + "." + cell, typ: wholeTyp}}
	}
	if key, ok := t.boxedStruct[name]; ok {
		base := t.cellName(name)
		if loc, ok := t.boxCell[name]; ok {
			base = loc
		}
		owner := t.heapOwner(key)
		t.heapFieldsFor(owner, t.structType[key], noSpan)
		var out []escLoc
		for _, f := range t.fields[key] {
			out = append(out, escLoc{loc: base + "." + owner + "_" + f.name, typ: f.goTyp})
		}
		return out
	}
	return nil
}

// reentryReach are this package's functions that reach a re-entry point
// through their own calls: a call to one is a re-entry point for the frame.
func (t *translator) reentryReach() map[string]bool {
	out := maps.Clone(t.dynCallers)
	for changed := true; changed; {
		changed = false
		for m, callees := range t.globalCalls {
			if out[m] {
				continue
			}
			for c := range callees {
				if out[c] {
					out[m], changed = true, true
					break
				}
			}
		}
	}
	return out
}

// frameMayEscape: some literal or &local of the function leaves its frame.
func (t *translator) frameMayEscape() bool {
	for _, w := range t.litEsc {
		if w != "" {
			return true
		}
	}
	for _, w := range t.refEsc {
		if w != "" {
			return true
		}
	}
	for _, w := range t.mvEsc {
		if w != "" {
			return true
		}
	}
	return false
}

// methodValueEscaped notes a method value leaving the frame: its receiver's
// slot (a local's cell or box) or, through a pointer/slice/map/nested receiver,
// every reachable heap field so re-entry calls forget what the method may write.
func (t *translator) methodValueEscaped(x *gnolang.SelectorExpr) {
	why := t.mvEsc[x]
	if why == "" {
		return
	}
	recv := x.X
	if ref, ok := recv.(*gnolang.RefExpr); ok {
		recv = ref.X
	}
	root := refRootName(recv)
	if root == nil || t.ti.isGlobal(root.GetSpan()) {
		return
	}
	var locs []string
	addLoc := func(l string) {
		if l != "" && !slices.Contains(locs, l) {
			locs = append(locs, l)
		}
	}
	var walkRecv func(base string, typ types.Type, boxed bool, depth int, seen map[string]bool)
	walkRecv = func(base string, typ types.Type, boxed bool, depth int, seen map[string]bool) {
		if base == "" || typ == nil || depth > 32 {
			return
		}
		u := types.Unalias(typ)
		switch uu := u.Underlying().(type) {
		case *types.Pointer:
			if _, ok := uu.Elem().Underlying().(*types.Struct); ok {
				key := t.structKeyOf(uu.Elem())
				owner := t.heapOwner(key)
				if owner == "" || seen[owner] {
					return
				}
				seen[owner] = true
				defer delete(seen, owner)
				t.heapFieldsFor(owner, t.structType[key], noSpan)
				for _, f := range t.fields[owner] {
					loc := base + "." + owner + "_" + f.name
					addLoc(loc)
					if f.goTyp != nil {
						walkRecv(loc, f.goTyp, false, depth+1, seen)
					}
				}
				return
			}
			if vt := t.viperOf(uu.Elem()); vt != "" {
				loc := base + "." + ptrField(vt)
				addLoc(loc)
				walkRecv(loc, uu.Elem(), false, depth+1, seen)
			}
		case *types.Struct:
			key := t.structKeyOf(u)
			if boxed {
				// Addressed struct local (boxedStruct): fields live on its cell.
				owner := t.heapOwner(key)
				if owner == "" || seen[owner] {
					return
				}
				seen[owner] = true
				defer delete(seen, owner)
				t.heapFieldsFor(owner, t.structType[key], noSpan)
				for _, f := range t.fields[owner] {
					loc := base + "." + owner + "_" + f.name
					addLoc(loc)
					if f.goTyp != nil {
						walkRecv(loc, f.goTyp, false, depth+1, seen)
					}
				}
				return
			}
			// Value struct (ADT): project reference-carrying fields via ADT destructor.
			if adt := t.adtFor(u); strings.HasSuffix(adt, "_v") {
				adtKey := strings.TrimSuffix(adt, "_v")
				for i := 0; i < uu.NumFields(); i++ {
					fld := uu.Field(i)
					if !isRefCarrying(fld.Type()) {
						continue
					}
					proj := base + "." + destructor(adtKey, fld.Name())
					walkRecv(proj, fld.Type(), false, depth+1, seen)
				}
			}
		case *types.Slice:
			if q := t.sliceArgElem(base, u, true); q != "" {
				addLoc(q)
			}
		case *types.Map:
			if mf := t.mapField(u); mf != "" {
				addLoc(base + "." + mf)
			}
		}
	}
	if nm, ok := recv.(*gnolang.NameExpr); ok {
		for _, l := range t.cellLocs(string(nm.Name)) {
			addLoc(l)
		}
		recvTyp := t.ti.at(nm.GetSpan())
		if t.boxedStruct[string(nm.Name)] != "" {
			base := t.cellName(string(nm.Name))
			if loc, ok := t.boxCell[string(nm.Name)]; ok {
				base = loc
			}
			walkRecv(base, recvTyp, true, 0, map[string]bool{})
		} else {
			var scratch []string
			base := t.expr(nm, &scratch, "")
			walkRecv(base, recvTyp, false, 0, map[string]bool{})
		}
	} else {
		var scratch []string
		base := t.expr(recv, &scratch, "")
		walkRecv(base, t.ti.at(recv.GetSpan()), false, 0, map[string]bool{})
	}
	for _, l := range locs {
		t.addEscCell(escCell{loc: l, gno: string(root.Name), why: why}, x)
	}
	t.noteExposed(fmt.Sprintf("%s (the receiver of the method value %s.%s at %s:%d, %s)", root.Name, exprSrc(x.X), x.Sel, t.ti.self, x.GetSpan().Pos.Line, why))
}

// envFieldType is the declared type of a, when a is one capture of a closure
// object of this body (obj.litN_env_x), or "".
func (t *translator) envFieldType(a string) string {
	for _, e := range t.envObjs {
		f, ok := strings.CutPrefix(a, e.obj+".")
		if !ok || strings.ContainsAny(f, ".()[ ") {
			continue
		}
		for _, d := range t.envFields {
			if typ, ok := strings.CutPrefix(strings.TrimSpace(d), "field "+f+": "); ok {
				return typ
			}
		}
	}
	return ""
}

// lendArgType is the type of the i-th Viper argument when it reads through a
// closure env of this body (so it is read before a lend), or "".
func (t *translator) lendArgType(call *gnolang.CallExpr, args []string, i int) string {
	reads := false
	for _, e := range t.envObjs {
		if strings.Contains(args[i], e.obj+".") {
			reads = true
		}
	}
	if !reads {
		return ""
	}
	if typ := t.envFieldType(args[i]); typ != "" {
		return typ
	}
	switch {
	case len(args) == len(call.Args):
		return t.viperOf(t.ti.at(call.Args[i].GetSpan()))
	case len(args) == len(call.Args)+1 && i > 0:
		return t.viperOf(t.ti.at(call.Args[i-1].GetSpan()))
	}
	return "" // a receiver read through an env: left in place
}

// asLibraryLine says which exported variables are taken as fixed because the
// file names no package path: a realm's could be changed from outside.
func (t *translator) asLibraryLine() string {
	var fixed []string
	for _, name := range t.asLibrary {
		if _, written := t.globals[name]; !written {
			fixed = append(fixed, name)
		}
	}
	if len(fixed) == 0 {
		return ""
	}
	return "READ AS A LIBRARY (no package path is known; for a realm, whose exported variables outside code may change, add a `// PKGPATH:` line or a gnomod.toml): " + strings.Join(fixed, ", ")
}
