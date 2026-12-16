package main

// T107c: a call into a contract-less /p/ or stdlib function or method runs
// under the caller's ctx (gnoprove-realms.md §6 rows 6-7), so it may write
// through every pointer, slice or map argument it is handed. When the
// points-to result says such an argument may be another realm's object, the
// call owes the same check a direct write owes. Only an object the encoding
// holds as a Ref is asserted (a pointer, slice, map or tree, never a struct
// value, basic value, string or interface holding a value), and only when its
// points-to cell may hold ext: another realm's object (a realm call's result,
// a value read from another realm's variable, a /p/ object a holder may have
// written, a non-crossing parameter from another realm, T118). A library
// result (a fresh unreal object), an own allocation, ext:fresh (an entry's
// argument: unreal until the realm persists it, then its own, T115), and an
// empty cell are never foreign here: an own object, even handed out, still
// carries this realm's stamp.

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"strings"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
)

// launderCall emits the write check for the writable arguments of a call
// that the library rule hands to /p/ or stdlib code with no assumed contract.
func (t *translator) launderCall(call *gnolang.CallExpr, name string, args []string, argBase int, pre *[]string, indent string) {
	if t.stampMode() != "r" || t.pt == nil || t.ti == nil {
		return
	}
	if lib, _ := t.libCallSite(call); !lib {
		return
	}
	sel, ok := call.Func.(*gnolang.SelectorExpr)
	if !ok || t.ti.denotesType(sel.X.GetSpan()) {
		return // a function value or a method expression: not this shape
	}
	if inner, _ := t.multiArg(call); inner != nil {
		return // f(g()): the args are g's results, not call.Args
	}
	var f *types.Func
	if t.ti.isPackage(sel.X.GetSpan()) {
		f = t.ti.externFuncAt(sel.GetSpan(), string(sel.Sel))
	} else {
		f = t.ti.methodOf(sel.GetSpan(), string(sel.Sel))
	}
	if f == nil {
		return
	}
	sig, ok := f.Type().(*types.Signature)
	if !ok || sig.Recv() != nil && types.IsInterface(sig.Recv().Type()) {
		return
	}
	callee := callText(call.Func)

	// The receiver is a writable argument only when its method does not
	// borrow it (row 6: a stdlib method, or a /p/ method on an own literal).
	if sig.Recv() != nil && argBase > 0 && writableRecv(sig.Recv().Type()) {
		recvTyp := t.ti.at(sel.X.GetSpan())
		objs := t.launderObjects(sel.X)
		if (t.viperTypeAt(sel.X) == "Ref" || isSliceType(recvTyp)) &&
			!t.launderBorrows(f, objs) && mayBeForeign(objs) && t.writesThrough(f, -1) {
			t.launderCheck(args[0], false, callee, "receiver", pre, indent)
		}
	}
	unboxed := t.argExprs[call]
	for i, a := range call.Args {
		if argBase+i >= len(args) {
			break
		}
		typ := t.ti.at(a.GetSpan())
		if isRealmValueType(typ) {
			continue
		}
		_, isIface := nonNilRaw(typ).Underlying().(*types.Interface)
		if (!writableArgType(typ) && !isIface) || !mayBeForeign(t.launderObjects(a)) {
			continue
		}
		if !isSliceType(typ) && t.viperTypeAt(a) != "Ref" {
			continue
		}
		argExpr := args[argBase+i]
		if i < len(unboxed) && unboxed[i] != "" {
			argExpr = unboxed[i]
		}
		if t.writesThrough(f, i) {
			t.launderCheck(argExpr, false, callee, launderArgName(a, i), pre, indent)
			continue
		}
		// A returned closure that writes through the argument runs later,
		// under this call's realm (borrow rule #3), so the creating call
		// owes the same stamp check a direct write owes (T121).
		if t.closureWritesThrough(f, i) {
			t.launderClosureCheck(argExpr, callee, launderArgName(a, i), pre, indent)
		}
	}
}

