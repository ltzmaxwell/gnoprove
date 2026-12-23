package main

import (
	"go/ast"
	"go/types"
	"path/filepath"
	"slices"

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

// ownWord is true, false or nil when fd sees the program's own declaration of
// it, "" otherwise. Rules and generated text both spell the built-in that way.
func (ti *typeIndex) ownWord(fd *gnolang.FuncDecl) string {
	if ti == nil || !ti.ok || ti.pkg == nil {
		return ""
	}
	own := ""
	word := func(n gnolang.Name) bool { return n == "true" || n == "false" || n == "nil" }
	declares := func(ft gnolang.FuncTypeExpr) {
		for _, f := range slices.Concat(ft.Params, ft.Results) {
			if word(f.Name) {
				own = string(f.Name)
			}
		}
	}
	for _, w := range []string{"true", "false", "nil"} {
		if ti.pkg.Scope().Lookup(w) != nil || ti.fileImports[w] != nil {
			own = w
		}
	}
	if fd.IsMethod && word(fd.Recv.Name) {
		own = string(fd.Recv.Name)
	}
	declares(fd.Type)
	gnolang.Transcribe(&gnolang.BlockStmt{Body: gnolang.Body(fd.Body)}, func(ns []gnolang.Node, ftype gnolang.TransField, index int,
		n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
		if stage != gnolang.TRANS_ENTER {
			return n, gnolang.TRANS_CONTINUE
		}
		switch x := n.(type) {
		case *gnolang.FuncLitExpr:
			declares(x.Type)
		case *gnolang.ValueDecl:
			for i := range x.NameExprs {
				if word(x.NameExprs[i].Name) {
					own = string(x.NameExprs[i].Name)
				}
			}
		case *gnolang.SwitchStmt:
			if word(x.VarName) {
				own = string(x.VarName)
			}
		case *gnolang.NameExpr:
			// a struct literal's key names a field, whatever it is called
			if word(x.Name) && ti.builtin(x) == "" && ftype != gnolang.TRANS_COMPOSITE_KEY {
				own = string(x.Name)
			}
		}
		return n, gnolang.TRANS_CONTINUE
	})
	return own
}

// localNames is every name fd's body uses for a variable of its own, as the
// source and the tree now spell it; true when one of them holds a function.
func (ti *typeIndex) localNames(fd *gnolang.FuncDecl) map[string]bool {
	names := map[string]bool{}
	if ti == nil || !ti.ok || ti.pkg == nil {
		return names
	}
	gnolang.Transcribe(&gnolang.BlockStmt{Body: gnolang.Body(fd.Body)}, func(ns []gnolang.Node, ftype gnolang.TransField, index int,
		n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
		if x, ok := n.(*gnolang.NameExpr); ok && stage == gnolang.TRANS_ENTER {
			if v, ok := ti.objectAt(x.GetSpan()).(*types.Var); ok && !v.IsField() && v.Parent() != ti.pkg.Scope() {
				_, isFunc := v.Type().Underlying().(*types.Signature)
				for _, name := range []string{string(x.Name), v.Name()} {
					names[name] = names[name] || isFunc
				}
			}
		}
		return n, gnolang.TRANS_CONTINUE
	})
	return names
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

// placeVarNames gives the names of each `var` their position, which the parser
// drops: without it no question about such a name has an answer.
func placeVarNames(fn *gnolang.FileNode, ti *typeIndex) {
	if ti == nil {
		return
	}
	specs := map[[2]int][]*ast.Ident{}
	for _, f := range ti.goFiles {
		if filepath.Base(ti.goFset.Position(f.Pos()).Filename) != ti.self {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if vs, ok := n.(*ast.ValueSpec); ok {
				p := ti.goFset.Position(vs.Pos())
				specs[[2]int{p.Line, p.Column}] = vs.Names
			}
			return true
		})
	}
	gnolang.Transcribe(fn, func(ns []gnolang.Node, ftype gnolang.TransField, index int,
		n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
		vd, ok := n.(*gnolang.ValueDecl)
		if !ok || vd.Const || stage != gnolang.TRANS_ENTER {
			return n, gnolang.TRANS_CONTINUE
		}
		at := vd.GetSpan().Pos
		names := specs[[2]int{at.Line, at.Column}]
		for i := range vd.NameExprs {
			if i < len(names) && names[i].Name == string(vd.NameExprs[i].Name) && vd.NameExprs[i].GetSpan().Pos.Line == 0 {
				from, to := ti.goFset.Position(names[i].Pos()), ti.goFset.Position(names[i].End())
				vd.NameExprs[i].SetSpan(gnolang.Span{Pos: gnolang.Pos{Line: from.Line, Column: from.Column}, End: gnolang.Pos{Line: to.Line, Column: to.Column}})
			}
		}
		return n, gnolang.TRANS_CONTINUE
	})
}
