package main

import (
	"strings"
	"testing"
)

// TestAttack12Emits: what round 12 proved wrongly and now has its true meaning.
func TestAttack12Emits(t *testing.T) {
	for name, want := range map[string]string{
		"promoted_field_with_an_address": "if ((a.A_B.B_p.ptr_Ref != null))",
		"promoted_field_in_a_promise":    "ensures res0 == (a.A_B.B_p.ptr_Ref != null)",
		"field_in_place_in_a_promise":    "ensures res0.A_in.B_p.ptr_Ref != null",
		"local_field_in_an_assert":       "assert b_c.B_p.ptr_Ref != null",
		"string_byte_in_nopanic_if":      "wrapU8((s[0] + 1)) < 5",
		"string_byte_into_any":           "ensures res0 == boxN_uint8(",
		"not_of_a_named_bool":            "ensures res0 == boxN_Flag(!(f))",
		"and_of_named_bools":             "ensures res0 == boxN_Flag((f && g))",
		"ite_into_any":                   "ensures res0 == boxN_int64((c ? 1 : x))",
	} {
		vpr, errs := attack10(t, name)
		if errs != "" || !strings.Contains(vpr, want) {
			t.Errorf("%s: no %q in the translation, refusals %q", name, want, errs)
		}
	}
	for name, want := range map[string]string{
		"variadic_call_in_a_promise": "Cnt takes any number of arguments",
		"variadic_nil_in_a_promise":  "None takes any number of arguments",
		"rune_sum_into_any":          "`'a' + 1` goes into an interface, and the VM may hold it as an int or an int32",
		"rune_constant_into_any":     "`C` goes into an interface, and the VM may hold it as an int or an int32",
	} {
		if _, errs := attack10(t, name); !strings.Contains(errs, want) {
			t.Errorf("%s: want %q, got %q", name, want, errs)
		}
	}
}

// TestPackagesByPath: a package is what its exact path says, not what it is
// called or what the path has in it.
func TestPackagesByPath(t *testing.T) {
	for name, want := range map[string]string{
		"library_named_like_unsafe":      ":= unsafe_OriginCaller(",
		"library_named_like_avl":         "avl_Tree_Set_g, declared in package avl: no contract",
		"library_method_sets_a_variable": "exhale acc(globals().glob_X, ",
		"realm_with_p_in_its_path":       ":= cfg_N()",
	} {
		if vpr, _ := realmRun(t, "../../fp/"+name+"/realms", "witness.gno"); !strings.Contains(vpr, want) {
			t.Errorf("%s: no %q in\n%s", name, want, vpr)
		}
	}
	for path, want := range map[string]string{
		"gno.land/r/me/p/cfg":  "r",
		"gno.land/p/me/r/x":    "p",
		"example.com/r/a":      "r",
		"gno.land/p":           "",
		"gno.land/x/r/a":       "x",
		"chain/runtime/unsafe": "",
		"strings":              "",
		"math/r/x":             "",
	} {
		if got := pathLetter(path); got != want || isRealmPath(path) != (want == "r") || isLibPath(path) != (want == "p") {
			t.Errorf("%s is %q, want %q", path, got, want)
		}
	}
	for path, want := range map[string]bool{
		"gno.land/p/nt/avl/v0": true, "gno.land/p/nt/avl": true, "gno.land/p/demo/avl": false,
		"gno.land/p/nt/avl/v1": false, "gno.land/r/nt/avl/v0": false, "example.com/p/nt/avl/v0": false,
	} {
		if avlPathRe.MatchString(path) != want {
			t.Errorf("%s is the shipped avl: want %v", path, want)
		}
	}
}

// TestPlainExportedVariable: another package can call a pointer method on an
// exported variable, so what a call may change of it is read first.
func TestPlainExportedVariable(t *testing.T) {
	for decl, fixed := range map[string]bool{
		"type T struct{ N int }\n\nfunc (t *T) Set(k int) { t.N = k }\n\nvar X T\n\nfunc F(h H) int { return one(X.N, h.Run()) }":       false,
		"type T struct{ N int }\n\nfunc (t *T) Set(k int) { t.N = k }\n\nvar x T\n\nfunc F(h H) int { return one(x.N, h.Run()) }":       true,
		"type T int\n\nfunc (t *T) Set(k int) { *t = T(k) }\n\nvar X T\n\nfunc F(h H) int { return one(int(X), h.Run()) }":              false,
		"type T map[string]int\n\nfunc (t *T) Set() { *t = nil }\n\nvar X = T{}\n\nfunc F(h H) int { return one(len(X), h.Run()) }":     false,
		"type T struct{ N int }\n\nfunc (t *T) Set(k int) { t.N = k }\n\nvar X [1]T\n\nfunc F(h H) int { return one(X[0].N, h.Run()) }": false,
		"var X int\n\nfunc F(h H) int { return one(X, h.Run()) }":                                                                       true,
	} {
		out, left := plainOf(t, t.TempDir(), "package p\n\ntype H interface{ Run() int }\n\nfunc one(a, b int) int { return a }\n\n"+decl+"\n")
		if strings.Contains(out, "pg1 := ") == fixed || len(left) > 0 {
			t.Errorf("fixed should be %v, left %v:\n%s", fixed, left, out)
		}
	}
}
