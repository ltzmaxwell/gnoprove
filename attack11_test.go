package main

import (
	"strings"
	"testing"
)

// TestAttack11Emits: what round 11 proved wrongly and now has its true meaning.
func TestAttack11Emits(t *testing.T) {
	for name, want := range map[string]string{
		"typed_nil_into_any":                 "res0 == IsNil((p == null ? nilBox__",
		"typed_nil_into_error":               "!(Failed((res0 == null ? nilBox__",
		"typed_nil_in_nopanic_if":            "!(IsNil((p == null ? nilBox__",
		"typed_nil_into_a_method":            "I_IsNil(i, (p == null ? nilBox__",
		"typed_nil_in_a_rule":                "ensures isNil((globals().glob_g == null ? nilBox__",
		"typed_nil_in_a_literal":             "W_v_mk((p == null ? nilBox__",
		"any_compared_with_a_pointer":        "!= (q == null ? nilBox__",
		"ghost_result_any":                   "(p == null ? nilBox__",
		"promoted_slice_not_nil":             "!isNilSlice(res0.A_v_B.B_v_S)",
		"promoted_pointer_into_any":          "((a.A_v_B.B_v_P == null ? nilBox__",
		"promoted_any_compared":              "res0.A_v_B.B_v_V == (p == null ? nilBox__",
		"function_field_read_late":           "pg1 := c.box_f\n  tmp2 := put(c)",
		"function_variable_read_late":        "pg1 := globals().glob_hook\n",
		"value_method_of_a_pointer":          "!(M_Nil(res0.ptr_Ref))",
		"value_method_of_a_pointer_argument": "ensures res0 == M_Empty(p.ptr_Ref)",
	} {
		vpr, errs := attack10(t, name)
		if errs != "" || !strings.Contains(vpr, want) {
			t.Errorf("%s: no %q in the translation, refusals %q", name, want, errs)
		}
	}
	if vpr, errs := attack10(t, "receiver_call_run_twice"); errs != "" || strings.Count(vpr, ":= mk(c)") != 1 {
		t.Errorf("receiver_call_run_twice: mk(c) runs %d times, refusals %q", strings.Count(vpr, ":= mk(c)"), errs)
	}
	if _, errs := attack10(t, "function_in_a_literal_read_late"); !strings.Contains(errs, "must be a function literal, a package function") {
		t.Errorf("function_in_a_literal_read_late: %q", errs)
	}
	if _, errs := attack10(t, "nil_branch_of_ite"); !strings.Contains(errs, "the nil in `ite(p == nil, nil, p)` goes into an interface") {
		t.Errorf("nil_branch_of_ite: %q", errs)
	}
}

// TestPanicHandsOut: a panic others can recover hands out what it throws, and
// one that only functions entered with cross reach does not (FP-209).
func TestPanicHandsOut(t *testing.T) {
	for name, how := range map[string]string{
		"panic_hands_out_a_box": "names box, which left the realm by a panic in Give",
		"panic_hands_out_a_map": "names m, which left the realm by a panic in Give",
	} {
		_, tr := realmRun(t, "../../fp/"+name+"/realms", "witness.gno")
		if got := strings.Join(tr.errs, "\n"); !strings.Contains(got, how) {
			t.Errorf("%s: want %q, got %q", name, how, got)
		}
	}
	_, tr := runTempRealms(t, map[string]string{
		"p/gno.land/p/demo/lib/gnomod.toml": "module = \"gno.land/p/demo/lib\"\ngno = \"0.9\"\n",
		"p/gno.land/p/demo/lib/lib.gno":     "package lib\n\nfunc Must(ok bool, v any) {\n\tif !ok {\n\t\tpanic(v)\n\t}\n}\n",
		"w.gno":                             "// PKGPATH: gno.land/r/demo/thrown\npackage thrown\n\nimport \"gno.land/p/demo/lib\"\n\nvar m = map[string]int{}\n\n// @ invariant owns(m) && len(m) == 0\n\nfunc Go(ok bool) { lib.Must(ok, m) }\n",
	}, "w.gno")
	if got := strings.Join(tr.errs, "\n"); !strings.Contains(got, "names m, which left the realm by a panic in gno.land/p/demo/lib.Must") {
		t.Errorf("a library function that panics with m: %q", got)
	}
	const head = "// PKGPATH: gno.land/r/demo/thrown\npackage thrown\n\nvar m = map[string]int{}\n\n// @ invariant owns(m) && len(m) == 0\n\nfunc check(ok bool) {\n\tif !ok {\n\t\tpanic(m)\n\t}\n}\n\n"
	for src, left := range map[string]bool{
		"func Do(cur realm) { check(false) }": false,
		"func Do() { check(false) }":          true,
		"func do(cur realm) { check(false) }\n\nfunc Do(cur realm, f func(func(realm))) { f(do) }": true,
		"func Do(cur realm, f func(func())) { f(func() { check(false) }) }":                        true,
		"type T struct{}\n\nfunc (T) Go(cur realm) { check(false) }":                               true,
		"func step() { check(false) }\n\nfunc Do(cur realm) { step() }":                            false,
		"func step() { check(false) }\n\nfunc Go() { step() }\n\nfunc Do(cur realm) { step() }":    true,
		"func Do(cur realm, f func()) {\n\tdefer f()\n\tcheck(false)\n}":                           true,
	} {
		_, tr := reexamRealm(t, head+src+"\n")
		if got := strings.Join(tr.errs, "\n"); strings.Contains(got, "left the realm by a panic in check") != left {
			t.Errorf("handed out should be %v for\n%s\ngot %q", left, src, got)
		}
	}
}

