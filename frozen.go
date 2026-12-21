package main

// The frozen state of a /p/ package (gnoprove-realms.md §3.3, §6 row 3):
// after its init a /p/ package's variables are immutable, and the VM panics
// on a write. Library code is not proved here, so a call into a /p/ package
// whose body writes one of its own package variables -- directly, or through
// a callee of its own package -- is refused at the call site. A function that
// only reads its package state stays callable, and a spec-module contract for
// the callee takes precedence: a contracted method is never scanned.

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"regexp"
	"strings"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
)

// checkFrozen refuses a call into a /p/ package whose code writes that
// package's frozen state after init.
func (t *translator) checkFrozen(call *gnolang.CallExpr) {
	fn := t.calleeFunc(call)
	if fn == nil || fn.Pkg() == nil || t.isLocalPkg(fn.Pkg()) {
		return
	}
	path := fn.Pkg().Path()
	if isRealmPath(path) || !strings.Contains(path, "/p/") {
		return
	}
	if t.specContracted(fn) {
		return
	}
	if !t.frozenWriter(fn) && !t.receiverFrozen(call, fn) {
		return
	}
	t.errorf(call.GetSpan(), "unsupported: %s writes the frozen state of %s (a /p/ package variable after init; §3.3, §6 row 3)",
		callText(call.Func), path)
}

// calleeFunc is the function or method called, or nil when the call is to a
// builtin, a conversion, or a function value.
func (t *translator) calleeFunc(call *gnolang.CallExpr) *types.Func {
	if t.ti == nil || t.ti.pkg == nil {
		return nil
	}
	switch fn := call.Func.(type) {
	case *gnolang.NameExpr:
		if obj, ok := t.ti.pkg.Scope().Lookup(string(fn.Name)).(*types.Func); ok {
			return obj
		}
		return t.ti.externFuncAt(fn.GetSpan(), string(fn.Name))
	case *gnolang.SelectorExpr:
		return t.ti.externFuncAt(fn.GetSpan(), string(fn.Sel))
	}
	return nil
}

// specContracted reports whether a spec module this file uses names the
// callee, or the receiver type of the method: the contract governs then.
func (t *translator) specContracted(fn *types.Func) bool {
	uses := t.specImports()
	mods := append(uses, dropImpliedForSpec(uses, t.pkgImplied)...)
	if len(mods) == 0 {
		return false
	}
	decls, _ := expandSpec(t, mods, map[string]bool{}, t.pkgHasValueMap)
	text := strings.Join(decls, "\n")
	p := fn.Pkg()
	if specNames(text, p.Name()+"."+fn.Name()) {
		return true
	}
	if sig, ok := fn.Type().(*types.Signature); ok && sig.Recv() != nil {
		if nt := namedType(sig.Recv().Type()); nt != nil {
			return specNames(text, p.Name()+"."+nt.Obj().Name())
		}
	}
	return false
}

func specNames(text, name string) bool {
	return regexp.MustCompile(`\b` + regexp.QuoteMeta(name) + `\b`).MatchString(text)
}

func namedType(typ types.Type) *types.Named {
	for {
		switch x := types.Unalias(typ).(type) {
		case *types.Pointer:
			typ = x.Elem()
		case *types.Named:
			return x
		default:
			return nil
		}
	}
}

// frozenWriter reports whether fn's body, or a body it reaches through its
// own package's functions/methods or imported /p/ packages, assigns a
// package-level variable of a /p/ package or writes through one.
func (t *translator) frozenWriter(fn *types.Func) bool {
	if t.ti == nil || fn == nil || fn.Pkg() == nil {
		return false
	}
	return t.frozenWriterPkg(fn.Pkg(), fn, map[string]bool{})
}

func (t *translator) frozenWriterPkg(pkg *types.Package, fn *types.Func, seenPkgFn map[string]bool) bool {
	if pkg == nil || fn == nil {
		return false
	}
	key := pkg.Path() + "::" + fn.FullName()
	if seenPkgFn[key] {
		return false
	}
	seenPkgFn[key] = true
	files := t.ti.impAST[pkg.Path()]
	if len(files) == 0 {
		return false
	}
	funcs, methods := astFuncs(files)
	root := findFunc(fn, funcs, methods)
	if root == nil || root.Body == nil {
		return false
	}
	vars := map[string]bool{}
	for _, name := range pkg.Scope().Names() {
		if _, ok := pkg.Scope().Lookup(name).(*types.Var); ok {
			vars[name] = true
		}
	}
	impMap := pkgImportMap(files, pkg)
	return t.bodyWritesCross(root, pkg, vars, funcs, methods, impMap, map[*ast.FuncDecl]bool{root: true}, seenPkgFn)
}

// pkgImportMap maps each import alias/name used in files to its imported *types.Package.
func pkgImportMap(files []*ast.File, pkg *types.Package) map[string]*types.Package {
	byPath := map[string]*types.Package{}
	if pkg != nil {
		for _, imp := range pkg.Imports() {
			byPath[imp.Path()] = imp
		}
	}
	out := map[string]*types.Package{}
	for _, f := range files {
		if f == nil {
			continue
		}
		for _, is := range f.Imports {
			if is == nil || is.Path == nil {
				continue
			}
			p := strings.Trim(is.Path.Value, `"`)
			imp := byPath[p]
			if imp == nil {
				continue
			}
			local := imp.Name()
			if is.Name != nil && is.Name.Name != "" && is.Name.Name != "_" && is.Name.Name != "." {
				local = is.Name.Name
			}
			out[local] = imp
		}
	}
	return out
}

// typeHasMutableRef reports whether typ is or contains a pointer, slice, map,
// or interface through which a value receiver can mutate frozen /p/ state.
func typeHasMutableRef(typ types.Type, seen map[types.Type]bool) bool {
	if typ == nil {
		return false
	}
	typ = types.Unalias(typ)
	if seen[typ] {
		return false
	}
	seen[typ] = true
	switch u := typ.Underlying().(type) {
	case *types.Pointer, *types.Slice, *types.Map, *types.Interface:
		return true
	case *types.Array:
		return typeHasMutableRef(u.Elem(), seen)
	case *types.Struct:
		for i := 0; i < u.NumFields(); i++ {
			if typeHasMutableRef(u.Field(i).Type(), seen) {
				return true
			}
		}
	}
	return false
}

