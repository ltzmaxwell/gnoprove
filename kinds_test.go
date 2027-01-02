package main

import (
	"fmt"
	"go/ast"
	"go/build"
	"go/parser"
	"go/token"
	"os"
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

// kindSwitches gives f every switch of src over two or more kinds of code.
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
				k := syntaxKind(e)
				if slices.ContainsFunc([]string{"Expr", "Stmt", "Ident", "Lit"}, func(end string) bool { return strings.HasSuffix(k, end) }) {
					kinds++
				}
			}
		}
		if kinds > 1 {
			f(s, last)
		}
		return true
	})
}

// openSwitches counts the switches over kinds of code that say nothing about a
// kind they do not list, and lists each call of unlisted that gives no reason.
func openSwitches(t *testing.T, name string, src any) (open int, bare []string) {
	fs := token.NewFileSet()
	af, err := parser.ParseFile(fs, name, src, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	said := map[int]bool{}
	for _, g := range af.Comments {
		for _, c := range g.List {
			said[fs.Position(c.Pos()).Line] = true
		}
	}
	kindSwitches(af, func(s *ast.TypeSwitchStmt, last *ast.CaseClause) {
		if last == nil {
			open++
		}
	})
	ast.Inspect(af, func(n ast.Node) bool {
		c, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		if id, ok := c.Fun.(*ast.Ident); ok && id.Name == "unlisted" && len(c.Args) == 2 {
			if at := fs.Position(c.Pos()); !said[at.Line] {
				bare = append(bare, fmt.Sprintf("%s:%d", name, at.Line))
			}
		}
		return true
	})
	return open, bare
}

// TestEveryKindHasAnAnswer: a check that is silent about a kind of code it does
// not list is a hole. oracle/OPENKINDS holds how many each file still has, and
// a count may only go down.
func TestEveryKindHasAnAnswer(t *testing.T) {
	if n, bare := openSwitches(t, "x.go", `package p
func f(n ast.Node) { switch n.(type) { case *ast.Ident, *ast.BasicLit: } }
func g(n ast.Node) { switch n.(type) { case *ast.Ident, *ast.BasicLit: default: unlisted(n, kValue) } }
func h(n ast.Node) { switch n.(type) { case *ast.Ident: case *types.Map: } }`); n != 1 || len(bare) != 1 {
		t.Fatalf("the count itself is off: %d open, %v without a reason", n, bare)
	}
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		n, bare := openSwitches(t, f, nil)
		if n > 0 {
			got = append(got, fmt.Sprintf("%s %d", f, n))
		}
		for _, b := range bare {
			t.Errorf("%s: unlisted without a word on why the kinds left out are safe", b)
		}
	}
	const list = "oracle/OPENKINDS"
	head := "# Switches over kinds of code with no last answer, in each file of gnoprove:\n" +
		"# a kind they do not list passes in silence. End each with unlisted (kinds.go).\n" +
		"# After closing one: go test -run TestEveryKindHasAnAnswer . -update\n"
	if *update {
		if err := os.WriteFile(list, []byte(head+strings.Join(got, "\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	b, err := os.ReadFile(list)
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Split(strings.TrimSpace(strings.TrimPrefix(string(b), head)), "\n")
	for _, g := range got {
		if !slices.Contains(want, g) {
			t.Errorf("%s switches without a last answer, which %s does not say: end each with unlisted", g, list)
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

// TestUnlistedStopsTheRun: a kind left out that does what the check cares about
// ends the translation with a refusal that names its line, never a crash.
func TestUnlistedStopsTheRun(t *testing.T) {
	stopped := func(n any, cares does) (u any) {
		defer func() { u = recover() }()
		unlisted(n, cares) // the test itself
		return nil
	}
	for _, c := range []struct {
		n     any
		cares does
		stops bool
	}{
		{nil, kAny, false}, {&ast.BasicLit{}, kAny, false}, {&ast.Ident{}, kLeads, true}, {&ast.Ident{}, kWrites, false},
		{&gnolang.CompositeLitExpr{}, kValue, true}, {&gnolang.SendStmt{}, 0, true}, {&ast.IndexListExpr{}, 0, true},
	} {
		if got := stopped(c.n, c.cares) != nil; got != c.stops {
			t.Errorf("unlisted(%T, %b) stops: %v, want %v", c.n, c.cares, got, c.stops)
		}
	}
}
