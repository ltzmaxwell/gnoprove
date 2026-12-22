package main

import (
	"go/ast"
	"go/types"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
)

// The one answer to "is this name the built-in?". A program may declare its
// own len, append, nil or cross, so the spelling alone never decides: ask here.
// namescan_test.go fails on a new comparison of a name's text elsewhere.

// builtinObject is the predeclared name obj stands for, "" for any other
// object. cross, revive and istypednil are Gno's, declared by builtinsFile.
func builtinObject(obj types.Object) string {
	if obj == nil {
		return ""
	}
	if obj.Parent() == types.Universe {
		return obj.Name()
	}
	if fn, ok := obj.(*types.Func); ok && fn.Pkg() != nil && shimFuncs[fn.Name()] && fn.Parent() == fn.Pkg().Scope() {
		return fn.Name()
	}
	return ""
}

// builtin names the predeclared object e refers to, "" when e is no name, was
// given another meaning, or could not be resolved. A node the translator or
// go2gno made up carries no span and always means the built-in.
func (ti *typeIndex) builtin(e gnolang.Expr) string {
	n, ok := e.(*gnolang.NameExpr)
	if !ok {
		return ""
	}
	if n.GetSpan().Pos.Line == 0 {
		return string(n.Name)
	}
	if ti == nil || !ti.ok {
		return ""
	}
	return builtinObject(ti.objectAt(n.GetSpan()))
}

// unresolved: the program wrote e, and the type-checked package has no record
// of what it refers to. No name in a _test.gno or _filetest.gno file has one:
// GoParseMemPackage keeps those files apart from the package.
func (ti *typeIndex) unresolved(e *gnolang.NameExpr) bool {
	return e.GetSpan().Pos.Line != 0 && ti != nil && ti.ok && ti.objectAt(e.GetSpan()) == nil
}

// ownFunc is the function of this package e names, nil when e is a local or a
// variable that took the function's name.
func (ti *typeIndex) ownFunc(e gnolang.Expr) *types.Func {
	n, ok := e.(*gnolang.NameExpr)
	if !ok || ti == nil || !ti.ok {
		return nil
	}
	fn, _ := ti.objectAt(n.GetSpan()).(*types.Func)
	if fn == nil || fn.Pkg() != ti.pkg {
		return nil
	}
	return fn
}

// objectOf is what the go/ast identifier id refers to, in this package or in
// one it imports; nil when unknown.
func (ti *typeIndex) objectOf(id *ast.Ident) types.Object {
	if ti == nil || id == nil {
		return nil
	}
	if ti.goInfo != nil {
		if obj := ti.goInfo.ObjectOf(id); obj != nil {
			return obj
		}
	}
	return ti.impObjects[id]
}

// ownDecl is the declaration in funcs that id calls, nil when a local or a
// variable took the function's name. An unresolved name keeps the match by
// text, so a scan still reads the body it may run.
func (ti *typeIndex) ownDecl(id *ast.Ident, funcs map[string]*ast.FuncDecl) *ast.FuncDecl {
	if obj := ti.objectOf(id); obj != nil {
		if _, ok := obj.(*types.Func); !ok {
			return nil
		}
	}
	return funcs[id.Name]
}

// builtinAST is builtin over go/ast. An unresolved name is not a built-in, so
// a scan treats it as an unknown function.
func (ti *typeIndex) builtinAST(e ast.Expr) string {
	id, ok := ast.Unparen(e).(*ast.Ident)
	if !ok {
		return ""
	}
	return builtinObject(ti.objectOf(id))
}