// receiverFrozen reports whether a call writes /p/ state through its receiver:
// a pointer receiver, or a value receiver holding a reference (pointer/slice/
// map/interface), called on a /p/ package variable, a local holding one, or a
// /p/ call result returning one, whose body writes through the receiver.
func (t *translator) receiverFrozen(call *gnolang.CallExpr, fn *types.Func) bool {
	sig, _ := fn.Type().(*types.Signature)
	if sig == nil || sig.Recv() == nil {
		return false
	}
	recvTyp := sig.Recv().Type()
	isPtr := isPointer(recvTyp)
	if !isPtr && !typeHasMutableRef(recvTyp, map[types.Type]bool{}) {
		return false
	}
	if !t.receiverFromPState(call) {
		return false
	}
	_, isValStruct := types.Unalias(recvTyp).Underlying().(*types.Struct)
	var valStructTyp types.Type
	if !isPtr && isValStruct {
		valStructTyp = recvTyp
	}
	return t.methodWritesRecv(fn, valStructTyp)
}

// receiverFromPState: the receiver is a /p/ package variable, a local holding
// one (typeIndex.stateAt records those), or a call returning /p/ state,
// including method expressions (*p.T).M(p.Global) and field/index/deref chains.
func (t *translator) receiverFromPState(call *gnolang.CallExpr) bool {
	sel, ok := call.Func.(*gnolang.SelectorExpr)
	if !ok {
		return false
	}
	recv := sel.X
	if t.ti.denotesType(sel.X.GetSpan()) {
		if len(call.Args) == 0 {
			return false
		}
		recv = call.Args[0]
	}
	return t.exprFromPState(recv)
}

func (t *translator) exprFromPState(e gnolang.Expr) bool {
	if e == nil || t.ti == nil {
		return false
	}
	switch x := e.(type) {
	case *gnolang.NameExpr:
		return t.ti.stateAt[[2]int{x.GetSpan().Pos.Line, x.GetSpan().Pos.Column}]
	case *gnolang.SelectorExpr:
		if t.ti.pPkgAt[[2]int{x.GetSpan().Pos.Line, x.GetSpan().Pos.Column}] {
			return true
		}
		return t.exprFromPState(x.X)
	case *gnolang.IndexExpr:
		return t.exprFromPState(x.X)
	case *gnolang.StarExpr:
		return t.exprFromPState(x.X)
	case *gnolang.RefExpr:
		return t.exprFromPState(x.X)
	case *gnolang.SliceExpr:
		return t.exprFromPState(x.X)
	case *gnolang.TypeAssertExpr:
		return t.exprFromPState(x.X)
	case *gnolang.CompositeLitExpr:
		for i := range x.Elts {
			if t.exprFromPState(x.Elts[i].Key) || t.exprFromPState(x.Elts[i].Value) {
				return true
			}
		}
	case *gnolang.KeyValueExpr:
		return t.exprFromPState(x.Key) || t.exprFromPState(x.Value)
	case *gnolang.CallExpr:
		if fn := t.calleeFunc(x); fn != nil && fn.Pkg() != nil {
			p := fn.Pkg().Path()
			if !isRealmPath(p) && strings.Contains(p, "/p/") && funcReturnsPStateSlotAST(t.ti.impAST, fn, 0, map[string]bool{}) {
				return true
			}
		}
		if sel, ok := x.Func.(*gnolang.SelectorExpr); ok && !t.ti.isPackage(sel.X.GetSpan()) {
			if t.exprFromPState(sel.X) {
				return true
			}
		}
		for _, a := range x.Args {
			if t.exprFromPState(a) {
				return true
			}
		}
	}
	return false
}

// funcReturnsPStateAST reports whether /p/ function fn may return a reference
// into frozen /p/ package state in any return position.
func funcReturnsPStateAST(impAST map[string][]*ast.File, fn *types.Func, seen map[string]bool) bool {
	return funcReturnsPStateSlotAST(impAST, fn, -1, seen)
}