// TestPromiseTypes: a pointer is not the value it points to, and the other way
// round, where a promise hands one over.
func TestPromiseTypes(t *testing.T) {
	const m = "type M map[string]int\n\n// @ pure\nfunc Empty(m M) bool { return m == nil }\n\n// @ pure\nfunc (m M) Nil() bool { return m == nil }\n\ntype E struct{ *M }\n\n"
	refusedWith(t, "argument 1 of Empty has type *gno.land/p/translated/p.M, expected gno.land/p/translated/p.M", m+"// @ requires p != nil && owns(*p)\n// @ ensures result == Empty(p)\nfunc F(p *M) bool { return false }", nil)
	refusedWith(t, "", m+"// @ requires p != nil && owns(*p)\n// @ ensures owns(*p) && result == Empty(*p)\nfunc F(p *M) bool { return false }", nil)
	refusedWith(t, "`s.Nil` reads what an embedded pointer points to", m+"// @ requires s != nil && acc(s.M) && s.M != nil && owns(*s.M)\n// @ ensures result == s.Nil()\nfunc F(s *E) bool { return false }", nil)
}

// TestGhostBeforeItsDeclaration: a ghost function used above its declaration
// takes its arguments as its head says all the same.
func TestGhostBeforeItsDeclaration(t *testing.T) {
	vpr, _ := translateSrc(t, "package p\n\ntype T struct{ n int }\n\n/*@\npure func twice(p *T) bool { isNil(p) }\n@*/\n\n/*@\npure func isNil(v any) bool { v == nil }\n@*/\n\n// @ ensures result == twice(p)\nfunc F(p *T) bool { return false }\n")
	if !strings.Contains(vpr, "isNil((p == null ? nilBox__") {
		t.Errorf("the pointer went into any as it is:\n%s", vpr)
	}
}

// TestSlotReadBeforeArguments: the VM reads c.f before the arguments, one of
// which may store another function there.
func TestSlotReadBeforeArguments(t *testing.T) {
	vpr, _ := translateSrc(t, "package p\n\n/*@\ncontract One(x int) int\n  ensures result == 1\n@*/\ntype box struct {\n\t// @ slot One\n\tf func(x int) int\n}\n\n// @ requires c != nil && owns(c.f)\n// @ ensures owns(c.f)\nfunc put(c *box) int { return 1 }\n\n// @ requires c != nil && owns(c.f) && c.f != nil\nfunc T(c *box) int { return c.f(put(c)) }\n")
	read, put := strings.Index(vpr, ":= c.box_f\n"), strings.Index(vpr, ":= put(c)")
	if read < 0 || put < read || strings.Contains(vpr, "One_call(c.box_f") {
		t.Errorf("c.f is read after put(c):\n%s", vpr)
	}
}
