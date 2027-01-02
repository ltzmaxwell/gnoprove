package main

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"maps"
	"slices"
)

// loopNames calls odd with each name of f that the VM and Go take for two
// things. The VM renames what a three-part for declares, and every use of it
// that its first pass (initStaticBlocks1) can tell; it is followed here:
//   - a range with = inside the loop sets the x around the loop;
//   - in `for x := range E` the x of E is not the loop's any more;
//   - in `for x := E` the x of E is a loop's x, also where a nearer x is not.
func loopNames(f *ast.File, info *types.Info, odd func(*ast.Ident)) {
	loops := map[types.Object]bool{}
	ast.Inspect(f, func(n ast.Node) bool {
		if s, ok := n.(*ast.ForStmt); ok {
			for _, id := range defined(s.Init) {
				loops[info.Defs[id]] = true
			}
		}
		return true
	})
	if len(loops) == 0 {
		return
	}
	type frame struct {
		n      ast.Node
		loop   map[string]bool // the names that are a loop's, to the VM
		pushed bool
	}
	stack := []frame{{loop: map[string]bool{}}}
	selected := map[*ast.Ident]bool{}
	same := map[ast.Node]bool{} // what the first pass leaves as it is
	ast.Inspect(f, func(n ast.Node) bool {
		if n == nil { // what its node declares is known from here on
			was := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if !was.pushed && !same[was.n] {
				for _, id := range bornBy(was.n) {
					delete(was.loop, id.Name)
				}
			}
			return true
		}
		now := frame{n: n, loop: stack[len(stack)-1].loop}
		push := func(set bool, ids ...*ast.Ident) {
			now.loop, now.pushed = maps.Clone(now.loop), true
			for _, id := range ids {
				if delete(now.loop, id.Name); set && id.Name != "_" {
					now.loop[id.Name] = true
				}
			}
		}
		fields := func(l *ast.FieldList) (ids []*ast.Ident) {
			if l != nil {
				for _, f := range l.List {
					ids = append(ids, f.Names...)
				}
			}
			return ids
		}
		switch n := n.(type) {
		case *ast.ForStmt:
			push(true, defined(n.Init)...)
			same[n.Init] = true
		case *ast.RangeStmt:
			keys := idents(n.Key, n.Value)
			if n.Tok == token.DEFINE {
				push(false, keys...)
			} else {
				push(false)
				for _, id := range keys {
					same[id] = true
				}
			}
		case *ast.TypeSwitchStmt:
			push(false, defined(n.Assign)...)
		case *ast.FuncDecl:
			push(false, append(fields(n.Recv), append(fields(n.Type.Params), fields(n.Type.Results)...)...)...)
		case *ast.FuncLit:
			push(false, append(fields(n.Type.Params), fields(n.Type.Results)...)...)
		case *ast.BlockStmt, *ast.IfStmt, *ast.SwitchStmt, *ast.CaseClause:
			push(false)
		case *ast.SelectorExpr:
			selected[n.Sel] = true
		case *ast.Ident:
			if o, used := info.Uses[n]; used && !selected[n] {
				if v, ok := o.(*types.Var); ok && v.IsField() {
					break // a key of a struct
				}
				if _, ok := o.(*types.Label); ok {
					break
				}
				if loops[o] != (now.loop[n.Name] && !same[n]) {
					odd(n)
				}
			}
		default:
			unlisted(n, kLoops|kBranches) // has no block of its own
		}
		stack = append(stack, now)
		return true
	})
}

// loopsInLibraries refuses a package that uses library code with such a name.
func loopsInLibraries(ti *typeIndex) (err error) {
	if ti == nil {
		return nil
	}
	info := &types.Info{Uses: map[*ast.Ident]types.Object{}, Defs: map[*ast.Ident]types.Object{}}
	for id, o := range ti.impObjects {
		if o == nil || o.Pos() == id.Pos() {
			info.Defs[id] = o
		} else {
			info.Uses[id] = o
		}
	}
	for _, path := range slices.Sorted(maps.Keys(ti.impAST)) {
		for _, f := range ti.impAST[path] {
			loopNames(f, info, func(id *ast.Ident) {
				if err == nil {
					err = fmt.Errorf("%s: unsupported: a loop around a use of %s declares a %s too, and the VM takes the other one than Go", path, id.Name, id.Name)
				}
			})
		}
	}
	return err
}

func idents(l ...ast.Expr) (ids []*ast.Ident) {
	for _, e := range l {
		if id, ok := ast.Unparen(e).(*ast.Ident); ok {
			ids = append(ids, id)
		}
	}
	return ids
}

// defined are the names on the left of s, a :=.
func defined(s ast.Stmt) []*ast.Ident {
	if a, ok := s.(*ast.AssignStmt); ok && a.Tok == token.DEFINE {
		return idents(a.Lhs...)
	}
	return nil
}

func bornBy(n ast.Node) []*ast.Ident {
	switch n := n.(type) {
	case *ast.AssignStmt:
		return defined(n)
	case *ast.ValueSpec:
		return n.Names
	case *ast.TypeSpec:
		return []*ast.Ident{n.Name}
	default:
		unlisted(n, kBinds) // gives no name
		return nil
	}
}
