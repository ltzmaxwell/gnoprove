package main

// The frozen state of a /p/ package (gnoprove-realms.md §3.3, §6 row 3):
// after its init a /p/ package's variables are immutable, and the VM panics
// on a write. Library code is not proved here, so a call into a /p/ package
// whose body writes one of its own package variables -- directly, or through
// a callee of its own package -- is refused at the call site. A function that
// only reads its package state stays callable, and a spec-module contract for
// the callee takes precedence: a contracted method is never scanned.

import (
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
	return bodyWrites(root.Body, vars, funcs, methods, map[*ast.FuncDecl]bool{root: true})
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
// holding one (typeIndex.stateAt records those).
func (t *translator) receiverFromPState(call *gnolang.CallExpr) bool {
	sel, ok := call.Func.(*gnolang.SelectorExpr)
	if !ok {
		return false
	}
	switch x := sel.X.(type) {
	case *gnolang.NameExpr:
		return t.ti.stateAt[[2]int{x.GetSpan().Pos.Line, x.GetSpan().Pos.Column}]
	case *gnolang.SelectorExpr:
		return t.ti.pPkgAt[[2]int{x.GetSpan().Pos.Line, x.GetSpan().Pos.Column}] &&
			isPointer(t.ti.at(x.GetSpan()))
	}
	return false
}

// methodWritesRecv: the method's own body assigns a field, an element, or the
// pointee of its receiver.
func (t *translator) methodWritesRecv(fn *types.Func) bool {
	files := t.ti.impAST[fn.Pkg().Path()]
	funcs, methods := astFuncs(files)
	root := findFunc(fn, funcs, methods)
	if root == nil || root.Body == nil || root.Recv == nil {
		return false
	}
	recv := map[string]bool{}
	for _, f := range root.Recv.List {
		for _, n := range f.Names {
			recv[n.Name] = true
		}
	}
	found := false
	ast.Inspect(root.Body, func(n ast.Node) bool {
		if found {
			return false
		}
		switch x := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.AssignStmt:
			for _, l := range x.Lhs {
				if rootedAt(l, recv, false) {
					found = true
					return false
				}
			}
		case *ast.IncDecStmt:
			if rootedAt(x.X, recv, false) {
				found = true
				return false
			}
		case *ast.RangeStmt:
			if x.Tok == token.ASSIGN {
				for _, e := range []ast.Expr{x.Key, x.Value} {
					if e != nil && rootedAt(e, recv, false) {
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

// bodyWrites walks one body without entering function literals (they write
// only if someone calls them, which is another site), and follows calls into
// the package's own functions and methods.
func bodyWrites(body *ast.BlockStmt, vars map[string]bool, funcs map[string]*ast.FuncDecl, methods map[string][]*ast.FuncDecl, seen map[*ast.FuncDecl]bool) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		if found {
			return false
		}
		switch x := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.AssignStmt:
			for _, l := range x.Lhs {
				if writesPkgVar(l, vars) {
					found = true
					return false
				}
			}
		case *ast.IncDecStmt:
			if writesPkgVar(x.X, vars) {
				found = true
				return false
			}
		case *ast.RangeStmt:
			if x.Tok == token.ASSIGN {
				for _, e := range []ast.Expr{x.Key, x.Value} {
					if e != nil && writesPkgVar(e, vars) {
						found = true
						return false
					}
				}
			}
		case *ast.CallExpr:
			if fd := calleeDecl(x, funcs, methods); fd != nil && !seen[fd] {
				seen[fd] = true
				if fd.Body != nil && bodyWrites(fd.Body, vars, funcs, methods, seen) {
					found = true
					return false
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
	case *ast.ParenExpr:
		return rootedAt(x.X, names, bare)
	}
	return false
}

// calleeDecl is the package-local function or method a call reaches.
func calleeDecl(call *ast.CallExpr, funcs map[string]*ast.FuncDecl, methods map[string][]*ast.FuncDecl) *ast.FuncDecl {
	switch fn := call.Fun.(type) {
	case *ast.Ident:
		return funcs[fn.Name]
	case *ast.SelectorExpr:
		if ms := methods[fn.Sel.Name]; len(ms) == 1 {
			return ms[0]
		}
	}
	return nil
}
