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
		vpr, errs := translateSrc(t, decl+"func P(f func()) int {\n\t"+c.body+"\n}\n")
		if len(errs) > 0 {
			t.Errorf("%s: %v", name, errs)
			continue
		}
		body := vpr[strings.Index(vpr, "method P("):]
		for _, re := range c.bad {
			if regexp.MustCompile(re).MatchString(body) {
				t.Errorf("%s: has %s:\n%s", name, re, body)
			}
		}
		for _, re := range c.want {
			if !regexp.MustCompile(re).MatchString(body) {
				t.Errorf("%s: lacks %s:\n%s", name, re, body)
			}
		}
	}
}
