package main

import (
	"regexp"
	"strings"
	"testing"
)

// TestForgetTypesFit: the forget after an opaque call walks a place only by a
// type its Viper variable can hold. A misfit is Viper the backend cannot read,
// which costs the whole file its verdict; the inner x is still forgotten.
func TestForgetTypesFit(t *testing.T) {
	const decl = "package p\n\ntype S struct{ A int }\n\ntype T struct{ M map[int]int }\n\n"
	for name, c := range map[string]struct {
		body      string
		bad, want []string
	}{
		"int over map": {
			"x := 1\n\tif f != nil {\n\t\tx := map[int]int{1: 2}\n\t\tf()\n\t\treturn x[1]\n\t}\n\treturn x",
			[]string{`\bx\.map_Int_Int`}, []string{`exhale acc\(x_s\.map_Int_Int`},
		},
		"cell of an int over map": {
			"x := 1\n\tp := &x\n\tif f != nil {\n\t\tx := map[int]int{1: 2}\n\t\tf()\n\t\treturn x[1]\n\t}\n\treturn *p",
			[]string{`ptr_Int\.map_Int_Int`}, []string{`exhale acc\(x_c\.ptr_Int, `, `exhale acc\(x_s\.map_Int_Int`},
		},
		"map over struct": {
			"x := map[int]int{1: 1}\n\tif f != nil {\n\t\tx := T{M: map[int]int{1: 2}}\n\t\tf()\n\t\treturn x.M[1]\n\t}\n\treturn x[1]",
			[]string{`\bx\.T_v_M`, `\bx_s\.map_Int_Int`}, []string{`exhale acc\(x\.map_Int_Int`},
		},
		"address of a field": {
			"c := S{A: 1}\n\tp := &c.A\n\tf()\n\treturn *p",
			[]string{`var tmp\d+: Int`}, []string{`exhale acc\(c_c\.S_A, `, `exhale acc\(tmp\d+\.ptr_Int`},
		},
	} {
		checkForget(t, name, decl+"func P(f func()) int {\n\t"+c.body+"\n}\n", c.bad, c.want)
	}
}

// TestForgetPlacesParse: the forget names a slice inside a struct by a path
// the backend can read: through the reference a package struct is stored
// behind, and through the box of an any without cutting inside its brackets.
func TestForgetPlacesParse(t *testing.T) {
	const decl = "package p\n\ntype S struct {\n\tA int\n\tL []int\n}\n\ntype T struct{ S S }\n\n" +
		"var G S\n\nvar B struct{ X, Y int }\n\nvar H T\n\nvar X any\n\nvar k = S{A: 1, L: []int{1, 2}}\n\n"
	for name, c := range map[string]struct {
		body      string
		bad, want []string
	}{
		"package struct": {
			"f()\n\treturn G.A",
			[]string{`tmp\d+\.S_v_`, `glob_G\.S_v_`},
			[]string{`exhale acc\(globals\(\)\.glob_G, `, `exhale acc\(tmp\d+\.S_A, `, `opqh\d+ := tmp\d+\.slice_arr`},
		},
		"package struct in a struct": {
			"f()\n\treturn H.S.A",
			[]string{`tmp\d+\.T_v_`, `glob_H\.T_v_`},
			[]string{`exhale acc\(tmp\d+\.T_S, `, `opqh\d+ := tmp\d+\.S_v_L\.slice_arr`},
		},
		"package struct nothing writes": {
			"f()\n\treturn k.L[0]",
			// P may hold no share of k's cell: reading past it needs the check
			[]string{`glob_k\.S_v_`, `tmp\d+\.S_v_`, `perm\(globals\(\)\.glob_k\.`},
			[]string{`if \(perm\(globals\(\)\.glob_k\) > none\) \{`, `opqh\d+ := tmp\d+\.slice_arr`},
		},
		"package struct with no reference": {
			"f()\n\treturn B.X",
			[]string{`tmp\d+ := globals\(\)\.glob_B\b`},
			[]string{`exhale acc\(globals\(\)\.glob_B, `},
		},
		"package any": {
			"X = any(S{A: 1})\n\tf()\n\treturn 1",
			[]string{`unbox_S\(globals\(\) `},
			[]string{`if \(perm\(globals\(\)\.glob_X\) > none && unbox_S\(globals\(\)\.glob_X\)\.S_v_L != null\) \{`},
		},
		"captured any": {
			"var x any = any(S{A: 1})\n\tg := func() { x = any(2) }\n\tf()\n\tg()\n\treturn 1",
			[]string{`unbox_S\(x_c `},
			[]string{`if \(x_c != null && perm\(x_c\.ptr_Ref\) > none && unbox_S\(x_c\.ptr_Ref\)\.S_v_L != null\) \{`},
		},
	} {
		checkForget(t, name, decl+"func P(f func()) int {\n\t"+c.body+"\n}\n", c.bad, c.want)
	}
}

// checkForget: P translates, and its body matches every want and no bad.
func checkForget(t *testing.T, name, src string, bad, want []string) {
	t.Helper()
	vpr, errs := translateSrc(t, src)
	if len(errs) > 0 {
		t.Errorf("%s: %v", name, errs)
		return
	}
	body := vpr[strings.Index(vpr, "method P("):]
	for _, re := range bad {
		if regexp.MustCompile(re).MatchString(body) {
			t.Errorf("%s: has %s:\n%s", name, re, body)
		}
	}
	for _, re := range want {
		if !regexp.MustCompile(re).MatchString(body) {
			t.Errorf("%s: lacks %s:\n%s", name, re, body)
		}
	}
}