// funcReturnsPStateSlotAST reports whether /p/ function fn may return a
// reference into frozen /p/ package state in return position slot (or any
// return position when slot < 0). Fresh constructors that only touch package
// sentinel vars on an error return slot (e.g. `return nil, ErrExists` vs
// `return freshObj, nil`) do not taint slot 0.
func funcReturnsPStateSlotAST(impAST map[string][]*ast.File, fn *types.Func, slot int, seen map[string]bool) bool {
	if fn == nil || fn.Pkg() == nil {
		return false
	}
	key := fmt.Sprintf("%s::%s|%d", fn.Pkg().Path(), fn.FullName(), slot)
	if seen[key] {
		return false
	}
	seen[key] = true
	files := impAST[fn.Pkg().Path()]
	if len(files) == 0 {
		return false
	}
	funcs, methods := astFuncs(files)
	root := findFunc(fn, funcs, methods)
	if root == nil || root.Body == nil {
		return false
	}
	vars := map[string]bool{}
	for _, name := range fn.Pkg().Scope().Names() {
		if _, ok := fn.Pkg().Scope().Lookup(name).(*types.Var); ok {
			vars[name] = true
		}
	}
	impMap := pkgImportMap(files, fn.Pkg())
	sh := fieldListNames(root.Recv, root.Type.Params, root.Type.Results)
	localShadow := map[string]bool{}
	for k := range sh {
		localShadow[k] = true
	}
	ast.Inspect(root.Body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.AssignStmt:
			if x.Tok == token.DEFINE {
				for _, l := range x.Lhs {
					if id, ok := l.(*ast.Ident); ok && id.Name != "_" {
						localShadow[id.Name] = true
					}
				}
			}
		case *ast.ValueSpec:
			for _, id := range x.Names {
				if id != nil && id.Name != "_" {
					localShadow[id.Name] = true
				}
			}
		}
		return true
	})
	activeVars := subtractMap(vars, sh)
	aliases := map[string]bool{}
	var exprReachesPStateSlot func(e ast.Expr, callSlot int) bool
	exprReachesPStateSlot = func(e ast.Expr, callSlot int) bool {
		if e == nil {
			return false
		}
		if call, ok := e.(*ast.CallExpr); ok && callSlot >= 0 {
			if id, ok := call.Fun.(*ast.Ident); ok {
				if sub := fn.Pkg().Scope().Lookup(id.Name); sub != nil {
					if sf, ok := sub.(*types.Func); ok {
						if funcReturnsPStateSlotAST(impAST, sf, callSlot, seen) {
							return true
						}
						for _, a := range call.Args {
							if exprReachesPStateSlot(a, 0) {
								return true
							}
						}
						return false
					}
				}
			} else if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
				if id, ok := sel.X.(*ast.Ident); ok {
					if imp := impMap[id.Name]; imp != nil && strings.Contains(imp.Path(), "/p/") {
						if sf, ok := imp.Scope().Lookup(sel.Sel.Name).(*types.Func); ok {
							if funcReturnsPStateSlotAST(impAST, sf, callSlot, seen) {
								return true
							}
							for _, a := range call.Args {
								if exprReachesPStateSlot(a, 0) {
									return true
								}
							}
							return false
						}
					}
				}
			}
		}
		hit := false
		ast.Inspect(e, func(n ast.Node) bool {
			if hit || n == nil {
				return false
			}
			switch x := n.(type) {
			case *ast.Ident:
				if activeVars[x.Name] || aliases[x.Name] {
					hit = true
					return false
				}
			case *ast.CallExpr:
				if id, ok := x.Fun.(*ast.Ident); ok {
					if sub := fn.Pkg().Scope().Lookup(id.Name); sub != nil {
						if sf, ok := sub.(*types.Func); ok && funcReturnsPStateSlotAST(impAST, sf, 0, seen) {
							hit = true
							return false
						}
					} else if !localShadow[id.Name] {
						switch id.Name {
						case "make", "new", "len", "cap", "append", "copy", "min", "max", "panic":
							return true
						}
					}
				} else if sel, ok := x.Fun.(*ast.SelectorExpr); ok {
					if id, ok := sel.X.(*ast.Ident); ok {
						if imp := impMap[id.Name]; imp != nil && strings.Contains(imp.Path(), "/p/") {
							if sf, ok := imp.Scope().Lookup(sel.Sel.Name).(*types.Func); ok {
								if funcReturnsPStateSlotAST(impAST, sf, 0, seen) {
									hit = true
									return false
								}
							} else if _, isVar := imp.Scope().Lookup(sel.Sel.Name).(*types.Var); isVar {
								hit = true
								return false
							}
						}
					}
				}
			case *ast.SelectorExpr:
				if id, ok := x.X.(*ast.Ident); ok {
					if imp := impMap[id.Name]; imp != nil && strings.Contains(imp.Path(), "/p/") {
						if _, isVar := imp.Scope().Lookup(x.Sel.Name).(*types.Var); isVar {
							hit = true
							return false
						}
					}
				}
			}
			return true
		})
		return hit
	}
	exprReachesPState := func(e ast.Expr) bool { return exprReachesPStateSlot(e, -1) }
	// Fixed-point propagate local variables that receive a /p/ package variable
	// or a reference returned by another /p/ getter. Package vars merely read in
	// guards or `panic(Err...)` do not taint fresh constructor return values.
	for changed := true; changed; {
		changed = false
		ast.Inspect(root.Body, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.AssignStmt:
				if len(x.Rhs) == len(x.Lhs) {
					for i, l := range x.Lhs {
						if !exprReachesPStateSlot(x.Rhs[i], 0) {
							continue
						}
						if nm := rootIdent(l); nm != "" && nm != "_" && !aliases[nm] {
							aliases[nm] = true
							changed = true
						}
					}
				} else if len(x.Rhs) == 1 && len(x.Lhs) > 1 {
					for i, l := range x.Lhs {
						if !exprReachesPStateSlot(x.Rhs[0], i) {
							continue
						}
						if nm := rootIdent(l); nm != "" && nm != "_" && !aliases[nm] {
							aliases[nm] = true
							changed = true
						}
					}
				}
			case *ast.ValueSpec:
				for i, nm := range x.Names {
					if nm == nil || nm.Name == "_" || aliases[nm.Name] {
						continue
					}
					if i < len(x.Values) && exprReachesPStateSlot(x.Values[i], 0) {
						aliases[nm.Name] = true
						changed = true
					}
				}
			}
			return true
		})
	}
	var namedResultList []string
	if root.Type.Results != nil {
		for _, f := range root.Type.Results.List {
			if len(f.Names) == 0 {
				namedResultList = append(namedResultList, "")
				continue
			}
			for _, n := range f.Names {
				namedResultList = append(namedResultList, n.Name)
			}
		}
	}
	mayReturn := false
	ast.Inspect(root.Body, func(n ast.Node) bool {
		if mayReturn || n == nil {
			return false
		}
		if _, isLit := n.(*ast.FuncLit); isLit {
			return false
		}
		ret, ok := n.(*ast.ReturnStmt)
		if !ok {
			return true
		}
		if len(ret.Results) == 0 {
			if slot >= 0 {
				if slot < len(namedResultList) && namedResultList[slot] != "" && aliases[namedResultList[slot]] {
					mayReturn = true
				}
				return false
			}
			for _, nr := range namedResultList {
				if nr != "" && aliases[nr] {
					mayReturn = true
					return false
				}
			}
			return false
		}
		if slot >= 0 {
			if slot < len(ret.Results) {
				if exprReachesPStateSlot(ret.Results[slot], 0) {
					mayReturn = true
				}
			} else if len(ret.Results) == 1 {
				if exprReachesPStateSlot(ret.Results[0], slot) {
					mayReturn = true
				}
			}
			return false
		}
		for _, r := range ret.Results {
			if exprReachesPState(r) {
				mayReturn = true
				return false
			}
		}
		return false
	})
	return mayReturn
}

// methodWritesRecv: the method's body (directly, via local aliases, inside a
// closure, or through helper functions/methods of the same or imported package)
// assigns a field, an element, or the pointee of its receiver. When
// valStructTyp is non-nil, direct non-pointer-promoted 1-hop writes to fields
// of the copied struct (`h.V = 1`) are ignored while writes through pointer/
// slice/map fields or pointer-embedded promoted fields (`e.V = 99` on
// `struct { *Inner }`, `*h.P = 1`, `h.P.V = 1`, `h.S[0] = 1`, `p := h.P; *p = 1`)
// still count.
func (t *translator) methodWritesRecv(fn *types.Func, valStructTyp types.Type) bool {
	files := t.ti.impAST[fn.Pkg().Path()]
	funcs, methods := astFuncs(files)
	root := findFunc(fn, funcs, methods)
	if root == nil || root.Body == nil || root.Recv == nil {
		return false
	}
	impMap := pkgImportMap(files, fn.Pkg())
	return t.funcWritesParam(fn.Pkg(), root, -1, valStructTyp, funcs, methods, impMap, map[string]bool{})
}

