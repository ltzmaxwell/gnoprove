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
// own package's functions and methods, assigns a package-level variable of
// that package or writes through one.
func (t *translator) frozenWriter(fn *types.Func) bool {
	if t.ti == nil || fn.Pkg() == nil {
		return false
	}
	files := t.ti.impAST[fn.Pkg().Path()]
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
	return bodyWrites(root, vars, funcs, methods, map[*ast.FuncDecl]bool{root: true})
}

// receiverFrozen reports whether a call writes /p/ state through its receiver:
// a method with a pointer receiver, called on a /p/ package variable or on a
// local that holds one, whose body writes through the receiver. The /p/
// package's own objects are its frozen state; a local copy is not.
func (t *translator) receiverFrozen(call *gnolang.CallExpr, fn *types.Func) bool {
	sig, _ := fn.Type().(*types.Signature)
	if sig == nil || sig.Recv() == nil || !isPointer(sig.Recv().Type()) {
		return false
	}
	return t.receiverFromPState(call) && t.methodWritesRecv(fn)
}

// receiverFromPState: the receiver is a /p/ package variable, or a local
// holding one (typeIndex.stateAt records those), including method expressions
// (*p.T).M(p.Global) and field/index/deref chains rooted at /p/ state.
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
	}
	return false
}

// methodWritesRecv: the method's body (directly, via local aliases, inside a
// closure, or through helper functions/methods of the same package) assigns a
// field, an element, or the pointee of its receiver.
func (t *translator) methodWritesRecv(fn *types.Func) bool {
	files := t.ti.impAST[fn.Pkg().Path()]
	funcs, methods := astFuncs(files)
	root := findFunc(fn, funcs, methods)
	if root == nil || root.Body == nil || root.Recv == nil {
		return false
	}
	return funcWritesParam(root, -1, funcs, methods, map[string]bool{})
}

func funcWritesParam(fd *ast.FuncDecl, paramIdx int, funcs map[string]*ast.FuncDecl, methods map[string][]*ast.FuncDecl, seen map[string]bool) bool {
	if fd == nil || fd.Body == nil {
		return false
	}
	key := fmt.Sprintf("%s.%s|%d", astRecvName(fd.Recv), fd.Name.Name, paramIdx)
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
	return blockWritesThrough(fd.Body, nil, aliases, funcs, methods, seen)
}

// collectFrozenAliases computes local variables assigned from roots (directly
// or through field/index/deref/address-of/slice/type-assert), including across
// closure bodies.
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
				for i, r := range x.Rhs {
					if !rootedAt(r, aliases, true) {
						continue
					}
					if i < len(x.Lhs) {
						if id, ok := x.Lhs[i].(*ast.Ident); ok && id.Name != "_" && !aliases[id.Name] {
							aliases[id.Name] = true
							changed = true
						}
					} else if len(x.Rhs) == 1 && len(x.Lhs) > 0 {
						if id, ok := x.Lhs[0].(*ast.Ident); ok && id.Name != "_" && !aliases[id.Name] {
							aliases[id.Name] = true
							changed = true
						}
					}
				}
			case *ast.ValueSpec:
				for i, r := range x.Values {
					if i < len(x.Names) && rootedAt(r, aliases, true) {
						id := x.Names[i]
						if id.Name != "_" && !aliases[id.Name] {
							aliases[id.Name] = true
							changed = true
						}
					}
				}
			case *ast.RangeStmt:
				if rootedAt(x.X, aliases, true) {
					if id, ok := x.Value.(*ast.Ident); ok && id.Name != "_" && !aliases[id.Name] {
						aliases[id.Name] = true
						changed = true
					}
				}
			}
			return true
		})
	}
	return aliases
}

// blockWritesThrough reports whether body writes directly to any name in
// directVars (bare or through field/index/deref) or writes through any name in
// aliases (field/index/deref, builtins delete/copy/append, or via calls to
// same-package helpers and methods), descending into closures.
func blockWritesThrough(body *ast.BlockStmt, directVars, aliases map[string]bool, funcs map[string]*ast.FuncDecl, methods map[string][]*ast.FuncDecl, seen map[string]bool) bool {
	if body == nil {
		return false
	}
	writesExpr := func(e ast.Expr) bool {
		if len(directVars) > 0 && rootedAt(e, directVars, true) {
			return true
		}
		return rootedAt(e, aliases, false)
	}
	reaches := func(e ast.Expr) bool {
		return (len(directVars) > 0 && rootedAt(e, directVars, true)) || rootedAt(e, aliases, true)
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
			if len(dv) > 0 || len(al) > 0 {
				if blockWritesThrough(x.Body, dv, al, funcs, methods, seen) {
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
			if id, ok := x.Fun.(*ast.Ident); ok {
				switch id.Name {
				case "len", "cap":
					return true
				case "delete", "copy":
					if len(x.Args) > 0 && reaches(x.Args[0]) {
						found = true
						return false
					}
					return true
				case "append":
					for _, a := range x.Args {
						if reaches(a) {
							found = true
							return false
						}
					}
					return true
				}
				if callee := funcs[id.Name]; callee != nil {
					for i, a := range x.Args {
						if reaches(a) && funcWritesParam(callee, i, funcs, methods, seen) {
							found = true
							return false
						}
					}
				}
			} else if sel, ok := x.Fun.(*ast.SelectorExpr); ok {
				ms := methods[sel.Sel.Name]
				if reaches(sel.X) {
					for _, m := range ms {
						if funcWritesParam(m, -1, funcs, methods, seen) {
							found = true
							return false
						}
					}
				}
				for i, a := range x.Args {
					if !reaches(a) {
						continue
					}
					for _, m := range ms {
						if funcWritesParam(m, i, funcs, methods, seen) {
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

// bodyWrites walks fd's body (including closures, local aliases of package
// variables, and calls into the package's own functions and methods).
func bodyWrites(fd *ast.FuncDecl, vars map[string]bool, funcs map[string]*ast.FuncDecl, methods map[string][]*ast.FuncDecl, seen map[*ast.FuncDecl]bool) bool {
	if fd == nil || fd.Body == nil {
		return false
	}
	sh := fieldListNames(fd.Recv, fd.Type.Params, fd.Type.Results)
	activeVars := subtractMap(vars, sh)
	aliases := collectFrozenAliases(fd.Body, activeVars)
	if blockWritesThrough(fd.Body, activeVars, aliases, funcs, methods, map[string]bool{}) {
		return true
	}
	found := false
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		if found || n == nil {
			return false
		}
		if x, ok := n.(*ast.CallExpr); ok {
			for _, callee := range calleeDecls(x, funcs, methods) {
				if callee != nil && !seen[callee] {
					seen[callee] = true
					if callee.Body != nil && bodyWrites(callee, vars, funcs, methods, seen) {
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

// writesPkgVar: the expression names a package variable or reaches a write
// through one (a field, an element, or the pointer it holds).
func writesPkgVar(e ast.Expr, vars map[string]bool) bool {
	return rootedAt(e, vars, true)
}

// rootedAt reports whether e is a name in names, or a field, element, or
// pointee of one; bare says whether the name itself counts.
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
