package main

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"
)

// Every shipped predicate without a body has a line in modelSays: a caller owes
// what it says, and only that line prints it.
func TestModelSaysIsComplete(t *testing.T) {
	bare := regexp.MustCompile(`(?m)^predicate\s+([A-Za-z_]\w*)\([^)]*\)[ \t]*$`)
	found := map[string]bool{}
	err := fs.WalkDir(shippedSpecs, "speclib", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".spec") {
			return err
		}
		src, err := fs.ReadFile(shippedSpecs, path)
		if err != nil {
			return err
		}
		module := strings.TrimSuffix(strings.TrimPrefix(path, "speclib/"), ".spec")
		text := string(src)
		for _, m := range bare.FindAllStringSubmatchIndex(text, -1) {
			if strings.HasPrefix(strings.TrimSpace(text[m[1]:]), "{") {
				continue
			}
			found[module+" "+text[m[2]:m[3]]] = true
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(found) < 10 {
		t.Fatalf("only %d predicates without a body found", len(found))
	}
	for key := range found {
		if _, ok := modelSays[key]; !ok {
			t.Errorf("modelSays has no line for %s", key)
		}
	}
	for key := range modelSays {
		if !found[key] {
			t.Errorf("modelSays names %s, which the library does not have", key)
		}
	}
}

// TestTreeHeldByOthers: while code of others runs, a tree they may hold keeps
// none of what the model says of its values, so the call is refused.
func TestTreeHeldByOthers(t *testing.T) {
	const param = "// @ requires Tree(t)\nfunc F(cur realm, t *avl.Tree, f func(), r Runner) int {\n"
	for body, refused := range map[string]bool{
		param + "\tf()\n":                                      true,
		param + "\tr.Run()\n":                                  true,
		param + "\tg := func() { f() }\n\tg()\n":               true,
		param + "\tdefer f()\n":                                true,
		param + "\tt.Set(\"b\", int64(1))\n":                   false,
		param + "\tif t.Has(\"b\") {\n\t\tpanic(\"b\")\n\t}\n": false,
		"var T *avl.Tree\n\nfunc F(cur realm, f func()) int {\n\tt := avl.NewTree()\n\tT = t\n\tf()\n":                                                                                                                true,
		"func F(cur realm, f func()) int {\n\tt := avl.NewTree()\n\tf()\n":                                                                                                                                            false,
		"// @ invariant Tree(t)\nvar t = avl.NewTree()\n\nfunc F(cur realm, f func()) int {\n\tf()\n":                                                                                                                 false,
		"type S struct{ t *avl.Tree }\n\n// @ requires acc(s.t) && Tree(s.t)\nfunc F(cur realm, s *S, f func()) int {\n\tt := s.t\n\tf()\n":                                                                           false,
		"type get interface{ tree() *avl.Tree }\n\ntype own struct{}\n\nfunc (own) tree() *avl.Tree { return nil }\n\n// @ requires Tree(t)\nfunc F(cur realm, t *avl.Tree) int {\n\tvar g get = own{}\n\tg.tree()\n": false,
		"type S struct{ T *avl.Tree }\n\n// @ requires acc(s.T) && Tree(s.T)\nfunc F(cur realm, s *S, f func()) int {\n\tt := s.T\n\tf()\n":                                                                           true,
	} {
		_, tr := runTempRealms(t, map[string]string{
			"p/gno.land/p/demo/none/gnomod.toml": "module = \"gno.land/p/demo/none\"\ngno = \"0.9\"\n",
			"p/gno.land/p/demo/none/none.gno":    "package none\n",
			"w.gno": "// PKGPATH: gno.land/r/demo/held\npackage held\n\nimport \"gno.land/p/nt/avl/v0\"\n\n// @ use \"avl/ledger\"\n\ntype Runner interface{ Run() }\n\n" +
				body + "\tif _, ok := t.Get(\"a\").(int64); ok {\n\t\treturn 1\n\t}\n\treturn 2\n}\n",
		}, "w.gno")
		errs := strings.Join(tr.errs, "\n")
		if got := strings.Contains(errs, "it may run code of others"); got != refused || !refused && errs != "" {
			t.Errorf("refused %v, want %v:\n%s%s", got, refused, body, errs)
		}
	}
}