func (t *translator) funcWritesParam(pkg *types.Package, fd *ast.FuncDecl, paramIdx int, valStructTyp types.Type, funcs map[string]*ast.FuncDecl, methods map[string][]*ast.FuncDecl, impMap map[string]*types.Package, seen map[string]bool) bool {
	if fd == nil || fd.Body == nil {
		return false
	}
	pkgPath := ""
	if pkg != nil {
		pkgPath = pkg.Path()
	}
	key := fmt.Sprintf("%s|%s.%s|%d|%v", pkgPath, astRecvName(fd.Recv), fd.Name.Name, paramIdx, valStructTyp != nil)
	if seen[key] {
		return false
	}
	seen[key] = true
	var rootName string
	if paramIdx < 0 {
		if fd.Recv == nil || len(fd.Recv.List) == 0 || len(fd.Recv.List[0].Names) == 0 {
			return false
		}
		rootName = fd.Recv.List[0].Names[0].Name
	} else {
		var ok bool
		rootName, ok = launderParamName(fd.Type.Params, paramIdx)
		if !ok {
			return false
		}
	}
	if rootName == "" || rootName == "_" {
		return false
	}
	aliases := collectFrozenAliases(fd.Body, map[string]bool{rootName: true})
	var skipValStruct map[string]types.Type
	if valStructTyp != nil {
		skipValStruct = map[string]types.Type{rootName: valStructTyp}
	}
	return t.blockWritesThrough(pkg, fd.Body, nil, aliases, skipValStruct, funcs, methods, impMap, seen)
}

func (t *translator) funcLitWritesParam(pkg *types.Package, fl *ast.FuncLit, paramIdx int, funcs map[string]*ast.FuncDecl, methods map[string][]*ast.FuncDecl, impMap map[string]*types.Package, seen map[string]bool) bool {
	if fl == nil || fl.Body == nil || fl.Type == nil {
		return false
	}
	pname, ok := launderParamName(fl.Type.Params, paramIdx)
	if !ok || pname == "" || pname == "_" {
		return false
	}
	aliases := collectFrozenAliases(fl.Body, map[string]bool{pname: true})
	return t.blockWritesThrough(pkg, fl.Body, nil, aliases, nil, funcs, methods, impMap, seen)
}

// collectFrozenAliases computes local variables assigned from roots (directly
// or through field/index/deref/address-of/slice/type-assert/composite/call),
// including across closure bodies.
func collectFrozenAliases(body *ast.BlockStmt, roots map[string]bool) map[string]bool {
	aliases := map[string]bool{}
	for k := range roots {
		aliases[k] = true
	}
	changed := true
	for changed {
		changed = false
		ast.Inspect(body, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.AssignStmt:
				if len(x.Lhs) == len(x.Rhs) {
					for i, r := range x.Rhs {
						if !rootedAt(r, aliases, true) {
							continue
						}
						if id, ok := x.Lhs[i].(*ast.Ident); ok && id.Name != "_" && !aliases[id.Name] {
							aliases[id.Name] = true
							changed = true
						}
					}
				} else if len(x.Rhs) == 1 && rootedAt(x.Rhs[0], aliases, true) {
					for _, l := range x.Lhs {
						if id, ok := l.(*ast.Ident); ok && id.Name != "_" && !aliases[id.Name] {
							aliases[id.Name] = true
							changed = true
						}
					}
				}
			case *ast.ValueSpec:
				if len(x.Names) == len(x.Values) {
					for i, r := range x.Values {
						if rootedAt(r, aliases, true) {
							id := x.Names[i]
							if id.Name != "_" && !aliases[id.Name] {
								aliases[id.Name] = true
								changed = true
							}
						}
					}
				} else if len(x.Values) == 1 && rootedAt(x.Values[0], aliases, true) {
					for _, id := range x.Names {
						if id.Name != "_" && !aliases[id.Name] {
							aliases[id.Name] = true
							changed = true
						}
					}
				}
			case *ast.RangeStmt:
				if rootedAt(x.X, aliases, true) {
					for _, tgt := range []ast.Expr{x.Key, x.Value} {
						if id, ok := tgt.(*ast.Ident); ok && id.Name != "_" && !aliases[id.Name] {
							aliases[id.Name] = true
							changed = true
						}
					}
				}
			}
			return true
		})
	}
	return aliases
}

func unwrapFuncLit(e ast.Expr) *ast.FuncLit {
	for e != nil {
		switch x := e.(type) {
		case *ast.ParenExpr:
			e = x.X
		case *ast.FuncLit:
			return x
		default:
			return nil
		}
	}
	return nil
}

