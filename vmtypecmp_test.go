package main

import (
	"strings"
	"testing"

	"github.com/gnolang/gno/tm2/pkg/std"
)

// The VM's own record of the types, read after it loaded the package, shows
// every form that otherOnVM refuses, and nothing where the two agree.
func TestOtherTypeOnVM(t *testing.T) {
	const head = "package demo\n\nfunc is(b bool) bool { return b }\n\ntype B bool\n\ntype P struct{ n int }\n\nfunc F(a, b int, c, d bool, s string, k uint, l []int) {\n\t"
	for src, want := range map[string]string{
		"x := !(a > b); if x { return }":                      "x is <untyped> bool to the VM, bool in Go",
		"var x, y = s, !(a > b); if y { _ = x }":              "y is <untyped> bool",
		"var x, y = s, a > b; _, _ = x, y":                    "",
		"const u, v = 1, \"a\"; x, y := u, v; _, _ = x, y":    "",
		"var x = true && a > b; if x { return }":              "x is <untyped> bool",
		"x, y := a, !(s == \"\"); if y { _ = x }":             "y is <untyped> bool",
		"x := +(1 << k); _ = x":                               "x is <untyped> bigint",
		"for x := -(1 << k); ; { _ = x }":                     "is <untyped> bigint",
		"if x := !(c == d); x { return }":                     "x is <untyped> bool",
		"switch a > 1 { case a >= 2: }":                       "is <untyped> bool",
		"switch a > 1 { case true: }":                         "",
		"switch is(a > b) { case c: }":                        "",
		"switch a { case b: }":                                "",
		"x := a > b; y := !x; z := !c; _, _, _ = x, y, z":     "",
		"var x bool = !(a > b); _ = x":                        "",
		"x := bool(!(a > b)); y := B(a > b); _, _ = x, y":     "",
		"x, y, z := 1, 'a', \"s\"; _, _, _ = x, y, z":         "",
		"x, y := s[0], uint8(3); _, _ = x, y":                 "",
		"for i, r := range s { _, _ = i, r }":                 "",
		"for i, n := range l { _, _ = i, n }":                 "",
		"m := map[string]byte{}; v, ok := m[s]; _, _ = v, ok": "",
		"p := &P{}; q := *p; n := p.n; _, _, _ = p, q, n":     "",
		"const x = 1 << 3; y := x; _ = y":                     "",
		"x := 1 << k; y := a << 2; _, _ = x, y":               "",
		"f := 1.5; x := len(l); _, _ = f, x":                  "",
	} {
		t.Run(src, func(t *testing.T) {
			c := checkPackage("demo.gno", []*std.MemFile{{Name: "demo.gno", Body: head + src + "\n}\n"}})
			if c.info == nil || c.errs > 0 {
				t.Fatal("does not type-check")
			}
			why, got := c.refusedByVM()
			if why != "" {
				t.Fatal("not loaded: ", why)
			}
			if got != "" && want == "" || !strings.Contains(got, want) {
				t.Errorf("got %q, want %q", got, want)
			}
		})
	}
}
