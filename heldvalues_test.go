package main

import (
	"strings"
	"testing"
)

// TestHeldStructReadAsContents: a struct or array something points into is an
// object here, and Go still compares, keys and boxes what it holds.
func TestHeldStructReadAsContents(t *testing.T) {
	const head = `package p

type In struct{ x, y int }
type O struct {
	in In
	a  [3]int
	n  int
}

var g, h In

func touch(o *O) { p := &o.in; p.x = 1; s := o.a[:]; s[0] = 1 }
func isNil(v any) bool { return v == nil }

`
	const x, y = "In_v_mk(x.O_in.In_x, x.O_in.In_y)", "In_v_mk(y.O_in.In_x, y.O_in.In_y)"
	const gv, hv = "In_v_mk(globals().glob_g.In_x, globals().glob_g.In_y)", "In_v_mk(globals().glob_h.In_x, globals().glob_h.In_y)"
	for body, want := range map[string]string{
		"res := x.in == y.in; _ = res":                             x + " == " + y,
		"res := x.in != In{1, 2}; _ = res":                         x + " != In_v_mk(1, 2)",
		"res := x.a == y.a; _ = res":                               "viewInt(x.O_a) == viewInt(y.O_a)",
		"res := x.a != [3]int{}; _ = res":                          "viewInt(x.O_a) != Seq(0, 0, 0)",
		"res := g == h; _ = res":                                   gv + " == " + hv,
		"switch x.in {\ncase y.in:\n\tx.n = 1\n}":                  "== " + y,
		"switch x.a {\ncase y.a:\n\tx.n = 1\n}":                    "== viewInt(y.O_a)",
		"switch g {\ncase h:\n\tx.n = 1\n}":                        "== " + hv,
		"m := map[In]int{}; m[x.in] = 1":                           "[" + x + " := 1]",
		"m := map[In]int{}; _ = m[x.in]":                           x + " in domain(",
		"m := map[In]int{}; delete(m, x.in)":                       "mapDelete_In_v_Int(m, " + x + ")",
		"m := map[[3]int]int{}; m[x.a] = 1":                        "[viewInt(x.O_a) := 1]",
		"m := map[In]int{x.in: 1}; _ = m":                          "[" + x + " := 1]",
		"var i any = x.in; _ = i":                                  "box_In(" + x + ")",
		"var i any = g; _ = i":                                     "box_In(" + gv + ")",
		"i := isNil(x.in); _ = i":                                  "box_In(" + x + ")",
		"v := In{}; q := &v; q.x = 1; res := v == x.in; _ = res":   "In_v_mk(v_c.In_x, v_c.In_y) == " + x,
		"v := [3]int{}; q := v[:]; q[0] = 1; b := v == x.a; _ = b": "viewInt(v_c) == viewInt(x.O_a)",
		"var i any = 1; res := i == x.in; _ = res":                 "== box_In(" + x + ")",
		"// @ assert g == h":                                       "assert " + gv + " == " + hv,
		"// @ assert x.in == y.in":                                 "assert " + x + " == " + y,
	} {
		vpr, errs := translateSrc(t, head+"func F(x, y *O) {\n\t"+strings.ReplaceAll(body, "; ", "\n\t")+"\n}\n")
		if len(errs) > 0 {
			t.Errorf("%s: refused: %v", body, errs)
		} else if f := extractVprMethod(t, vpr, "F"); !strings.Contains(f, want) {
			t.Errorf("%s: no %s in\n%s", body, want, f)
		}
	}
}

// TestZeroStructPartsAreObjects: a struct field whose address is taken is an
// object from the start, however the struct came to be; its address is not nil.
func TestZeroStructPartsAreObjects(t *testing.T) {
	const head = "package p\n\ntype In struct{ x int }\ntype O struct {\n\tin In\n\tn  int\n}\ntype E struct{}\ntype OE struct {\n\te E\n\tn int\n}\n\nfunc a1(o *O) *In { return &o.in }\nfunc a2(o *OE) *E { return &o.e }\n\n"
	for body, field := range map[string]string{
		"a := &O{}; p := &a.in; return p == nil":                 "O_in",
		"a := &O{n: 5}; p := &a.in; return p == nil":             "O_in",
		"a := new(O); p := &a.in; return p == nil":               "O_in",
		"a := &OE{}; p := &a.e; return p == nil":                 "OE_e",
		"s := []*O{{}}; p := &s[0].in; return p == nil":          "O_in",
		"m := map[int]*O{1: {}}; p := &m[1].in; return p == nil": "O_in",
	} {
		vpr, errs := translateSrc(t, head+"func F() bool {\n\t"+strings.ReplaceAll(body, "; ", "\n\t")+"\n}\n")
		if len(errs) > 0 {
			t.Errorf("%s: refused: %v", body, errs)
		} else if f := extractVprMethod(t, vpr, "F"); strings.Contains(f, field+" := null") || !strings.Contains(f, field+" := ") {
			t.Errorf("%s: the zero %s is not an object:\n%s", body, field, f)
		}
	}
}