// blockWritesThrough reports whether body writes directly to any name in
// directVars (bare or through field/index/deref) or writes through any name in
// aliases (field/index/deref, builtins delete/copy/clear/append, IIFEs/closures,
// or via calls to same-package/imported helpers and methods), descending into closures.
func (t *translator) blockWritesThrough(pkg *types.Package, body *ast.BlockStmt, directVars, aliases map[string]bool, skipValStruct map[string]types.Type, funcs map[string]*ast.FuncDecl, methods map[string][]*ast.FuncDecl, impMap map[string]*types.Package, seen map[string]bool) bool {
	if body == nil {
		return false
	}
	writesExpr := func(e ast.Expr) bool {
		if len(directVars) > 0 && rootedAt(e, directVars, true) {
			return true
		}
		if len(skipValStruct) > 0 {
			if sel, ok := e.(*ast.SelectorExpr); ok {
				if id, ok := sel.X.(*ast.Ident); ok {
					if rt := skipValStruct[id.Name]; rt != nil {
						if obj, _, indirect := types.LookupFieldOrMethod(rt, false, pkg, sel.Sel.Name); obj != nil && !indirect {
							return false // direct (non-pointer-promoted) field write on copied value-struct receiver
						}
					}
				}
			}
		}
		return rootedAt(e, aliases, false)
	}
	reaches := func(e ast.Expr) bool {
		return (len(directVars) > 0 && rootedAt(e, directVars, true)) || rootedAt(e, aliases, true)
	}
	// Collect function literals defined inside body and package-level var
	// initializers so indirect invocations (local or package-var closure,
	// struct-held closure, etc.) passing a tracked arg are checked.
	var bodyLits []*ast.FuncLit
	localShadow := map[string]bool{}
	for k := range directVars {
		localShadow[k] = true
	}
	for k := range aliases {
		localShadow[k] = true
	}
	ast.Inspect(body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.FuncLit:
			bodyLits = append(bodyLits, x)
		case *ast.AssignStmt:
			if x.Tok == token.DEFINE {
				for _, l := range x.Lhs {
					if id, ok := l.(*ast.Ident); ok && id.Name != "_" {
						localShadow[id.Name] = true
					}
				}
			}
		case *ast.ValueSpec:
			for _, id := range x.Names {
				if id != nil && id.Name != "_" {
					localShadow[id.Name] = true
				}
			}
		}
		return true
	})
	if t.ti != nil && pkg != nil {
		_, _, pkgLits := pkgVarFuncLits(t.ti.impAST[pkg.Path()])
		bodyLits = append(bodyLits, pkgLits...)
	}
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		if found || n == nil {
			return false
		}
		switch x := n.(type) {
		case *ast.FuncLit:
			// Descend into closures, subtracting any parameter names that
			// shadow tracked variables or aliases.
			sh := fieldListNames(x.Type.Params, x.Type.Results)
			dv := subtractMap(directVars, sh)
			al := subtractMap(aliases, sh)
			sk := subtractTypeMap(skipValStruct, sh)
			if len(dv) > 0 || len(al) > 0 {
				if t.blockWritesThrough(pkg, x.Body, dv, al, sk, funcs, methods, impMap, seen) {
					found = true
				}
			}
			return false
		case *ast.AssignStmt:
			for _, l := range x.Lhs {
				if writesExpr(l) {
					found = true
					return false
				}
			}
		case *ast.IncDecStmt:
			if writesExpr(x.X) {
				found = true
				return false
			}
		case *ast.RangeStmt:
			if x.Tok == token.ASSIGN {
				for _, e := range []ast.Expr{x.Key, x.Value} {
					if e != nil && writesExpr(e) {
						found = true
						return false
					}
				}
			}
		case *ast.CallExpr:
			if fl := unwrapFuncLit(x.Fun); fl != nil {
				for i, a := range x.Args {
					if reaches(a) && t.funcLitWritesParam(pkg, fl, i, funcs, methods, impMap, seen) {
						found = true
						return false
					}
				}
				return true
			}
			if id, ok := x.Fun.(*ast.Ident); ok {
				if callee := funcs[id.Name]; callee != nil {
					for i, a := range x.Args {
						if reaches(a) && t.funcWritesParam(pkg, callee, i, nil, funcs, methods, impMap, seen) {
							found = true
							return false
						}
					}
					return true
				}
				pkgShadow := pkg != nil && pkg.Scope().Lookup(id.Name) != nil
				if !localShadow[id.Name] && !pkgShadow {
					switch id.Name {
					case "len", "cap":
						return true
					case "delete", "copy", "clear", "append":
						if len(x.Args) > 0 && reaches(x.Args[0]) {
							found = true
							return false
						}
						return true
					}
				}
				// Indirect call through local closure variable (`fn(b)`).
				for i, a := range x.Args {
					if !reaches(a) {
						continue
					}
					for _, fl := range bodyLits {
						if t.funcLitWritesParam(pkg, fl, i, funcs, methods, impMap, seen) {
							found = true
							return false
						}
					}
				}
			} else if sel, ok := x.Fun.(*ast.SelectorExpr); ok {
				if id, ok := sel.X.(*ast.Ident); ok && impMap[id.Name] != nil && t.ti != nil {
					imp := impMap[id.Name]
					impFiles := t.ti.impAST[imp.Path()]
					impFuncs, impMethods := astFuncs(impFiles)
					impImpMap := pkgImportMap(impFiles, imp)
					if impDecl := impFuncs[sel.Sel.Name]; impDecl != nil {
						for i, a := range x.Args {
							if reaches(a) && t.funcWritesParam(imp, impDecl, i, nil, impFuncs, impMethods, impImpMap, seen) {
								found = true
								return false
							}
						}
					}
					return true
				}
				ms := methods[sel.Sel.Name]
				isMethodExpr := false
				unwrapped := sel.X
				for {
					if pe, ok := unwrapped.(*ast.ParenExpr); ok {
						unwrapped = pe.X
						continue
					}
					break
				}
				switch sx := unwrapped.(type) {
				case *ast.StarExpr:
					isMethodExpr = true
				case *ast.Ident:
					if pkg != nil {
						if _, isTN := pkg.Scope().Lookup(sx.Name).(*types.TypeName); isTN {
							isMethodExpr = true
						}
					}
				case *ast.SelectorExpr:
					if pid, ok := sx.X.(*ast.Ident); ok {
						if imp := impMap[pid.Name]; imp != nil {
							if _, isTN := imp.Scope().Lookup(sx.Sel.Name).(*types.TypeName); isTN {
								isMethodExpr = true
							}
						}
					}
				}
				if !isMethodExpr && reaches(sel.X) {
					for _, m := range ms {
						if t.funcWritesParam(pkg, m, -1, nil, funcs, methods, impMap, seen) {
							found = true
							return false
						}
					}
				}
				for i, a := range x.Args {
					if !reaches(a) {
						continue
					}
					pidx := i
					if isMethodExpr {
						pidx = i - 1 // Args[0] is the receiver (-1), Args[1..] are params 0..
					}
					for _, m := range ms {
						if t.funcWritesParam(pkg, m, pidx, nil, funcs, methods, impMap, seen) {
							found = true
							return false
						}
					}
					for _, fl := range bodyLits {
						if t.funcLitWritesParam(pkg, fl, i, funcs, methods, impMap, seen) {
							found = true
							return false
						}
					}
				}
			} else if len(bodyLits) > 0 {
				for i, a := range x.Args {
					if !reaches(a) {
						continue
					}
					for _, fl := range bodyLits {
						if t.funcLitWritesParam(pkg, fl, i, funcs, methods, impMap, seen) {
							found = true
							return false
						}
					}
				}
			}
		}
		return true
	})
	return found
}