// launderContracted: a spec module states what this callee writes.
func (t *translator) launderContracted(name string) bool {
	if t.assumedLib[name] || t.assumedLib[name+"_g"] {
		return true
	}
	base := strings.TrimRight(strings.TrimRight(name, "0123456789"), "_")
	if base == name {
		return false
	}
	return t.assumedLib[base] || t.assumedLib[base+"_g"] || t.assumedVariadic[base]
}

// stdPkgModeled: a standard-library package a shipped std/* spec module
// covers. Its hand-written stubs are the contract the translator resolves
// these imports against (strings.Join, strings.Split, strconv.*).
func stdPkgModeled(path string) bool {
	if path == "" || strings.Contains(path, ".") {
		return false
	}
	base := path
	if i := strings.LastIndex(path, "/"); i >= 0 {
		base = path[i+1:]
	}
	for _, m := range stdModules() {
		if m == "std/"+base {
			return true
		}
	}
	return false
}

// launderCheck is the assertion: the callee may write through arg, and the
// VM rejects a write to another realm's object.
func (t *translator) launderCheck(arg string, slice bool, callee, what string, pre *[]string, indent string) {
	obj := arg
	check := fmt.Sprintf("rlm(%s) == %s", obj, t.ctxExpr())
	if slice {
		obj += ".slice_arr"
		// Reading the backing array needs permission to it: a frame that
		// holds none cannot hand it to the callee, so the check is vacuous.
		check = fmt.Sprintf("perm(%s) > none ==> rlm(%s) == %s", obj, obj, t.ctxExpr())
	}
	verb := "assert"
	if t.stampMode() == "p" {
		verb = "assume"
	}
	msg := fmt.Sprintf("write check: a /p/ call may write its argument %s: the VM rejects a write to another realm's object", what)
	*pre = append(*pre, fmt.Sprintf("%s%s %s // %s", indent, verb, check, msg))
	t.launderWrites = append(t.launderWrites, callee+": "+what)
}

// launderClosureCheck is the assertion for a closure the callee returns that
// writes through a captured argument when it runs: the closure carries the
// realm of the call that created it (borrow rule #3), so the creating call
// owes the same check a direct write owes. It names the object, never a
// field of it: reading a slice's backing array would need a permission the
// check itself must not require.
func (t *translator) launderClosureCheck(arg, callee, what string, pre *[]string, indent string) {
	verb := "assert"
	if t.stampMode() == "p" {
		verb = "assume"
	}
	msg := fmt.Sprintf("write check: the closure returned by %s may write its argument %s with this realm's authority: the VM rejects a write to another realm's object", callee, what)
	*pre = append(*pre, fmt.Sprintf("%s%s rlm(%s) == %s // %s", indent, verb, arg, t.ctxExpr(), msg))
	t.launderWrites = append(t.launderWrites, callee+" returns a closure: "+what)
}

// launderArgName names an argument in a note: its source spelling when it has
// one, else its position.
func launderArgName(a gnolang.Expr, i int) string {
	if d := describeArg(a); d != "" {
		return d
	}
	if s := exprSrc(a); s != "" && s != "a value" {
		return s
	}
	return fmt.Sprintf("argument %d", i)
}

// writableArgType: a pointer, slice or map carries an object a callee may
// write through. An avl tree is a pointer.
func writableArgType(typ types.Type) bool {
	if typ == nil {
		return false
	}
	switch types.Unalias(typ).Underlying().(type) {
	case *types.Pointer, *types.Slice, *types.Map:
		return true
	}
	return false
}

// writableRecv: a receiver whose object the method may write: a pointer,
// slice or map, or a struct this encoding holds as a Ref.
func writableRecv(typ types.Type) bool {
	if writableArgType(typ) {
		return true
	}
	if typ == nil {
		return false
	}
	_, structValue := types.Unalias(typ).Underlying().(*types.Struct)
	return structValue
}

