package main

import (
	"fmt"
	"go/ast"
	"go/build"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
)

// syntaxKind is the "ast.Ident" of a case `*ast.Ident`, "" for another type.
func syntaxKind(e ast.Expr) string {
	st, ok := e.(*ast.StarExpr)
	if !ok {
		return ""
	}
	s, ok := st.X.(*ast.SelectorExpr)
	if !ok {
		return ""
	}
	if p, ok := s.X.(*ast.Ident); !ok || p.Name != "ast" && p.Name != "gnolang" {
		return ""
	}
	return s.X.(*ast.Ident).Name + "." + s.Sel.Name
}

// kindSwitches gives f every switch of src that names a kind of code.
func kindSwitches(src *ast.File, f func(s *ast.TypeSwitchStmt, last *ast.CaseClause)) {
	ast.Inspect(src, func(n ast.Node) bool {
		s, ok := n.(*ast.TypeSwitchStmt)
		if !ok {
			return true
		}
		kinds, last := 0, (*ast.CaseClause)(nil)
		for _, c := range s.Body.List {
			c := c.(*ast.CaseClause)
			if c.List == nil {
				last = c
			}
			for _, e := range c.List {
				if syntaxKind(e) != "" {
					kinds++
				}
			}
		}
		if kinds > 0 {
			f(s, last)
		}
		return true
	})
}

// openSwitches is where src switches over kinds of code and says nothing about a
// kind it does not list, and where it calls unlisted without a reason.
func openSwitches(t *testing.T, name string, src any) (open, bare []string) {
	fs := token.NewFileSet()
	af, err := parser.ParseFile(fs, name, src, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	at := func(n ast.Node) string { return fmt.Sprintf("%s:%d", name, fs.Position(n.Pos()).Line) }
	said := map[string]bool{}
	for _, g := range af.Comments {
		for _, c := range g.List {
			said[at(c)] = true
		}
	}
	kindSwitches(af, func(s *ast.TypeSwitchStmt, last *ast.CaseClause) {
		if last == nil {
			open = append(open, at(s))
		}
	})
	ast.Inspect(af, func(n ast.Node) bool {
		if c, ok := n.(*ast.CallExpr); ok {
			if id, ok := c.Fun.(*ast.Ident); ok && id.Name == "unlisted" && len(c.Args) == 2 && !said[at(c)] {
				bare = append(bare, at(c))
			}
		}
		return true
	})
	return open, bare
}

// TestEveryKindHasAnAnswer: a check that is silent about a kind of code it does
// not list is a hole, so every switch over kinds of code has a last answer.
func TestEveryKindHasAnAnswer(t *testing.T) {
	if open, bare := openSwitches(t, "x.go", `package p
func f(n ast.Node) { switch n.(type) { case *ast.Ident, *ast.BasicLit: } }
func g(n ast.Node) { switch n.(type) { case *ast.Ident, *ast.BasicLit: default: unlisted(n, kValue) } }
func h(n any) { switch n.(type) { case *ast.GenDecl: } }
func i(n any) { switch n.(type) { case *types.Map: } }`); !slices.Equal(open, []string{"x.go:2", "x.go:4"}) || !slices.Equal(bare, []string{"x.go:3"}) {
		t.Fatalf("the test itself is off: open %v, without a reason %v", open, bare)
	}
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		open, bare := openSwitches(t, f, nil)
		for _, at := range open {
			t.Errorf("%s: a switch over kinds of code without a last answer: end it with unlisted (kinds.go)", at)
		}
		for _, at := range bare {
			t.Errorf("%s: unlisted without a word on why the kinds left out are safe", at)
		}
	}
}

// neverSeen are the kinds the parser refuses before any check, or never makes.
var neverSeen = []string{
	"ast.BadDecl", "ast.BadExpr", "ast.BadStmt", "ast.ChanType", "ast.CommClause", "ast.Directive", "ast.GoStmt",
	"ast.IndexListExpr", "ast.Package", "ast.SelectStmt", "ast.SendStmt",
	"gnolang.ChanTypeExpr", "gnolang.GoStmt", "gnolang.PackageNode", "gnolang.SelectCaseStmt",
	"gnolang.SelectStmt", "gnolang.SendStmt", "gnolang.bodyStmt", "gnolang.constTypeExpr",
}

// TestKindsAreAllThere: doing knows every kind go/ast and gnolang have, or the
// kind is in neverSeen; a new one of either fails here.
func TestKindsAreAllThere(t *testing.T) {
	fs := token.NewFileSet()
	listed := map[string]bool{}
	af, err := parser.ParseFile(fs, "kinds.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	ast.Inspect(af, func(n ast.Node) bool {
		if c, ok := n.(*ast.CaseClause); ok {
			for _, e := range c.List {
				listed[syntaxKind(e)] = true
			}
		}
		return true
	})
	for pkg, method := range map[string]string{"go/ast": "End", "github.com/gnolang/gno/gnovm/pkg/gnolang": "assertNode"} {
		p, err := build.Import(pkg, ".", build.FindOnly)
		if err != nil {
			t.Fatal(err)
		}
		pkgs, err := parser.ParseDir(fs, p.Dir, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		short, n := filepath.Base(pkg), 0
		for _, f := range pkgs[short].Files {
			for _, d := range f.Decls {
				fd, ok := d.(*ast.FuncDecl)
				if !ok || fd.Recv == nil || fd.Name.Name != method {
					continue
				}
				st, ok := fd.Recv.List[0].Type.(*ast.StarExpr)
				if !ok {
					continue
				}
				n++
				k := short + "." + st.X.(*ast.Ident).Name
				if listed[k] == slices.Contains(neverSeen, k) {
					t.Errorf("%s: say in doing what it can do, or put it in neverSeen", k)
				}
			}
		}
		if n < 40 {
			t.Errorf("%s: only %d kinds found", pkg, n)
		}
	}
}

// stopsTheRun: f ends at an unlisted that has no answer.
func stopsTheRun(f func()) (stops bool) {
	defer func() { _, stops = recover().(unlistedKind) }()
	f()
	return false
}

// TestUnlistedStopsTheRun: a kind left out that does what the check cares about
// ends the translation with a refusal that names its line, never a crash.
func TestUnlistedStopsTheRun(t *testing.T) {
	for _, c := range []struct {
		n     any
		cares does
		stops bool
	}{
		{nil, kAny, false}, {&ast.BasicLit{}, kAny, false}, {&ast.Ident{}, kLeads, true}, {&ast.Ident{}, kWrites, false},
		{&gnolang.CompositeLitExpr{}, kValue, true}, {&gnolang.SendStmt{}, 0, true}, {&ast.IndexListExpr{}, 0, true},
	} {
		if got := stopsTheRun(func() { unlisted(c.n, c.cares) }); got != c.stops { // the test itself
			t.Errorf("unlisted(%T, %b) stops: %v, want %v", c.n, c.cares, got, c.stops)
		}
	}
}