func subtractTypeMap(src map[string]types.Type, drop map[string]bool) map[string]types.Type {
	if len(src) == 0 {
		return nil
	}
	out := map[string]types.Type{}
	for k, v := range src {
		if !drop[k] {
			out[k] = v
		}
	}
	return out
}

func fieldListNames(fls ...*ast.FieldList) map[string]bool {
	out := map[string]bool{}
	for _, fl := range fls {
		if fl == nil {
			continue
		}
		for _, f := range fl.List {
			for _, n := range f.Names {
				if n.Name != "" && n.Name != "_" {
					out[n.Name] = true
				}
			}
		}
	}
	return out
}

func subtractMap(src, drop map[string]bool) map[string]bool {
	if len(src) == 0 {
		return nil
	}
	out := map[string]bool{}
	for k := range src {
		if !drop[k] {
			out[k] = true
		}
	}
	return out
}

// pkgVarFuncLits collects function literals (and named function references)
// assigned to package-level variables in var declarations or init() bodies.
func pkgVarFuncLits(files []*ast.File) (map[string][]*ast.FuncLit, map[string][]string, []*ast.FuncLit) {
	byVar := map[string][]*ast.FuncLit{}
	fnRefs := map[string][]string{}
	var all []*ast.FuncLit
	collectExpr := func(varName string, e ast.Expr) {
		if e == nil {
			return
		}
		ast.Inspect(e, func(n ast.Node) bool {
			if fl, ok := n.(*ast.FuncLit); ok {
				if varName != "" {
					byVar[varName] = append(byVar[varName], fl)
				}
				all = append(all, fl)
				return false
			}
			return true
		})
		if varName != "" {
			if id, ok := e.(*ast.Ident); ok {
				fnRefs[varName] = append(fnRefs[varName], id.Name)
			}
		}
	}
	for _, f := range files {
		for _, d := range f.Decls {
			switch decl := d.(type) {
			case *ast.GenDecl:
				if decl.Tok != token.VAR {
					continue
				}
				for _, sp := range decl.Specs {
					vs, ok := sp.(*ast.ValueSpec)
					if !ok {
						continue
					}
					for i, val := range vs.Values {
						name := ""
						if i < len(vs.Names) {
							name = vs.Names[i].Name
						}
						collectExpr(name, val)
					}
				}
			case *ast.FuncDecl:
				if decl.Recv == nil && decl.Name.Name == "init" && decl.Body != nil {
					ast.Inspect(decl.Body, func(n ast.Node) bool {
						if as, ok := n.(*ast.AssignStmt); ok && len(as.Lhs) == len(as.Rhs) {
							for i, r := range as.Rhs {
								name := ""
								if id, ok := as.Lhs[i].(*ast.Ident); ok {
									name = id.Name
								}
								collectExpr(name, r)
							}
						}
						return true
					})
				}
			}
		}
	}
	return byVar, fnRefs, all
}

// astFuncs indexes one package's declarations: top-level functions by name,
// methods by method name (a call through any receiver of the package).
func astFuncs(files []*ast.File) (map[string]*ast.FuncDecl, map[string][]*ast.FuncDecl) {
	funcs := map[string]*ast.FuncDecl{}
	methods := map[string][]*ast.FuncDecl{}
	for _, f := range files {
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Body == nil {
				continue
			}
			if fd.Recv == nil || len(fd.Recv.List) == 0 {
				funcs[fd.Name.Name] = fd
				continue
			}
			methods[fd.Name.Name] = append(methods[fd.Name.Name], fd)
		}
	}
	return funcs, methods
}

// findFunc locates fn's declaration in the package's parsed files.
func findFunc(fn *types.Func, funcs map[string]*ast.FuncDecl, methods map[string][]*ast.FuncDecl) *ast.FuncDecl {
	sig, _ := fn.Type().(*types.Signature)
	if sig == nil || sig.Recv() == nil {
		return funcs[fn.Name()]
	}
	recv := namedType(sig.Recv().Type())
	for _, fd := range methods[fn.Name()] {
		if recv == nil || astRecvName(fd.Recv) == recv.Obj().Name() {
			return fd
		}
	}
	return nil
}

// astRecvName is the bare type name of a method declaration's receiver.
func astRecvName(recv *ast.FieldList) string {
	if recv == nil || len(recv.List) == 0 {
		return ""
	}
	e := recv.List[0].Type
	for {
		switch x := e.(type) {
		case *ast.StarExpr:
			e = x.X
		case *ast.ParenExpr:
			e = x.X
		case *ast.IndexExpr:
			e = x.X
		case *ast.IndexListExpr:
			e = x.X
		case *ast.Ident:
			return x.Name
		default:
			return ""
		}
	}
}