// launderBorrows: a /p/ method on a receiver stamped another realm runs
// under that realm (row 5), not the caller's, so the caller owes nothing on
// the receiver. A stdlib method never borrows (row 6).
func (t *translator) launderBorrows(f *types.Func, recvObjs []string) bool {
	if f.Pkg() == nil || !strings.Contains(f.Pkg().Path(), "/p/") {
		return false
	}
	for _, o := range recvObjs {
		if t.foreignObj(o) {
			return true
		}
	}
	return false
}

// mayBeForeign: the points-to cell may hold ext, another realm's object.
// Nothing else is foreign: a fresh library result is unreal, an own
// allocation (even handed out) is this realm's, ext:fresh is an entry's
// argument until the realm persists it, and an empty cell names no object.
func mayBeForeign(cell []string) bool {
	for _, o := range cell {
		if o == extObj {
			return true
		}
	}
	return false
}

// foreignObj: an object from outside, or a /p/ object that left the realm
// (borrow rule #2 lets a holder write it). ext:fresh is not foreign here:
// an entry's argument is unreal until the realm persists it, and then it is
// the realm's own (T115).
func (t *translator) foreignObj(o string) bool {
	if o == extObj {
		return true
	}
	if _, out := t.pt.exposed[o]; out {
		if _, ew := t.ewObj(o); ew {
			return true
		}
	}
	return false
}

// launderObjects is the points-to result for an expression: the objects its
// cell may hold. Positions the walker gave a fresh cell cannot be named
// again, so the answer is deliberately partial.
func (t *translator) launderObjects(e gnolang.Expr) []string {
	if t.pt == nil || e == nil {
		return nil
	}
	switch x := e.(type) {
	case *gnolang.NameExpr:
		return sortedKeys(t.pt.pts[t.launderCell(x)])
	case *gnolang.SelectorExpr:
		if t.ti.isPackage(x.X.GetSpan()) {
			return []string{extObj} // another package's variable
		}
		var out []string
		for _, o := range t.launderObjects(x.X) {
			out = append(out, sortedKeys(t.pt.pts[o+"."+string(x.Sel)])...)
		}
		return out
	case *gnolang.IndexExpr:
		var out []string
		for _, o := range t.launderObjects(x.X) {
			out = append(out, sortedKeys(t.pt.pts[o+".[*]"])...)
		}
		return out
	case *gnolang.SliceExpr:
		return t.launderObjects(x.X)
	case *gnolang.StarExpr:
		return t.launderObjects(x.X)
	case *gnolang.RefExpr:
		return t.launderObjects(x.X)
	case *gnolang.TypeAssertExpr:
		return t.launderObjects(x.X)
	case *gnolang.CallExpr:
		if t.ti != nil && t.ti.denotesType(x.Func.GetSpan()) && len(x.Args) == 1 {
			return t.launderObjects(x.Args[0])
		}
		site := fmt.Sprintf("%s:%d:%d", strings.ReplaceAll(t.ti.self, ".", "_"), x.GetSpan().Pos.Line, x.GetSpan().Pos.Column)
		return sortedKeys(t.pt.pts["call:"+site+":0"])
	}
	return nil
}

// launderCell is the local or package cell of a name, named as pointsto.go
// names it.
func (t *translator) launderCell(n *gnolang.NameExpr) string {
	name := string(n.Name)
	if t.ti.isGlobal(n.GetSpan()) {
		return "var:" + name
	}
	if o := t.ti.pkg.Scope().Lookup(name); o != nil && !t.locals[name] && !t.ti.isLocalVar(n.GetSpan()) {
		if _, isVar := o.(*types.Var); isVar {
			return "var:" + name
		}
	}
	if t.inMethod == "" {
		return ""
	}
	return "fn:" + t.inMethod + ":" + name
}

// ---------- the write-through scan (T107b reuses this) ----------

