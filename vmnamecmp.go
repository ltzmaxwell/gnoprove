package main

import (
	"go/ast"
	"go/types"
	"slices"
	"strings"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
)

// otherThings calls odd with each name of f, a file the VM has loaded, that is
// another variable there than in Go. loopNames refuses the ways this is known to
// happen. declared gives what a name declares at a place.
func (c *packageCheck) otherThings(gs gnolang.Store, f *gnolang.FileNode, file string, declared map[string]types.Object,
	at func(string, gnolang.Pos) string, here func(ast.Node) string, odd func(line int, name string)) {
	used, given := map[string]types.Object{}, map[string]types.Object{}
	for id, o := range c.info.Uses {
		used[here(id)+" "+id.Name] = o
	}
	// A range and its body are one block to the VM: an x := there takes the place
	// of the range's x, which a pointer or a closure made before still has.
	ranged := map[types.Object]bool{}
	oneBlock := func(a, b *types.Var) bool {
		return a != nil && b != nil && ranged[a] && b.Parent() != nil && b.Parent().Parent() == a.Parent()
	}
	for _, g := range c.gofs { // the VM has no place for these
		ast.Inspect(g, func(n ast.Node) bool {
			var l []*ast.FieldList
			switch n := n.(type) {
			case *ast.FuncDecl:
				l = []*ast.FieldList{n.Recv, n.Type.Params, n.Type.Results}
			case *ast.FuncLit:
				l = []*ast.FieldList{n.Type.Params, n.Type.Results}
			case *ast.CaseClause: // a type switch's variable
				if o := c.info.Implicits[n]; o != nil {
					given[here(n)+" "+o.Name()] = o
				}
			case *ast.RangeStmt:
				for _, id := range idents(n.Key, n.Value) {
					ranged[c.info.Defs[id]] = true
				}
			default:
				unlisted(n, 0) // declares at a place
			}
			for _, fl := range l {
				if fl != nil {
					for _, d := range fl.List {
						for _, id := range d.Names {
							given[here(n)+" "+id.Name] = c.info.Defs[id]
						}
					}
				}
			}
			return true
		})
	}
	gnolang.TranscribeB(f, f, func(_ []gnolang.Node, _ []gnolang.BlockNode, last gnolang.BlockNode, _ gnolang.TransField, _ int, n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
		x, ok := n.(*gnolang.NameExpr)
		if !ok || stage != gnolang.TRANS_ENTER || x.Path.Type != gnolang.VPBlock || x.Name == "_" || x.GetPos().Line == 0 {
			return n, gnolang.TRANS_CONTINUE
		}
		name, _, _ := strings.Cut(string(x.Name), ".") // a loop's x is x.loopvar
		place := at(file, x.GetPos()) + " " + name
		there := used[place]
		if there == nil {
			there = declared[place]
		}
		path := x.Path
		b := last.GetStaticBlock().GetBlockNodeForPath(gs, path)
		for f, ok := b.(*gnolang.FuncLitExpr); ok; f, ok = b.(*gnolang.FuncLitExpr) { // out of the function literals it is kept in
			i := slices.IndexFunc(f.HeapCaptures, func(k gnolang.NameExpr) bool { return "~"+k.Name == f.Names[path.Index] })
			if i < 0 {
				break
			}
			path = f.HeapCaptures[i].Path
			b = f.GetParentNode(gs).GetStaticBlock().GetBlockNodeForPath(gs, path)
		}
		_, top := b.(*gnolang.PackageNode)
		if there == nil && top && x.GetPos() == f.GetPos() {
			return n, gnolang.TRANS_CONTINUE // from var a, b = x, y of the package, which the VM splits and keeps no place of
		}
		if top || there != nil && there.Parent() == c.pkg.Scope() {
			if !top || there == nil || there.Parent() != c.pkg.Scope() {
				odd(x.GetPos().Line, name)
			}
			return n, gnolang.TRANS_CONTINUE
		}
		o, _ := there.(*types.Var)
		if o != nil && o.IsField() {
			o = nil
		}
		var vm types.Object
		if src := b.GetStaticBlock().NameSources[path.Index]; src.NameExpr != nil {
			if p := src.NameExpr.GetPos(); p.Line != 0 {
				vm = declared[at(file, p)+" "+name]
			} else {
				vm = given[at(file, b.GetPos())+" "+name]
			}
		}
		if v, _ := vm.(*types.Var); v != o && !oneBlock(v, o) && !oneBlock(o, v) {
			odd(x.GetPos().Line, name)
		}
		return n, gnolang.TRANS_CONTINUE
	})
}