// bodyWritesCross walks fd's body (including closures, local aliases of
// package variables or imported /p/ globals, direct cross-/p/ writes,
// same-package calls, and cross-/p/ calls into imported /p/ packages that
// write their own frozen state).
func (t *translator) bodyWritesCross(fd *ast.FuncDecl, pkg *types.Package, vars map[string]bool, funcs map[string]*ast.FuncDecl, methods map[string][]*ast.FuncDecl, impMap map[string]*types.Package, seen map[*ast.FuncDecl]bool, seenPkgFn map[string]bool) bool {
	if fd == nil || fd.Body == nil {
		return false
	}
	sh := fieldListNames(fd.Recv, fd.Type.Params, fd.Type.Results)
	activeVars := subtractMap(vars, sh)
	isImportedPState := func(e ast.Expr) bool {
		imp := t.importedPStateOfExpr(e, impMap, sh)
		return imp != nil && !isRealmPath(imp.Path()) && strings.Contains(imp.Path(), "/p/")
	}
	// Seed aliases with local variables initialized/assigned from either local
	// package vars OR imported /p/ package globals (e.g. `p := pb.GlobalB`).
	seedAliases := map[string]bool{}
	for k := range activeVars {
		seedAliases[k] = true
	}
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.AssignStmt:
			if len(x.Lhs) == len(x.Rhs) {
				for i, r := range x.Rhs {
					if isImportedPState(r) {
						if id, ok := x.Lhs[i].(*ast.Ident); ok && id.Name != "_" {
							seedAliases[id.Name] = true
						}
					}
				}
			} else if len(x.Rhs) == 1 && isImportedPState(x.Rhs[0]) {
				for _, l := range x.Lhs {
					if id, ok := l.(*ast.Ident); ok && id.Name != "_" {
						seedAliases[id.Name] = true
					}
				}
			}
		case *ast.ValueSpec:
			if len(x.Names) == len(x.Values) {
				for i, r := range x.Values {
					if isImportedPState(r) && x.Names[i].Name != "_" {
						seedAliases[x.Names[i].Name] = true
					}
				}
			} else if len(x.Values) == 1 && isImportedPState(x.Values[0]) {
				for _, id := range x.Names {
					if id.Name != "_" {
						seedAliases[id.Name] = true
					}
				}
			}
		case *ast.RangeStmt:
			if isImportedPState(x.X) {
				for _, tgt := range []ast.Expr{x.Key, x.Value} {
					if id, ok := tgt.(*ast.Ident); ok && id.Name != "_" {
						seedAliases[id.Name] = true
					}
				}
			}
		}
		return true
	})
	aliases := collectFrozenAliases(fd.Body, seedAliases)
	if t.blockWritesThrough(pkg, fd.Body, activeVars, aliases, nil, funcs, methods, impMap, map[string]bool{}) {
		return true
	}
	found := false
	reachesLocal := func(e ast.Expr) bool {
		return isImportedPState(e) || writesPkgVar(e, activeVars) || writesPkgVar(e, aliases) || exprContainsAny(e, activeVars, aliases)
	}
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		if found || n == nil {
			return false
		}
		switch x := n.(type) {
		case *ast.AssignStmt:
			for _, l := range x.Lhs {
				if isImportedPState(l) {
					found = true
					return false
				}
			}
		case *ast.IncDecStmt:
			if isImportedPState(x.X) {
				found = true
				return false
			}
		case *ast.RangeStmt:
			if x.Tok == token.ASSIGN {
				for _, e := range []ast.Expr{x.Key, x.Value} {
					if e != nil && isImportedPState(e) {
						found = true
						return false
					}
				}
			}
		case *ast.CallExpr:
			// Direct builtins or same-package/IIFE calls passed imported /p/ state directly (e.g. delete(pb.GlobalMap, k), helper(pb.GlobalB)).
			if fl := unwrapFuncLit(x.Fun); fl != nil {
				for i, a := range x.Args {
					if isImportedPState(a) && t.funcLitWritesParam(pkg, fl, i, funcs, methods, impMap, map[string]bool{}) {
						found = true
						return false
					}
				}
			} else if id, ok := x.Fun.(*ast.Ident); ok {
				switch id.Name {
				case "delete", "copy", "clear", "append":
					if len(x.Args) > 0 && isImportedPState(x.Args[0]) {
						found = true
						return false
					}
				default:
					if callee := funcs[id.Name]; callee != nil {
						for i, a := range x.Args {
							if isImportedPState(a) && t.funcWritesParam(pkg, callee, i, nil, funcs, methods, impMap, map[string]bool{}) {
								found = true
								return false
							}
						}
					}
				}
			}
			// Cross-/p/ function call (e.g. plib2.Touch() or plib2.Mutate(GlobalBox))
			// or method on imported /p/ state or a local /p/ var of an imported /p/ type.
			if sel, ok := x.Fun.(*ast.SelectorExpr); ok {
				if id, ok := sel.X.(*ast.Ident); ok && !sh[id.Name] {
					if imp := impMap[id.Name]; imp != nil && !isRealmPath(imp.Path()) && strings.Contains(imp.Path(), "/p/") {
						if impFn, ok := imp.Scope().Lookup(sel.Sel.Name).(*types.Func); ok {
							if !t.specContracted(impFn) && t.frozenWriterPkg(imp, impFn, seenPkgFn) {
								found = true
								return false
							}
						}
						impFiles := t.ti.impAST[imp.Path()]
						impFuncs, impMethods := astFuncs(impFiles)
						impImpMap := pkgImportMap(impFiles, imp)
						if impDecl := impFuncs[sel.Sel.Name]; impDecl != nil {
							for i, a := range x.Args {
								if reachesLocal(a) && t.funcWritesParam(imp, impDecl, i, nil, impFuncs, impMethods, impImpMap, map[string]bool{}) {
									found = true
									return false
								}
							}
						}
					}
				} else if imp := t.importedPStateOfExpr(sel.X, impMap, sh); imp != nil && !isRealmPath(imp.Path()) && strings.Contains(imp.Path(), "/p/") {
					impFiles := t.ti.impAST[imp.Path()]
					impFuncs, impMethods := astFuncs(impFiles)
					impImpMap := pkgImportMap(impFiles, imp)
					for _, m := range impMethods[sel.Sel.Name] {
						if t.funcWritesParam(imp, m, -1, nil, impFuncs, impMethods, impImpMap, map[string]bool{}) {
							found = true
							return false
						}
					}
				} else if reachesLocal(sel.X) {
					for _, imp := range impMap {
						if imp == nil || isRealmPath(imp.Path()) || !strings.Contains(imp.Path(), "/p/") {
							continue
						}
						impFiles := t.ti.impAST[imp.Path()]
						impFuncs, impMethods := astFuncs(impFiles)
						impImpMap := pkgImportMap(impFiles, imp)
						for _, m := range impMethods[sel.Sel.Name] {
							if t.funcWritesParam(imp, m, -1, nil, impFuncs, impMethods, impImpMap, map[string]bool{}) {
								found = true
								return false
							}
						}
					}
				}
			}
			for _, callee := range calleeDecls(x, funcs, methods) {
				if callee != nil && !seen[callee] {
					seen[callee] = true
					if callee.Body != nil && t.bodyWritesCross(callee, pkg, vars, funcs, methods, impMap, seen, seenPkgFn) {
						found = true
						return false
					}
				}
			}
			// Indirect calls through package-level function variables or container
			// fields holding package-level closures (e.g. `var mut = func() { Count++ }; func Bump() { mut() }`).
			if t.ti != nil && pkg != nil {
				varLits, fnRefs, allPkgLits := pkgVarFuncLits(t.ti.impAST[pkg.Path()])
				checkLits := func(lits []*ast.FuncLit) bool {
					for _, fl := range lits {
						if fl == nil || fl.Body == nil {
							continue
						}
						synth := &ast.FuncDecl{Type: fl.Type, Body: fl.Body}
						if t.bodyWritesCross(synth, pkg, vars, funcs, methods, impMap, seen, seenPkgFn) {
							return true
						}
					}
					return false
				}
				if id, ok := x.Fun.(*ast.Ident); ok && !sh[id.Name] && funcs[id.Name] == nil && vars[id.Name] {
					if checkLits(varLits[id.Name]) {
						found = true
						return false
					}
					for _, fnName := range fnRefs[id.Name] {
						if callee := funcs[fnName]; callee != nil && !seen[callee] {
							seen[callee] = true
							if callee.Body != nil && t.bodyWritesCross(callee, pkg, vars, funcs, methods, impMap, seen, seenPkgFn) {
								found = true
								return false
							}
						}
					}
				} else if _, isSel := x.Fun.(*ast.SelectorExpr); isSel && reachesLocal(x.Fun) {
					if checkLits(allPkgLits) {
						found = true
						return false
					}
				} else if _, isIdx := x.Fun.(*ast.IndexExpr); isIdx && reachesLocal(x.Fun) {
					if checkLits(allPkgLits) {
						found = true
						return false
					}
				}
			}
		}
		return true
	})
	return found
}