// writesThrough reports whether f may write through its receiver (param -1)
// or its param-th argument. An unknown body or a call it cannot follow counts
// as a write, so the call site asserts.
func (t *translator) writesThrough(f *types.Func, param int) bool {
	if f == nil || f.Pkg() == nil {
		return true
	}
	// A standard-library function the hand-written stubs model is governed
	// by them: the stubs say nothing about writing a plain argument, so the
	// call owes no check. A method still owes it: Encode writes its receiver.
	if sig, ok := f.Type().(*types.Signature); ok && sig.Recv() == nil && stdPkgModeled(f.Pkg().Path()) {
		return false
	}
	key := f.Pkg().Path() + "|" + f.Name() + "|" + fmt.Sprint(param)
	if t.launderCache == nil {
		t.launderCache = map[string]bool{}
	}
	if v, ok := t.launderCache[key]; ok {
		return v
	}
	v := t.scanWritesThrough(f, param, map[string]bool{}, 0)
	t.launderCache[key] = v
	return v
}

// closureWritesThrough reports whether f may return a closure (or a local
// function value holding one, transitively) whose body writes through its
// receiver (param -1) or its param-th argument. The write happens later,
// under the realm of the call that created the closure (T121).
func (t *translator) closureWritesThrough(f *types.Func, param int) bool {
	if f == nil || f.Pkg() == nil {
		return true
	}
	key := f.Pkg().Path() + "|" + f.Name() + "|" + fmt.Sprint(param)
	if t.closureCache == nil {
		t.closureCache = map[string]bool{}
	}
	if v, ok := t.closureCache[key]; ok {
		return v
	}
	v := t.scanClosureWritesThrough(f, param, map[string]bool{}, 0)
	t.closureCache[key] = v
	return v
}

func (t *translator) scanClosureWritesThrough(f *types.Func, param int, seen map[string]bool, depth int) bool {
	if depth > 8 {
		return true
	}
	key := f.Pkg().Path() + "|" + f.Name() + "|" + fmt.Sprint(param)
	if seen[key] {
		return false
	}
	seen[key] = true
	sigs := t.launderSources(f.Pkg().Path())
	if len(sigs) == 0 {
		return true
	}
	sig, _ := f.Type().(*types.Signature)
	for _, path := range sigs {
		src, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, path, src, 0)
		if err != nil {
			continue
		}
		for _, d := range file.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Name.Name != f.Name() || fd.Body == nil {
				continue
			}
			if !launderDeclMatches(fd, sig) {
				continue
			}
			var name string
			if param < 0 {
				if fd.Recv == nil || len(fd.Recv.List) == 0 || len(fd.Recv.List[0].Names) == 0 {
					continue
				}
				name = fd.Recv.List[0].Names[0].Name
			} else {
				var ok bool
				name, ok = launderParamName(fd.Type.Params, param)
				if !ok {
					continue
				}
			}
			return t.launderClosureReturn(file, fd.Body, name, f.Pkg().Path(), seen, depth)
		}
	}
	return true // no body found: it may return a writing closure
}

// launderClosureReturn walks a function body looking for a returned closure
// literal (or a local function value holding one) whose body writes through
// name.
func (t *translator) launderClosureReturn(file *ast.File, body *ast.BlockStmt, name, pkg string, seen map[string]bool, depth int) bool {
	fv := map[string]bool{}
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		if found || n == nil {
			return false
		}
		switch x := n.(type) {
		case *ast.AssignStmt:
			if len(x.Lhs) != len(x.Rhs) {
				return true
			}
			for i, r := range x.Rhs {
				if t.launderClosureValue(r, name, file, pkg, seen, depth, fv) {
					if id, ok := x.Lhs[i].(*ast.Ident); ok && id.Name != "_" {
						fv[id.Name] = true
					}
				}
			}
		case *ast.GenDecl:
			if x.Tok != token.VAR {
				return true
			}
			for _, s := range x.Specs {
				vs, ok := s.(*ast.ValueSpec)
				if !ok {
					continue
				}
				for i, v := range vs.Values {
					if i >= len(vs.Names) {
						break
					}
					if t.launderClosureValue(v, name, file, pkg, seen, depth, fv) {
						fv[vs.Names[i].Name] = true
					}
				}
			}
		case *ast.ReturnStmt:
			for _, r := range x.Results {
				if t.launderClosureValue(r, name, file, pkg, seen, depth, fv) {
					found = true
					return false
				}
			}
		}
		return true
	})
	return found
}

