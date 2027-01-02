package main

import (
	"fmt"
	"go/ast"
	"go/types"
	"maps"
	"path/filepath"
	"slices"
)

// plainReceivers refuses a package with a method whose receiver is not written
// T or *T, T a type declared by that name: `(t *(T))`, or T an alias. Some
// checks find a method by that text and others by its type, and must meet.
func plainReceivers(ti *typeIndex) error {
	if ti == nil || ti.goInfo == nil {
		return nil
	}
	refuse := func(where string, fd *ast.FuncDecl) error {
		return fmt.Errorf("%s: unsupported: the receiver of method %s is written %s: only a type by its own name, T or *T, is read there",
			where, fd.Name.Name, types.ExprString(fd.Recv.List[0].Type))
	}
	own := slices.DeleteFunc(slices.Clone(ti.goFiles), func(f *ast.File) bool {
		return ti.pkg != nil && f.Name.Name != ti.pkg.Name() // a loose program in the same folder
	})
	if fd := oddReceiver(own, ti.goInfo.Uses); fd != nil {
		at := ti.goFset.Position(fd.Pos())
		return refuse(fmt.Sprintf("%s:%d", filepath.Join(ti.dir, filepath.Base(at.Filename)), at.Line), fd)
	}
	for _, path := range slices.Sorted(maps.Keys(ti.impAST)) {
		if fd := oddReceiver(ti.impAST[path], ti.impObjects); fd != nil {
			return refuse(path, fd)
		}
	}
	return nil
}

func oddReceiver(files []*ast.File, uses map[*ast.Ident]types.Object) *ast.FuncDecl {
	for _, f := range files {
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Recv == nil || len(fd.Recv.List) == 0 {
				continue
			}
			typ := fd.Recv.List[0].Type
			if p, ok := typ.(*ast.StarExpr); ok {
				typ = p.X
			}
			id, ok := typ.(*ast.Ident)
			if !ok {
				return fd
			}
			if o, ok := uses[id].(*types.TypeName); !ok || o.IsAlias() {
				return fd
			}
		}
	}
	return nil
}
