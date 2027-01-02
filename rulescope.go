package main

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"path/filepath"
	"strings"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
)

// rulePlace is where a rule in a body reads its variables. The translation may
// keep one name for two variables x of a function whose blocks lie apart, so an
// x that is gone, or that is not there yet, would be read as the other.
type rulePlace struct {
	scope *types.Scope
	at    token.Pos
	empty map[types.Object]bool // what a range sets only after the rule is checked
}

// above is the place of a rule above s: for a loop, where its header's own
// variables are seen. nil when the source is not at hand.
func (t *translator) above(s gnolang.Stmt) *rulePlace {
	p := s.GetSpan().Pos
	r := t.placeAt(p.Line, p.Column)
	if r == nil || !isLoop(s) {
		return r
	}
	var body *ast.BlockStmt
	var rng *ast.RangeStmt
	for _, f := range t.ti.goFiles {
		if r.at < f.Pos() || f.End() <= r.at {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if n == nil || n.Pos() > r.at || n.End() <= r.at {
				return false
			}
			if l, ok := n.(*ast.LabeledStmt); ok && l.Pos() == r.at {
				n = l.Stmt
			} else if n.Pos() != r.at {
				return true
			}
			switch l := n.(type) {
			case *ast.ForStmt:
				body = l.Body
			case *ast.RangeStmt:
				body, rng = l.Body, l
			default:
				unlisted(l, kLoops) // no loop: body stays nil
			}
			return body == nil
		})
	}
	if body == nil {
		return &rulePlace{}
	}
	r.at = body.Pos()
	r.scope = t.ti.pkg.Scope().Innermost(r.at)
	if x, ok := s.(*gnolang.RangeStmt); ok && rng != nil && rng.Tok == token.DEFINE {
		r.empty = map[types.Object]bool{}
		for _, id := range idents(rng.Value) {
			r.empty[t.ti.goInfo.Defs[id]] = true
		}
		for _, id := range idents(rng.Key) {
			if isMapType(t.ti.at(x.X.GetSpan())) || !t.keyCounts(x) {
				r.empty[t.ti.goInfo.Defs[id]] = true
			}
		}
	}
	return r
}

// placeAt is the place of a rule above what stands at line and col.
func (t *translator) placeAt(line, col int) *rulePlace {
	if t.ti == nil || t.ti.goFset == nil || t.ti.goInfo == nil || t.ti.pkg == nil {
		return nil
	}
	for _, f := range t.ti.goFiles {
		tf := t.ti.goFset.File(f.Pos())
		if tf != nil && filepath.Base(tf.Name()) == filepath.Base(t.ti.self) && 0 < line && line <= tf.LineCount() {
			at := tf.LineStart(line) + token.Pos(max(col, 1)-1)
			return &rulePlace{scope: t.ti.pkg.Scope().Innermost(at), at: at}
		}
	}
	return nil
}

// placeEnd is the place of a rule below the last of stmts, above line.
func (t *translator) placeEnd(stmts []gnolang.Stmt, line int) *rulePlace {
	r := t.placeAt(line, 1)
	if r == nil || len(stmts) == 0 {
		return r
	}
	p := stmts[len(stmts)-1].GetSpan().Pos
	last := t.placeAt(p.Line, p.Column)
	for last.scope.Pos() == last.at { // the statement's own
		last.scope = last.scope.Parent()
	}
	r.scope = last.scope
	return r
}

// keyCounts: the key of x, a range, is its counter, which a rule may name.
func (t *translator) keyCounts(x *gnolang.RangeStmt) bool {
	n, ok := x.Key.(*gnolang.NameExpr)
	return ok && !rangeBodyWritesName(x.Body, string(n.Name)) && t.boxed[string(n.Name)] == "" && t.ti.stands[string(n.Name)] == ""
}

// unseen is why name, in a rule of the body being read, is no variable the
// rule can read where it stands, "" when it is none of the body's or can be.
func (t *translator) unseen(name string) string {
	r := t.rulePlace
	if r == nil {
		return ""
	}
	if r.scope == nil {
		return "where this rule stands is not known"
	}
	top := t.ti.pkg.Scope()
	if _, o := r.scope.LookupParent(name, r.at); o != nil {
		if r.empty[o] {
			return fmt.Sprintf("%s has no value yet where this rule is checked, before each round", name)
		}
		if p := o.Parent(); p != top && p != types.Universe && p != nil && p.Parent() != top {
			return ""
		}
	}
	if t.ti.localNamed(name, r.at) {
		return fmt.Sprintf("%s is a variable of another block, which is not there where this rule stands", name)
	}
	return ""
}

// localNamed: the function around at declares a variable name somewhere in it.
func (ti *typeIndex) localNamed(name string, at token.Pos) bool {
	var fd *ast.FuncDecl
	for _, f := range ti.goFiles {
		for _, d := range f.Decls {
			if d, ok := d.(*ast.FuncDecl); ok && d.Pos() <= at && at < d.End() {
				fd = d
			}
		}
	}
	found := false
	if fd != nil {
		ast.Inspect(fd, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && id.Name == name {
				o, defines := ti.goInfo.Defs[id]
				v, _ := o.(*types.Var)
				found = found || defines && (o == nil || v != nil && !v.IsField()) // nil: a type switch's
			}
			return !found
		})
	}
	return found
}

// rulesIn is where the lines of body that start with @ stand.
func (ti *typeIndex) rulesIn(body *ast.BlockStmt) (at []token.Pos) {
	for _, f := range ti.goFiles {
		for _, g := range f.Comments {
			for _, c := range g.List {
				text := strings.TrimSpace(strings.TrimLeft(c.Text, "/*"))
				if body.Pos() < c.Pos() && c.Pos() < body.End() && strings.HasPrefix(text, "@") {
					at = append(at, c.Pos())
				}
			}
		}
	}
	return at
}