// launderClosureValue: e is a closure literal writing name, or a local
// function value already known to hold one.
func (t *translator) launderClosureValue(e ast.Expr, name string, file *ast.File, pkg string, seen map[string]bool, depth int, fv map[string]bool) bool {
	switch x := e.(type) {
	case *ast.FuncLit:
		return t.launderBodyWrites(file, x.Body, name, pkg, seen, depth+1)
	case *ast.Ident:
		return fv[x.Name]
	case *ast.ParenExpr:
		return t.launderClosureValue(x.X, name, file, pkg, seen, depth, fv)
	}
	return false
}

func (t *translator) scanWritesThrough(f *types.Func, param int, seen map[string]bool, depth int) bool {
	if depth > 8 {
		return true
	}
	key := f.Pkg().Path() + "|" + f.Name() + "|" + fmt.Sprint(param)
	if seen[key] {
		return false // a cycle writes no more than its members
	}
	seen[key] = true
	sigs := t.launderSources(f.Pkg().Path())
	if len(sigs) == 0 {
		return true
	}
	sig, _ := f.Type().(*types.Signature)
	for _, path := range sigs {
		src, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, path, src, 0)
		if err != nil {
			continue
		}
		for _, d := range file.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Name.Name != f.Name() || fd.Body == nil {
				continue
			}
			if !launderDeclMatches(fd, sig) {
				continue
			}
			var name string
			if param < 0 {
				if fd.Recv == nil || len(fd.Recv.List) == 0 || len(fd.Recv.List[0].Names) == 0 {
					continue
				}
				name = fd.Recv.List[0].Names[0].Name
			} else {
				var ok bool
				name, ok = launderParamName(fd.Type.Params, param)
				if !ok {
					continue
				}
			}
			return t.launderBodyWrites(file, fd.Body, name, f.Pkg().Path(), seen, depth)
		}
	}
	return true // no body found: it may write
}

// launderParamName returns the name of the idx-th positional parameter in fl,
// expanding grouped declarations like `a, b *Box`.
func launderParamName(fl *ast.FieldList, idx int) (string, bool) {
	if fl == nil || idx < 0 {
		return "", false
	}
	pos := 0
	for _, f := range fl.List {
		if len(f.Names) == 0 {
			if pos == idx {
				return "", false
			}
			pos++
			continue
		}
		for _, nm := range f.Names {
			if pos == idx {
				if nm.Name == "" || nm.Name == "_" {
					return "", false
				}
				return nm.Name, true
			}
			pos++
		}
	}
	return "", false
}

// launderDeclMatches: the Gno declaration is the method or function the
// type checker named (receiver type and arity agree).
func launderDeclMatches(fd *ast.FuncDecl, sig *types.Signature) bool {
	if sig == nil {
		return true
	}
	if (fd.Recv != nil) != (sig.Recv() != nil) {
		return false
	}
	if fd.Recv != nil && len(fd.Recv.List) > 0 {
		want := sig.Recv().Type().String()
		got := ""
		switch rt := fd.Recv.List[0].Type.(type) {
		case *ast.StarExpr:
			got = "*" + launderTypeName(rt.X)
		case *ast.Ident:
			got = rt.Name
		}
		if got != "" && !strings.HasSuffix(want, got) {
			bare := got[strings.LastIndex(got, ".")+1:]
			if !strings.HasSuffix(want, bare) {
				return false
			}
		}
	}
	return fd.Type.Params.NumFields() == sig.Params().Len()
}

