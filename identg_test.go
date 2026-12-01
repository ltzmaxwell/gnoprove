package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"sort"
	"strings"
	"testing"
)

// TestIdentIsOneToOne: ident must map distinct program names to distinct Viper
// names, so a name that already ends in _g cannot share one with its twin.
func TestIdentIsOneToOne(t *testing.T) {
	names := []string{"hq0", "hq0_g", "hq0_g_g", "hk1", "hk1_g",
		"domain", "domain_g", "x", "x_g", "rlm", "rlm_g", "result"}
	for n := range viperKeywords {
		names = append(names, n, n+"_g")
	}
	for n := range preludeNames {
		names = append(names, n, n+"_g")
	}
	byViper := map[string][]string{}
	seenName := map[string]bool{}
	for _, n := range names {
		if seenName[n] {
			continue
		}
		seenName[n] = true
		v := ident(n)
		byViper[v] = append(byViper[v], n)
	}
	var clashes []string
	for v, src := range byViper {
		if len(src) > 1 {
			sort.Strings(src)
			clashes = append(clashes, strings.Join(src, ", ")+" -> "+v)
		}
	}
	sort.Strings(clashes)
	for _, c := range clashes {
		t.Errorf("ident is not one-to-one: %s", c)
	}

	src := "testdata/opq/identg.gno"
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, src, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	gnoNames := map[string][]string{}
	var order []string
	for _, d := range file.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok || fd.Body == nil {
			continue
		}
		seen := map[string]bool{}
		var ns []string
		add := func(id *ast.Ident) {
			if id != nil && id.Name != "_" && !seen[id.Name] {
				seen[id.Name] = true
				ns = append(ns, id.Name)
			}
		}
		for _, f := range fd.Type.Params.List {
			for _, id := range f.Names {
				add(id)
			}
		}
		if fd.Type.Results != nil {
			for _, f := range fd.Type.Results.List {
				for _, id := range f.Names {
					add(id)
				}
			}
		}
		ast.Inspect(fd.Body, func(n ast.Node) bool {
			switch s := n.(type) {
			case *ast.AssignStmt:
				if s.Tok == token.DEFINE {
					for _, e := range s.Lhs {
						if id, ok := e.(*ast.Ident); ok {
							add(id)
						}
					}
				}
			case *ast.GenDecl:
				if s.Tok == token.VAR {
					for _, sp := range s.Specs {
						if vs, ok := sp.(*ast.ValueSpec); ok {
							for _, id := range vs.Names {
								add(id)
							}
						}
					}
				}
			case *ast.RangeStmt:
				if s.Tok == token.DEFINE {
					if id, ok := s.Key.(*ast.Ident); ok {
						add(id)
					}
					if id, ok := s.Value.(*ast.Ident); ok {
						add(id)
					}
				}
			}
			return true
		})
		gnoNames[fd.Name.Name] = ns
		order = append(order, fd.Name.Name)
	}

	vpr, _, err := translatePackage([]string{src}, false)
	if err != nil {
		t.Fatalf("translate %s: %v", src, err)
	}
	checked := map[string]bool{}
	for _, m := range viperMethods(vpr) {
		ns, ok := gnoNames[m.name]
		if !ok {
			continue
		}
		checked[m.name] = true
		decl := m.declared()
		images := map[string]string{}
		for _, n := range ns {
			v := ident(n)
			if prev, dup := images[v]; dup {
				t.Errorf("%s: method %s: %q and %q both become Viper name %q", src, m.name, prev, n, v)
				continue
			}
			images[v] = n
			if !decl[v] {
				t.Errorf("%s: method %s declares no Viper name %q for Gno name %q", src, m.name, v, n)
			}
		}
		got := 0
		for v := range images {
			if decl[v] {
				got++
			}
		}
		if got != len(ns) {
			t.Errorf("%s: method %s has %d of %d Gno names declared: %v", src, m.name, got, len(ns), ns)
		}
	}
	for _, name := range order {
		if !checked[name] {
			t.Errorf("%s: function %s has no Viper method", src, name)
		}
	}
}
