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
	"slices"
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
	if !isLibPath(path) {
		return
	}
	if t.specContracted(fn) {
		return
	}
	wrote, lent := t.callWritesFrozen(call, fn)
	if !wrote {
		return
	}
	if lent {
		t.errorf(call.GetSpan(), "unsupported: %s may run a method on a start value of %s, or a function one holds, that writes what it is handed or a package variable: the VM runs such code as that package, which may write only what it makes itself", callText(call.Func), path)
		return
	}
	t.errorf(call.GetSpan(), "unsupported: %s writes the frozen state of %s (a /p/ package variable after init; §3.3, §6 row 3)",
		callText(call.Func), path)
}

// callWritesFrozen: the call may assign a /p/ package variable, or write
// through one it is handed; or, lent, code it runs on one may write the rest.
func (t *translator) callWritesFrozen(call *gnolang.CallExpr, fn *types.Func) (wrote, lent bool) {
	var held []int
	args, sig := call.Args, fn.Type().(*types.Signature)
	if sel, ok := call.Func.(*gnolang.SelectorExpr); ok && sig.Recv() != nil {
		recv := sel.X
		if t.ti.denotesType(sel.X.GetSpan()) && len(args) > 0 {
			recv, args = args[0], args[1:]
		}
		if t.exprFromPState(recv) {
			held = append(held, -1)
		}
	}
	open := sig.Recv() != nil && mayHoldCode(sig.Recv().Type(), map[types.Type]bool{})
	for i, a := range args {
		if t.exprFromPState(a) {
			held = append(held, i)
		}
		if _, lit := a.(*gnolang.FuncLitExpr); !lit && mayHoldCode(t.ti.at(a.GetSpan()), map[types.Type]bool{}) {
			open = true
		}
	}
	wrote = t.mayWrite(fn, held, true, open)
	return wrote, t.ti.codeIndexOf().onLent[writeKey(fn, held, true, open)]
}

// mayHoldCode: a value of typ may lead to a function, or through an interface
// to a method, that no checked package holds. An unknown type may.
func mayHoldCode(typ types.Type, seen map[types.Type]bool) bool {
	if typ == nil {
		return true
	}
	if seen[typ] || isRealmValueType(typ) {
		return false
	}
	seen[typ] = true
	switch u := typeUnder(typ).(type) {
	case *types.Basic:
		return u.Kind() == types.Invalid
	case *types.Pointer:
		return mayHoldCode(u.Elem(), seen)
	case *types.Slice:
		return mayHoldCode(u.Elem(), seen)
	case *types.Array:
		return mayHoldCode(u.Elem(), seen)
	case *types.Map:
		return mayHoldCode(u.Key(), seen) || mayHoldCode(u.Elem(), seen)
	case *types.Struct:
		for i := 0; i < u.NumFields(); i++ {
			if mayHoldCode(u.Field(i).Type(), seen) {
				return true
			}
		}
		return false
	}
	return true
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
	default:
		unlisted(fn, 0) // nil: a function value, whose code the callers take as unknown, or a type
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
			if isLibPath(p) && t.ti.funcReturnsPStateSlotAST(fn, 0, map[string]bool{}) {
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
	case *gnolang.FuncLitExpr: // what it captures or returns, keptByOwn follows
	default:
		unlisted(x, kValue) // only what leads to a start value or holds one
	}
	return false
}