func launderTypeName(e ast.Expr) string {
	switch x := e.(type) {
	case *ast.Ident:
		return x.Name
	case *ast.SelectorExpr:
		return launderTypeName(x.X) + "." + x.Sel.Name
	}
	return ""
}

// launderBodyWrites walks body looking for a write through name (or any local
// alias derived from name via :=, =, var, type assertion, or range), an escape
// that lets someone else write it, or a call it cannot follow.
func (t *translator) launderBodyWrites(file *ast.File, body *ast.BlockStmt, name, pkg string, seen map[string]bool, depth int) bool {
	// Collect local variable declarations and propagate local aliases of name
	// so `var p = b; p.X = 99` and `b := v.(*Box); b.X = 99` are caught cleanly
	// without flagging read-only scalar copies like `x := b.X; return x`.
	localDecls := map[string]bool{name: true}
	ast.Inspect(body, func(n ast.Node) bool {
		if _, isLit := n.(*ast.FuncLit); isLit {
			return false
		}
		switch x := n.(type) {
		case *ast.AssignStmt:
			if x.Tok == token.DEFINE {
				for _, l := range x.Lhs {
					if id, ok := l.(*ast.Ident); ok && id.Name != "_" {
						localDecls[id.Name] = true
					}
				}
			}
		case *ast.ValueSpec:
			for _, id := range x.Names {
				if id.Name != "_" {
					localDecls[id.Name] = true
				}
			}
		case *ast.RangeStmt:
			if x.Tok == token.DEFINE {
				if id, ok := x.Key.(*ast.Ident); ok && id.Name != "_" {
					localDecls[id.Name] = true
				}
				if id, ok := x.Value.(*ast.Ident); ok && id.Name != "_" {
					localDecls[id.Name] = true
				}
			}
		}
		return true
	})

	aliases := map[string]bool{name: true}
	changed := true
	for changed {
		changed = false
		ast.Inspect(body, func(n ast.Node) bool {
			if _, isLit := n.(*ast.FuncLit); isLit {
				return false
			}
			switch x := n.(type) {
			case *ast.AssignStmt:
				for i, r := range x.Rhs {
					if !launderRootedAny(r, aliases) {
						continue
					}
					if i < len(x.Lhs) {
						if id, ok := x.Lhs[i].(*ast.Ident); ok && id.Name != "_" && localDecls[id.Name] && !aliases[id.Name] {
							aliases[id.Name] = true
							changed = true
						}
					} else if len(x.Rhs) == 1 {
						// Comma-ok type assertion `b, ok := v.(*Box)` or map lookup.
						if id, ok := x.Lhs[0].(*ast.Ident); ok && id.Name != "_" && localDecls[id.Name] && !aliases[id.Name] {
							aliases[id.Name] = true
							changed = true
						}
					}
				}
			case *ast.ValueSpec:
				for i, r := range x.Values {
					if i < len(x.Names) && launderRootedAny(r, aliases) {
						id := x.Names[i]
						if id.Name != "_" && !aliases[id.Name] {
							aliases[id.Name] = true
							changed = true
						}
					}
				}
			case *ast.RangeStmt:
				if launderRootedAny(x.X, aliases) {
					if id, ok := x.Value.(*ast.Ident); ok && id.Name != "_" && localDecls[id.Name] && !aliases[id.Name] {
						aliases[id.Name] = true
						changed = true
					}
				}
			}
			return true
		})
	}

	writes := false
	ast.Inspect(body, func(n ast.Node) bool {
		if writes || n == nil {
			return false
		}
		switch x := n.(type) {
		case *ast.AssignStmt:
			for _, l := range x.Lhs {
				if launderRootedAny(l, aliases) {
					// Reassigning a bare local alias variable itself (`p = nil`)
					// is not a write through the object; writing a field/index/deref
					// (`p.X = 1`, `p[0] = 1`, `*p = 1`) is.
					if _, bare := l.(*ast.Ident); !bare {
						writes = true
						return false
					}
				}
			}
			for _, r := range x.Rhs {
				if launderAliasOfAny(r, aliases) {
					for _, l := range x.Lhs {
						switch lv := l.(type) {
						case *ast.SelectorExpr, *ast.IndexExpr, *ast.StarExpr:
							writes = true // stored away: someone may write it
							return false
						case *ast.Ident:
							if lv.Name != "_" && !localDecls[lv.Name] {
								writes = true // stored into a package variable
								return false
							}
						}
					}
				}
			}
		case *ast.IncDecStmt:
			if launderRootedAny(x.X, aliases) {
				if _, bare := x.X.(*ast.Ident); !bare {
					writes = true
				}
			}
		case *ast.SendStmt:
			if launderRootedAny(x.Value, aliases) {
				writes = true
			}
		case *ast.FuncLit:
			return false // a closure body runs later, not during this call (T121)
		case *ast.CallExpr:
			for a := range aliases {
				if t.launderCallWrites(file, x, a, pkg, seen, depth) {
					writes = true
					return false
				}
			}
		}
		return true
	})
	return writes
}

