package main

import (
	"cmp"
	"fmt"
	"go/ast"
	"go/types"
	"path/filepath"
	"strings"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
)

// otherType is the first name, or value a switch is on, to which the VM that
// has just loaded c as home gives another type than go/types, "" when none.
// otherOnVM refuses the ways this is known to happen; here the VM itself says.
func (c *packageCheck) otherType(gs gnolang.Store, home string) (first string) {
	pn := gs.GetPackageNode(home)
	if pn == nil || pn.FileSet == nil {
		return "no record of the package"
	}
	if isFileTest(c.given[0].Name) {
		return "a file test, whose names go/types is not asked about"
	}
	at := func(file string, p gnolang.Pos) string { return fmt.Sprintf("%s:%d:%d", file, p.Line, p.Column) }
	here := func(n ast.Node) string {
		p, in := c.gofset.Position(n.Pos()), c.gofset.PositionFor(n.Pos(), false) // a //line changes the line, not the file
		return at(filepath.Base(in.Filename), gnolang.Pos{Line: p.Line, Column: p.Column})
	}
	names, tags := map[string]types.Object{}, map[string]types.Type{}
	for id, o := range c.info.Defs {
		if o != nil {
			names[here(id)+" "+id.Name] = o
		}
	}
	for _, f := range c.gofs {
		ast.Inspect(f, func(n ast.Node) bool {
			switch s := n.(type) {
			case *ast.ValueSpec: // the VM gives all its names the place of the first
				for _, id := range s.Names {
					names[here(s)+" "+id.Name] = c.info.Defs[id]
				}
			case *ast.SwitchStmt:
				if s.Tag != nil && !allConstant(s, c.info) {
					tags[here(s)] = c.info.TypeOf(s.Tag)
				}
			default:
				unlisted(s, 0) // its names have a place of their own
			}
			return true
		})
	}
	note := func(file string, p gnolang.Pos, what any, vm gnolang.Type, t types.Type) {
		if first == "" && vm != nil && t != nil && !sameBasic(vm, t) {
			first = fmt.Sprintf("%s:%d: %v is %s to the VM, %s in Go", file, p.Line, what, vm, types.Default(t))
		}
	}
	for _, f := range pn.FileSet.Files {
		file := strings.TrimPrefix(string(f.FileName), "./")
		c.otherThings(gs, f, file, names, at, here, func(line int, name string) {
			first = cmp.Or(first, fmt.Sprintf("%s:%d: %s is another variable to the VM than in Go", file, line, name))
		})
		gnolang.Transcribe(f, func(_ []gnolang.Node, _ gnolang.TransField, _ int, n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
			b, ok := n.(gnolang.BlockNode)
			if !ok || stage != gnolang.TRANS_ENTER {
				return n, gnolang.TRANS_CONTINUE
			}
			for i, src := range b.GetStaticBlock().NameSources {
				if src.NameExpr == nil || i >= len(b.GetStaticBlock().Types) || src.NameExpr.GetPos().Line == 0 {
					continue // a parameter or a result, whose type is written
				}
				p := src.NameExpr.GetPos()
				name, _, _ := strings.Cut(string(src.NameExpr.Name), ".") // a loop's x is x.loopvar
				switch o := names[at(file, p)+" "+name].(type) {
				case *types.Var:
					note(file, p, name, b.GetStaticBlock().Types[i], o.Type())
				case nil:
					first = cmp.Or(first, fmt.Sprintf("%s:%d: no declaration of %s in Go", file, p.Line, name))
				}
			}
			if s, ok := n.(*gnolang.SwitchStmt); ok && s.X != nil {
				if _, call := s.X.(*gnolang.CallExpr); !call { // its type is declared
					vm, _ := s.X.GetAttribute(gnolang.ATTR_TYPEOF_VALUE).(gnolang.Type)
					note(file, s.GetPos(), s.X, vm, tags[at(file, s.GetPos())])
				}
			}
			return n, gnolang.TRANS_CONTINUE
		})
	}
	return first
}

func allConstant(s *ast.SwitchStmt, info *types.Info) bool {
	for _, c := range s.Body.List {
		for _, v := range c.(*ast.CaseClause).List {
			if info.Types[v].Value == nil {
				return false
			}
		}
	}
	return true
}

// sameBasic: vm is t, or t is no basic type and vm has a type.
func sameBasic(vm gnolang.Type, t types.Type) bool {
	p, ok := vm.(gnolang.PrimitiveType)
	b, basic := types.Unalias(types.Default(t)).(*types.Basic)
	if !ok || !basic {
		return !ok && !basic
	}
	return b.Info()&types.IsUntyped == 0 && p.String() == types.Typ[b.Kind()].Name()
}