// funcReturnsPStateSlotAST reports whether /p/ function fn may return a
// reference into frozen /p/ package state in return position slot (or any
// return position when slot < 0). Fresh constructors that only touch package
// sentinel vars on an error return slot (e.g. `return nil, ErrExists` vs
// `return freshObj, nil`) do not taint slot 0.
func (ti *typeIndex) funcReturnsPStateSlotAST(fn *types.Func, slot int, seen map[string]bool) bool {
	if fn == nil || fn.Pkg() == nil {
		return false
	}
	key := fmt.Sprintf("%s::%s|%d", fn.Pkg().Path(), fn.FullName(), slot)
	if seen[key] {
		return false
	}
	seen[key] = true
	files := ti.impAST[fn.Pkg().Path()]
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
						if ti.funcReturnsPStateSlotAST(sf, callSlot, seen) {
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
					if imp := impMap[id.Name]; imp != nil && isLibPath(imp.Path()) {
						if sf, ok := imp.Scope().Lookup(sel.Sel.Name).(*types.Func); ok {
							if ti.funcReturnsPStateSlotAST(sf, callSlot, seen) {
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
						if sf, ok := sub.(*types.Func); ok && ti.funcReturnsPStateSlotAST(sf, 0, seen) {
							hit = true
							return false
						}
					} else {
						switch ti.builtinAST(id) {
						case "make", "new", "len", "cap", "append", "copy", "min", "max", "panic":
							return true
						}
					}
				} else if sel, ok := x.Fun.(*ast.SelectorExpr); ok {
					if id, ok := sel.X.(*ast.Ident); ok {
						if imp := impMap[id.Name]; imp != nil && isLibPath(imp.Path()) {
							if sf, ok := imp.Scope().Lookup(sel.Sel.Name).(*types.Func); ok {
								if ti.funcReturnsPStateSlotAST(sf, 0, seen) {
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
					if imp := impMap[id.Name]; imp != nil && isLibPath(imp.Path()) {
						if _, isVar := imp.Scope().Lookup(x.Sel.Name).(*types.Var); isVar {
							hit = true
							return false
						}
					}
				}
			case *ast.IndexExpr, *ast.SliceExpr, *ast.StarExpr, *ast.ParenExpr, *ast.TypeAssertExpr, *ast.UnaryExpr:
				// these begin at a name or a call, which is visited
			default:
				unlisted(n, kLeads) // only names lead to a package variable, and parts are visited
			}
			return true
		})
		return hit
	}
	exprReachesPState := func(e ast.Expr) bool { return exprReachesPStateSlot(e, -1) }
	// Fixed-point propagate local variables that receive a /p/ package variable
	// or a reference returned by another /p/ getter. Package vars merely read in
	// guards or `panic(Err...)` do not taint fresh constructor return values.
	given := false // code of its own got such a reference and may keep it anywhere
	changed := true
	taint := func(l ast.Expr) { // a number or a text holds no reference
		if nm := rootIdent(l); nm != "" && nm != "_" && !aliases[nm] && holdsRef(ti.typeOfAST(l)) {
			aliases[nm] = true
			changed = true
		}
	}
	for changed {
		changed = false
		ast.Inspect(root.Body, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.AssignStmt:
				for i, l := range x.Lhs {
					if len(x.Rhs) == len(x.Lhs) && exprReachesPStateSlot(x.Rhs[i], 0) ||
						len(x.Rhs) < len(x.Lhs) && exprReachesPStateSlot(x.Rhs[0], i) {
						taint(l)
					}
				}
			case *ast.ValueSpec:
				for i, nm := range x.Names {
					if len(x.Values) == len(x.Names) && exprReachesPStateSlot(x.Values[i], 0) ||
						len(x.Values) == 1 && len(x.Names) > 1 && exprReachesPStateSlot(x.Values[0], i) {
						taint(nm)
					}
				}
			case *ast.RangeStmt:
				if exprReachesPStateSlot(x.X, 0) {
					taint(x.Key)
					taint(x.Value)
				}
			case *ast.CallExpr: // what gets such a reference may keep it, and so may what it is called on
				if !slices.ContainsFunc(x.Args, exprReachesPState) {
					break
				}
				for _, a := range x.Args {
					taint(a)
				}
				switch f := ast.Unparen(x.Fun).(type) {
				case *ast.Ident:
					_, ok := fn.Pkg().Scope().Lookup(f.Name).(*types.Func)
					given = given || ti.builtinAST(f) == "" && (!ok || sh[f.Name]) // a closure may keep it in any local
				case *ast.SelectorExpr:
					taint(f.X)
				default:
					unlisted(f, 0) // no name says who runs: given
					given = true
				}
			case *ast.TypeSwitchStmt, *ast.IncDecStmt, *ast.FuncLit:
				// its assignment is visited; a number; and a closure's parameters are asked at its calls
			default:
				unlisted(x, kWrites|kBinds) // only what sets a local; the parts are visited
			}
			return true
		})
	}
	if given {
		return true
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

// writesPkgVar: the expression names a package variable or reaches a write
// through one (a field, an element, or the pointer it holds).
func (ti *typeIndex) writesPkgVar(e ast.Expr, vars map[string]bool) bool {
	return ti.rootedAt(e, vars, true)
}

// rootedAt reports whether e is a name in names, or a field, element,
// pointee, composite, or call rooted at one; bare says whether the name itself counts.
func (ti *typeIndex) rootedAt(e ast.Expr, names map[string]bool, bare bool) bool {
	switch x := e.(type) {
	case *ast.Ident:
		return bare && names[x.Name]
	case *ast.SelectorExpr:
		return ti.rootedAt(x.X, names, true)
	case *ast.StarExpr:
		return ti.rootedAt(x.X, names, true)
	case *ast.IndexExpr:
		return ti.rootedAt(x.X, names, true)
	case *ast.IndexListExpr:
		return ti.rootedAt(x.X, names, true)
	case *ast.SliceExpr:
		return ti.rootedAt(x.X, names, true)
	case *ast.TypeAssertExpr:
		return ti.rootedAt(x.X, names, true)
	case *ast.UnaryExpr:
		if x.Op == token.AND {
			return ti.rootedAt(x.X, names, true)
		}
	case *ast.ParenExpr:
		return ti.rootedAt(x.X, names, bare)
	case *ast.CompositeLit:
		for _, elt := range x.Elts {
			if ti.rootedAt(elt, names, true) {
				return true
			}
		}
	case *ast.KeyValueExpr:
		return ti.rootedAt(x.Key, names, true) || ti.rootedAt(x.Value, names, true)
	case *ast.CallExpr:
		if b := ti.builtinAST(x.Fun); b == "len" || b == "cap" {
			return false
		}
		if ti.rootedAt(x.Fun, names, true) {
			return true
		}
		for _, a := range x.Args {
			if ti.rootedAt(a, names, true) {
				return true
			}
		}
	case *ast.FuncLit:
		return true // may name one
	default:
		unlisted(x, kValue) // only what leads to a name or holds one
	}
	return false
}