// launderCallWrites: a call that writes through name, directly (builtins) or
// in a callee reached with name as an argument or receiver.
func (t *translator) launderCallWrites(file *ast.File, x *ast.CallExpr, name, pkg string, seen map[string]bool, depth int) bool {
	if lit, ok := x.Fun.(*ast.FuncLit); ok {
		return t.launderBodyWrites(file, lit.Body, name, pkg, seen, depth+1)
	}
	if id, ok := x.Fun.(*ast.Ident); ok {
		switch id.Name {
		case "len", "cap":
			return false // reads the header, writes nothing
		case "delete":
			return len(x.Args) > 0 && launderRooted(x.Args[0], name)
		case "copy":
			return len(x.Args) > 0 && launderRooted(x.Args[0], name)
		case "append":
			for _, a := range x.Args {
				if launderRooted(a, name) {
					return true // spare capacity writes the array
				}
			}
			return false
		}
		callee := launderOwnFunc(file, id.Name)
		if callee == nil {
			for _, a := range x.Args {
				if launderRooted(a, name) {
					return true // an unknown function may write what it is handed
				}
			}
			return false
		}
		idx := launderArgIndex(x.Args, name)
		if idx < 0 {
			return false
		}
		return t.launderScanDecl(file, callee, pkg, idx, seen, depth)
	}
	if sel, ok := x.Fun.(*ast.SelectorExpr); ok {
		if launderRooted(sel.X, name) {
			// A method on name: follow it when it is declared here.
			if m := launderOwnMethod(file, sel.Sel.Name); m != nil {
				return t.launderScanDecl(file, m, pkg, 0, seen, depth)
			}
			return true
		}
	}
	for _, a := range x.Args {
		if launderRooted(a, name) {
			return true
		}
	}
	return false
}

// launderScanDecl scans an AST declaration's parameter at idx.
func (t *translator) launderScanDecl(file *ast.File, fd *ast.FuncDecl, pkg string, idx int, seen map[string]bool, depth int) bool {
	if fd.Body == nil {
		return true
	}
	key := pkg + "|" + fd.Name.Name + "|" + fmt.Sprint(idx)
	if seen[key] || depth > 8 {
		return true
	}
	seen[key] = true
	var name string
	if fd.Recv != nil {
		if idx != 0 || len(fd.Recv.List) == 0 || len(fd.Recv.List[0].Names) == 0 {
			return true
		}
		name = fd.Recv.List[0].Names[0].Name
	} else {
		var ok bool
		name, ok = launderParamName(fd.Type.Params, idx)
		if !ok {
			return true
		}
	}
	return t.launderBodyWrites(file, fd.Body, name, pkg, seen, depth+1)
}