// exprContainsAny reports whether any identifier in e is in a or b.
func exprContainsAny(e ast.Expr, a, b map[string]bool) bool {
	if e == nil {
		return false
	}
	hit := false
	ast.Inspect(e, func(n ast.Node) bool {
		if hit || n == nil {
			return false
		}
		if id, ok := n.(*ast.Ident); ok && (a[id.Name] || b[id.Name]) {
			hit = true
			return false
		}
		return true
	})
	return hit
}

// importedPStateOfExpr returns the imported /p/ package if e is rooted at a
// package variable of an imported /p/ package (e.g. plib2.GlobalBox) or a call
// to an imported /p/ function that may return /p/ state (e.g.
// plib2.GetGlobalBox()). Fresh constructors like svg.NewCanvas(...) return nil.
func (t *translator) importedPStateOfExpr(e ast.Expr, impMap map[string]*types.Package, shadowed map[string]bool) *types.Package {
	for e != nil {
		switch x := e.(type) {
		case *ast.ParenExpr:
			e = x.X
		case *ast.SelectorExpr:
			if id, ok := x.X.(*ast.Ident); ok && !shadowed[id.Name] {
				if imp := impMap[id.Name]; imp != nil {
					if obj := imp.Scope().Lookup(x.Sel.Name); obj != nil {
						switch o := obj.(type) {
						case *types.Var:
							return imp
						case *types.Func:
							if !isRealmPath(imp.Path()) && strings.Contains(imp.Path(), "/p/") &&
								funcReturnsPStateAST(t.ti.impAST, o, map[string]bool{}) {
								return imp
							}
							return nil
						default:
							return nil
						}
					}
					return imp
				}
			}
			e = x.X
		case *ast.CallExpr:
			e = x.Fun
		case *ast.IndexExpr:
			e = x.X
		case *ast.StarExpr:
			e = x.X
		case *ast.SliceExpr:
			e = x.X
		case *ast.TypeAssertExpr:
			e = x.X
		case *ast.UnaryExpr:
			e = x.X
		case *ast.CompositeLit:
			for _, elt := range x.Elts {
				if imp := t.importedPStateOfExpr(elt, impMap, shadowed); imp != nil {
					return imp
				}
			}
			return nil
		case *ast.KeyValueExpr:
			if imp := t.importedPStateOfExpr(x.Value, impMap, shadowed); imp != nil {
				return imp
			}
			return t.importedPStateOfExpr(x.Key, impMap, shadowed)
		default:
			return nil
		}
	}
	return nil
}

// writesPkgVar: the expression names a package variable or reaches a write
// through one (a field, an element, or the pointer it holds).
func writesPkgVar(e ast.Expr, vars map[string]bool) bool {
	return rootedAt(e, vars, true)
}

// rootedAt reports whether e is a name in names, or a field, element,
// pointee, composite, or call rooted at one; bare says whether the name itself counts.
func rootedAt(e ast.Expr, names map[string]bool, bare bool) bool {
	switch x := e.(type) {
	case *ast.Ident:
		return bare && names[x.Name]
	case *ast.SelectorExpr:
		return rootedAt(x.X, names, true)
	case *ast.StarExpr:
		return rootedAt(x.X, names, true)
	case *ast.IndexExpr:
		return rootedAt(x.X, names, true)
	case *ast.IndexListExpr:
		return rootedAt(x.X, names, true)
	case *ast.SliceExpr:
		return rootedAt(x.X, names, true)
	case *ast.TypeAssertExpr:
		return rootedAt(x.X, names, true)
	case *ast.UnaryExpr:
		if x.Op == token.AND {
			return rootedAt(x.X, names, true)
		}
	case *ast.ParenExpr:
		return rootedAt(x.X, names, bare)
	case *ast.CompositeLit:
		for _, elt := range x.Elts {
			if rootedAt(elt, names, true) {
				return true
			}
		}
	case *ast.KeyValueExpr:
		return rootedAt(x.Key, names, true) || rootedAt(x.Value, names, true)
	case *ast.CallExpr:
		if id, ok := x.Fun.(*ast.Ident); ok && (id.Name == "len" || id.Name == "cap") {
			return false
		}
		if rootedAt(x.Fun, names, true) {
			return true
		}
		for _, a := range x.Args {
			if rootedAt(a, names, true) {
				return true
			}
		}
	}
	return false
}

// calleeDecls returns all package-local functions or methods a call may reach.
func calleeDecls(call *ast.CallExpr, funcs map[string]*ast.FuncDecl, methods map[string][]*ast.FuncDecl) []*ast.FuncDecl {
	switch fn := call.Fun.(type) {
	case *ast.Ident:
		if fd := funcs[fn.Name]; fd != nil {
			return []*ast.FuncDecl{fd}
		}
	case *ast.SelectorExpr:
		return methods[fn.Sel.Name]
	}
	return nil
}
