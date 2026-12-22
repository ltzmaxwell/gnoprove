package main

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const nameTextFile = "oracle/NAMETEXT"

// gnoPredeclared are the built-in names Gno adds to Go's.
var gnoPredeclared = map[string]bool{"cross": true, "revive": true, "istypednil": true, "realm": true, "address": true}

// TestNoNewNameTextComparisons: a program may reuse any name, so the spelling
// alone never says what a name means; names.go answers that. The sites that
// still compare text are listed in oracle/NAMETEXT, and a new one fails here.
func TestNoNewNameTextComparisons(t *testing.T) {
	if testing.Short() {
		t.Skip("type-checks gnoprove itself")
	}
	got := nameTextSites(t)
	if *update {
		writeNameText(t, got)
		return
	}
	want := map[string]string{}
	for _, l := range strings.Split(string(readFile(t, nameTextFile)), "\n") {
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		site, why, _ := strings.Cut(l, "  # ")
		want[site] = why
		if why == "" || why == "TODO" {
			t.Errorf("%s: say why this is sound: %s", nameTextFile, site)
		}
	}
	for _, s := range got {
		if _, ok := want[s]; !ok {
			t.Errorf("new comparison of a name's text: %s\nask names.go what the name means instead", s)
		}
		delete(want, s)
	}
	for s := range want {
		t.Errorf("%s lists a site that is gone: %s (remove the line)", nameTextFile, s)
	}
}

func readFile(t *testing.T, p string) []byte {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// writeNameText rewrites the list, keeping its header and the reasons.
func writeNameText(t *testing.T, sites []string) {
	why, head := map[string]string{}, []string{}
	for _, l := range strings.Split(string(readFile(t, nameTextFile)), "\n") {
		if strings.HasPrefix(l, "#") {
			head = append(head, l)
		} else if s, r, ok := strings.Cut(l, "  # "); ok {
			why[s] = r
		}
	}
	for _, s := range sites {
		r := why[s]
		if r == "" {
			r = "TODO"
		}
		head = append(head, s+"  # "+r)
	}
	if err := os.WriteFile(nameTextFile, []byte(strings.Join(head, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// nameTextSites lists "file func: words" for each comparison of a program
// name's text with a word, in gnoprove's own non-test source. Comparisons of
// one name with another and lookups in maps keyed by a name are not listed.
func nameTextSites(t *testing.T) []string {
	t.Helper()
	var stderr bytes.Buffer
	cmd := exec.Command("go", "list", "-export", "-deps", "-f", "{{.ImportPath}}\t{{.Export}}\t{{if not .Standard}}{{.Dir}}{{end}}\t{{join .GoFiles \",\"}}", ".")
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list: %v\n%s", err, stderr.String())
	}
	export, own := map[string]string{}, ""
	for _, l := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		f := strings.Split(l, "\t")
		export[f[0]], own = f[1], f[3] // the package itself comes last
	}
	fset := token.NewFileSet()
	var files []*ast.File
	for _, n := range strings.Split(own, ",") {
		f, err := parser.ParseFile(fset, n, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, f)
	}
	info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Selections: map[*ast.SelectorExpr]*types.Selection{}}
	conf := types.Config{Importer: importer.ForCompiler(fset, "gc", func(p string) (io.ReadCloser, error) { return os.Open(export[p]) })}
	if _, err := conf.Check("main", fset, files, info); err != nil {
		t.Fatal(err)
	}

	// isName: e is the spelling of a name in the program under proof.
	var isName func(e ast.Expr) bool
	isName = func(e ast.Expr) bool {
		switch x := e.(type) {
		case *ast.ParenExpr:
			return isName(x.X)
		case *ast.CallExpr:
			if len(x.Args) == 1 && info.Types[x.Fun].IsType() {
				return isName(x.Args[0])
			}
			s, ok := x.Fun.(*ast.SelectorExpr)
			if !ok || s.Sel.Name != "Name" || len(x.Args) != 0 {
				return false
			}
			sel := info.Selections[s]
			return sel != nil && sel.Obj().Pkg() != nil && sel.Obj().Pkg().Path() == "go/types"
		case *ast.SelectorExpr:
			if typ := info.TypeOf(x.X); x.Sel.Name == "Name" && typ != nil && strings.HasSuffix(typ.String(), "go/ast.Ident") {
				return true
			}
		}
		typ := info.TypeOf(e)
		return typ != nil && strings.HasSuffix(typ.String(), "gnolang.Name")
	}
	word := func(e ast.Expr) string {
		tv := info.Types[e]
		if tv.Value == nil {
			return ""
		}
		s, _ := strconv.Unquote(tv.Value.ExactString())
		return s
	}
	sites := map[string]bool{}
	for _, f := range files {
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Body == nil {
				continue
			}
			add := func(w string) {
				if types.Universe.Lookup(w) != nil || gnoPredeclared[w] {
					sites[fmt.Sprintf("%s %s: %s", filepath.Base(fset.Position(fd.Pos()).Filename), fd.Name.Name, w)] = true
				}
			}
			ast.Inspect(fd.Body, func(n ast.Node) bool {
				switch x := n.(type) {
				case *ast.BinaryExpr:
					if x.Op == token.EQL || x.Op == token.NEQ {
						if isName(x.X) {
							add(word(x.Y))
						} else if isName(x.Y) {
							add(word(x.X))
						}
					}
				case *ast.SwitchStmt:
					if x.Tag != nil && isName(x.Tag) {
						for _, c := range x.Body.List {
							for _, e := range c.(*ast.CaseClause).List {
								add(word(e))
							}
						}
					}
				}
				return true
			})
		}
	}
	var list []string
	for s := range sites {
		list = append(list, s)
	}
	slices.Sort(list)
	return list
}
