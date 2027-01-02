package main

import (
	"go/ast"
	"go/token"
	"go/types"
	"path/filepath"
)

// onceField is a hidden field no checked code sets after its struct is built:
// whatever a call does, the field stays what it is. Only a realm's own types
// have such, and of them those nobody outside can hold: whoever has a variable
// of the type may overwrite it as a whole.
type onceField struct {
	typ *types.TypeName
	fld *types.Var
}

// hiddenFields lists the hidden fields of a package's structs, gofs being its
// own files. One with a function whose body is not here has none to list, and
// an embedded one with a pointer method may be set through an interface.
func hiddenFields(gofs []*ast.File, info *types.Info) (out []onceField) {
	for _, f := range gofs {
		for _, d := range f.Decls {
			switch d := d.(type) {
			case *ast.FuncDecl:
				if d.Body == nil {
					return nil
				}
			case *ast.GenDecl:
				for _, sp := range d.Specs {
					ts, ok := sp.(*ast.TypeSpec)
					if !ok || ts.Assign.IsValid() {
						continue
					}
					tn, _ := info.Defs[ts.Name].(*types.TypeName)
					if tn == nil {
						continue
					}
					if st, ok := tn.Type().Underlying().(*types.Struct); ok {
						for i := range st.NumFields() {
							if f := st.Field(i); !f.Exported() && !(f.Embedded() && setByMethod(f.Type())) {
								out = append(out, onceField{tn, f})
							}
						}
					}
				}
			default:
				unlisted(d, kAny) // no other declaration there is
			}
		}
	}
	return out
}

// ownFiles leaves out the file of builtins every package is checked with.
func ownFiles(gofs []*ast.File, fset *token.FileSet) (out []*ast.File) {
	for _, f := range gofs {
		if filepath.Base(fset.Position(f.Pos()).Filename) != ".gnobuiltins.gno" {
			out = append(out, f)
		}
	}
	return out
}

// noteSet adds to set each field that gofs assigns or takes the address of, by
// itself, in part, or with the struct it is in: any package may do the last.
func noteSet(gofs []*ast.File, info *types.Info, set map[types.Object]bool) {
	var whole func(typ types.Type)
	whole = func(typ types.Type) { // a value of typ is overwritten
		switch u := typeUnder(typ).(type) {
		case *types.Struct:
			for i := range u.NumFields() {
				set[u.Field(i)] = true
				whole(u.Field(i).Type())
			}
		case *types.Array:
			whole(u.Elem())
		}
	}
	// along notes the fields a selection goes through, embedded ones included.
	along := func(typ types.Type, index []int) {
		for _, i := range index {
			if p, ok := typeUnder(typ).(*types.Pointer); ok {
				typ = p.Elem()
			}
			st, ok := typeUnder(typ).(*types.Struct)
			if !ok {
				return
			}
			set[st.Field(i)], typ = true, st.Field(i).Type()
		}
	}
	mark := func(e ast.Expr) {
		if id, ok := ast.Unparen(e).(*ast.Ident); ok && info.Defs[id] != nil {
			return // a new variable
		}
		whole(info.TypeOf(e))
		for { // up to the pointer it goes through, whose own field stays
			switch x := ast.Unparen(e).(type) {
			case *ast.SelectorExpr:
				sel := info.Selections[x]
				if sel == nil || sel.Kind() != types.FieldVal {
					return
				}
				along(sel.Recv(), sel.Index())
				if isPointerType(info.TypeOf(x.X)) {
					return
				}
				e = x.X
			case *ast.IndexExpr:
				e = x.X
			default:
				return
			}
		}
	}
	for _, f := range gofs {
		ast.Inspect(f, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.AssignStmt:
				for _, l := range x.Lhs {
					mark(l)
				}
			case *ast.IncDecStmt:
				mark(x.X)
			case *ast.RangeStmt:
				for _, l := range []ast.Expr{x.Key, x.Value} {
					if l != nil {
						mark(l)
					}
				}
			case *ast.UnaryExpr:
				if _, lit := ast.Unparen(x.X).(*ast.CompositeLit); x.Op == token.AND && !lit {
					mark(x.X)
				}
			case *ast.SliceExpr:
				mark(x.X) // a slice of an array writes the array
			case *ast.SelectorExpr:
				sel := info.Selections[x]
				if sel == nil || sel.Kind() == types.FieldVal {
					break
				}
				fn, ok := sel.Obj().(*types.Func)
				if ok && fn.Signature().Recv() != nil && isPointerType(fn.Signature().Recv().Type()) {
					along(sel.Recv(), sel.Index()[:len(sel.Index())-1])
					if !isPointerType(info.TypeOf(x.X)) {
						mark(x.X) // the call takes its address
					}
				}
			case *ast.CallExpr:
				if info.Types[x.Fun].IsType() && len(x.Args) == 1 {
					if p, ok := typeUnder(info.TypeOf(x.Args[0])).(*types.Pointer); ok {
						whole(p.Elem()) // written through the other type
					}
				}
				id, _ := ast.Unparen(x.Fun).(*ast.Ident)
				if id == nil || len(x.Args) == 0 {
					break
				}
				// append, copy and clear; len and cap take one argument and give a value.
				if _, ok := info.Uses[id].(*types.Builtin); ok && (len(x.Args) > 1 || info.Types[x].IsVoid()) {
					if s, ok := typeUnder(info.TypeOf(x.Args[0])).(*types.Slice); ok {
						whole(s.Elem())
					}
				}
			default:
				unlisted(x, kWrites) // no other kind writes a field or takes an address
			}
			return true
		})
	}
}