// launderOwnFunc finds a package-level function by name in file.
func launderOwnFunc(file *ast.File, name string) *ast.FuncDecl {
	if file == nil {
		return nil
	}
	for _, d := range file.Decls {
		if fd, ok := d.(*ast.FuncDecl); ok && fd.Recv == nil && fd.Name.Name == name {
			return fd
		}
	}
	return nil
}

// launderOwnMethod finds a method by name (any receiver) in file.
func launderOwnMethod(file *ast.File, name string) *ast.FuncDecl {
	if file == nil {
		return nil
	}
	for _, d := range file.Decls {
		if fd, ok := d.(*ast.FuncDecl); ok && fd.Recv != nil && fd.Name.Name == name {
			return fd
		}
	}
	return nil
}

func launderArgIndex(args []ast.Expr, name string) int {
	for i, a := range args {
		if launderRooted(a, name) {
			return i
		}
	}
	return -1
}

// launderRooted: e reads the object the variable names (through fields,
// elements, dereference, reslice, address-of, type assertion, or conversion).
func launderRooted(e ast.Expr, name string) bool {
	switch x := e.(type) {
	case *ast.Ident:
		return x.Name == name
	case *ast.SelectorExpr:
		return launderRooted(x.X, name)
	case *ast.IndexExpr:
		return launderRooted(x.X, name)
	case *ast.StarExpr:
		return launderRooted(x.X, name)
	case *ast.SliceExpr:
		return launderRooted(x.X, name)
	case *ast.ParenExpr:
		return launderRooted(x.X, name)
	case *ast.TypeAssertExpr:
		return launderRooted(x.X, name)
	case *ast.UnaryExpr:
		if x.Op == token.AND {
			return launderRooted(x.X, name)
		}
	case *ast.CallExpr:
		if len(x.Args) == 1 {
			if id, ok := x.Fun.(*ast.Ident); ok && (id.Name == "len" || id.Name == "cap") {
				return false
			}
			return launderRooted(x.Args[0], name)
		}
	}
	return false
}

func launderRootedAny(e ast.Expr, names map[string]bool) bool {
	for n := range names {
		if launderRooted(e, n) {
			return true
		}
	}
	return false
}

// launderAliasOfAny reports whether e directly aliases a mutable reference in
// names (itself, type-asserted, resliced, address-taken, or converted).
func launderAliasOfAny(e ast.Expr, names map[string]bool) bool {
	switch x := e.(type) {
	case *ast.Ident:
		return names[x.Name]
	case *ast.ParenExpr:
		return launderAliasOfAny(x.X, names)
	case *ast.TypeAssertExpr:
		return launderAliasOfAny(x.X, names)
	case *ast.SliceExpr:
		return launderAliasOfAny(x.X, names)
	case *ast.UnaryExpr:
		if x.Op == token.AND {
			return launderRootedAny(x.X, names)
		}
	case *ast.CallExpr:
		if len(x.Args) == 1 {
			if id, ok := x.Fun.(*ast.Ident); ok && (id.Name == "len" || id.Name == "cap") {
				return false
			}
			return launderAliasOfAny(x.Args[0], names)
		}
	}
	return false
}

// launderSources lists the Gno files of an imported package, when they are
// reachable: the -realms fixtures' own sources, or the gno tree's examples
// and stdlibs.
func (t *translator) launderSources(path string) []string {
	if f, ok := realmFiles[path]; ok {
		return []string{f}
	}
	root := gnoRoot(".")
	if root == "" {
		return nil
	}
	for _, base := range []string{"examples", "gnovm/stdlibs", "gnovm/tests/stdlibs", filepath.Join("examples", "quarantined")} {
		dir := filepath.Join(root, base, filepath.FromSlash(path))
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		var out []string
		for _, e := range entries {
			n := e.Name()
			if e.IsDir() || !strings.HasSuffix(n, ".gno") || strings.HasSuffix(n, "_test.gno") {
				continue
			}
			out = append(out, filepath.Join(dir, n))
		}
		if len(out) > 0 {
			return out
		}
	}
	return nil
}
