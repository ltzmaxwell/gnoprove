package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestHiddenEntries: a method the package runs without naming it owes the
// package invariant, however its value was taken.
func TestHiddenEntries(t *testing.T) {
	const head = "package p\n\n// @ invariant n == 1\n\nvar n = 1\n\ntype t struct{}\n\nfunc (t) set() { n = 9 }\n\ntype outer struct{ t }\ntype pouter struct{ *t }\ntype B interface{ set() }\n\n"
	const use = "func Do() int { f(); return n }\n"
	for name, c := range map[string][2]string{
		"interface":          {"func Do() int { var b B = t{}; b.set(); return n }\n", ""},
		"interface value":    {"func Do() int { var b B = t{}; f := b.set; f(); return n }\n", ""},
		"embedded interface": {"type h struct{ B }\nfunc Do() int { x := h{t{}}; x.set(); return n }\n", ""},
		"promoted in iface":  {"func Do() int { var b B = outer{}; b.set(); return n }\n", ""},
		"value":              {"var f = t{}.set\n" + use, ""},
		"promoted":           {"var f = outer{}.set\n" + use, ""},
		"through a pointer":  {"var f = pouter{&t{}}.set\n" + use, ""},
		"method expression":  {"var f = t.set\nfunc Do() int { f(t{}); return n }\n", ""},
		"promoted expr":      {"var f = outer.set\nfunc Do() int { f(outer{}); return n }\n", ""},
		"expr of a pointer":  {"var f = (*outer).set\nfunc Do() int { f(&outer{}); return n }\n", ""},
		"expr in a body":     {"var f func(outer)\nfunc Set() { f = outer.set }\nfunc Do() int { f(outer{}); return n }\n", ""},
		"value in a body":    {"var f func()\nfunc Set() { f = outer{}.set }\n" + use, ""},
		"in a struct":        {"var f = struct{ g func() }{outer{}.set}\nfunc Do() int { f.g(); return n }\n", ""},
		"sibling file":       {use, "package p\n\nvar f = outer{}.set\n"},
		"sibling expr":       {"func Do() int { f(outer{}); return n }\n", "package p\n\nvar f = outer.set\n"},
	} {
		dir := t.TempDir()
		files := []string{filepath.Join(dir, "a.gno")}
		if err := os.WriteFile(files[0], []byte(head+c[0]), 0o644); err != nil {
			t.Fatal(err)
		}
		if c[1] != "" {
			files = append(files, filepath.Join(dir, "b.gno"))
			if err := os.WriteFile(files[1], []byte(c[1]), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		got, tr, err := translatePackage(files, false)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		_, set, _ := strings.Cut(got, "method t_set_g(")
		set, _, _ = strings.Cut(set, "\n{")
		if !strings.Contains(set, "ensures globals().glob_n == 1") && len(tr.refusals()) == 0 {
			t.Errorf("%s: set does not owe the invariant:%s", name, got)
		}
	}
}
