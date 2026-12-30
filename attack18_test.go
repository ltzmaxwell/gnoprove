package main

import (
	"slices"
	"strings"
	"testing"
)

// TestRuneConstants: the VM wraps rune-with-rune arithmetic at 32 bits.
func TestRuneConstants(t *testing.T) {
	const want = "a constant the VM and go/types compute differently"
	for _, c := range []struct {
		src  string
		wrap bool
	}{
		{"func F() int { return '\\uffff' * '\\uffff' }", true},
		{"const c = 'z' * 'z' * 'z' * 'z' * 'z'\n\nfunc F() int { return c }", true},
		{"func F() int { return '\\uffff' * '\\uffff' / '\\uffff' }", true},
		{"func F() int64 { return 'a' << 30 }", true},
		{"func F() int { var a [('\\uffff' * '\\uffff') >> 28]int; return len(a) }", true},
		{"const c = '\\uffff' * '\\uffff'\n\n// @ ensures result != c\nfunc F() int { return 1 }", true},
		{"func F() int { return '\\uffff' * 65535 }", false},
		{"func F() int { return 'z' * 'z' }", false},
		{"func F() rune { return 'a' + 1 }", false},
	} {
		_, errs := translateSrc(t, "package p\n\n"+c.src+"\n")
		if got := strings.Contains(strings.Join(errs, "\n"), want); got != c.wrap {
			t.Errorf("%s: refused %v, want %v: %v", c.src, got, c.wrap, errs)
		}
	}
}

// TestReachedPremises: an assumed pure function is named however the proof
// comes to it, and a rule over a helper the program wrote is not a tested one.
func TestReachedPremises(t *testing.T) {
	const owner = `
/*@
predicate Owned(o *ownable.Ownable)
pure func ownerOf(o *ownable.Ownable) address
  requires acc(Owned(o), wildcard)
%s
assume func ownable.NewWithAddress(addr address) *ownable.Ownable
  ensures result != nil && acc(Owned(result)) && ownerOf(result) == addr
@*/

func F(a address) address {
	ownable.NewWithAddress(a)
	return a
}
`
	setGnoRoot(t)
	head := "package p\n\nimport \"gno.land/p/nt/ownable/v0\"\n"
	for _, c := range []struct{ name, src, untested string }{
		{"shipped", head + strings.Replace(owner, "%s\n", "", 1), ""},
		{"through a rule", head + strings.Replace(owner, "%s", "  ensures result != \"\"", 1), "ownable_NewWithAddress ownerOf"},
		{"own body", head + strings.Replace(owner, "%s", "{ \"y\" }", 1), "ownable_NewWithAddress"},
		{"through raw text", "package p\n\n/*@\npure func pos(n int) bool\n  ensures result && n != 4\nfunction low(n: Int): Bool { pos(n) }\n@*/\n\n// @ ensures result != 4\nfunc F(n int) int {\n\t// @ assert low(n)\n\treturn n\n}\n", "pos"},
		{"a module for a type of ours", "package p\n\nimport \"gno.land/p/nt/avl/v0\"\n\n// @ use \"avl/objects\" item\n\ntype item struct{ n int }\n\n// @ requires t != nil && owns(t)\n// @ ensures result == size(t)\nfunc F(t *avl.Tree) int { return t.Size() }\n",
			"separation: t assumed disjoint from package state and from the other permissions of F"},
	} {
		_, tr := translateSrcWithTranslator(t, c.src)
		untested, _ := splitPremises(tr.premises, tr.oracleChecked)
		if got := strings.Join(slices.Sorted(slices.Values(untested)), " "); got != c.untested {
			t.Errorf("%s: untested %q, want %q", c.name, got, c.untested)
		}
	}
}

// TestForeignInsideAnArgument: what an argument holds is checked by its type,
// where the flow lost the value too; and an elided &T{} converts nothing.
func TestForeignInsideAnArgument(t *testing.T) {
	vpr, tr := realmRun(t, "../../fp/foreign_object_from_a_list_literal/realms", "witness.gno")
	if errs := tr.refusals(); len(errs)+len(tr.cuts) != 0 || !strings.Contains(vpr, "rlm(p.num_P_A) == 1") {
		t.Errorf("no check of p.A, refusals %q, cuts %q", errs, tr.cuts)
	}
}

// TestElidedLiteralConverts: the fields of `{...}` in a []*T are T's.
func TestElidedLiteralConverts(t *testing.T) {
	for src, want := range map[string]int{
		"[]*hold{{l: oth.S}}":      1,
		"[]*hold{&hold{l: oth.S}}": 1,
		"[]*hold{{s: oth.S}}":      0,
	} {
		dir := setupRealmsTempDir(t, map[string]string{
			"oth.gno": "// PKGPATH: gno.land/r/demo/oth\npackage oth\n\nvar S = []int{1}\n",
			"w.gno":   "// PKGPATH: gno.land/r/demo/w\npackage w\n\nimport \"gno.land/r/demo/oth\"\n\ntype L []int\n\ntype hold struct {\n\tl L\n\ts []int\n}\n\nfunc F(cur realm) int { return len(" + src + ") }\n",
		})
		if _, tr := realmRunAt(t, dir, "w.gno"); len(tr.cuts) != want {
			t.Errorf("%s: cuts %q, want %d", src, tr.cuts, want)
		}
	}
}

// TestHandedOutByType: what a type can lead an outsider to has left the realm.
func TestHandedOutByType(t *testing.T) {
	for _, name := range []string{
		"object_handed_out_by_a_kept_holder",
		"object_handed_out_by_a_list_element",
		"object_handed_out_by_an_embedded_interface",
	} {
		_, tr := realmRun(t, "../../fp/"+name+"/realms", "witness.gno")
		if errs := strings.Join(tr.refusals(), "\n"); !strings.Contains(errs, "names x0, which left the realm") {
			t.Errorf("%s: x0 has not left the realm: %q", name, errs)
		}
	}
}

// TestLocalFunctionInvariant: a literal's own call owes the invariant (FP-259).
func TestLocalFunctionInvariant(t *testing.T) {
	for _, name := range []string{"local_function_breaks_a_promise", "handed_function_breaks_a_promise"} {
		vpr, errs := attack10(t, name)
		if errs != "" || !strings.Contains(vpr, "globals().glob_g != 4") {
			t.Errorf("%s: no invariant in the translation, refusals %q", name, errs)
		}
	}
}
