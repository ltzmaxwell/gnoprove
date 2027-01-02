package main

import (
	"go/types"
	"strings"
	"testing"
)

// TestCallersMethodFromAStartValue: in a start value's method, which the VM
// runs as the package, a method on the caller's own object runs as the caller:
// what one makes the other may not write or convert. Each refused F stops.
func TestCallersMethodFromAStartValue(t *testing.T) {
	const head = `type T struct{ n int; l []int }
type U struct{ m int }
type L []int
type N []int
type K struct{ k int }
var def = &K{1}
func (p *T) list() []int            { return []int{1} }
func (p *T) mp() map[string]int     { return map[string]int{} }
func (p *T) mk() *U                 { return &U{} }
func (p *T) num() int               { return 1 }
func (p T) vnum(q []int) int        { return len(q) }
func (p *T) put(q []int)            { q[0] = 5 }
func (p *T) puts(q map[string]int)  { q["a"] = 5 }
func (p *T) deep(q []int)           { set(q) }
func (p *T) size(q []int) int       { x := L(q); return len(x) }
func (p *T) back(q []int) int       { return 5 }
func (p N) put(q []int)             { q[0] = 5 }
func set(q []int)                   { q[0] = 5 }

`
	for _, c := range []struct {
		body    string
		refused bool
	}{
		{"q := p.list(); q[0] = 5", true},
		{"q := p.mp(); q[\"a\"] = 5", true},
		{"q := p.mk(); q.m = 5", true},
		{"x := L(p.list()); _ = x", true},
		{"q := []int{1}; p.put(q)", true},
		{"q := map[string]int{}; p.puts(q)", true},
		{"q := []int{1}; p.deep(q)", true},
		{"q := []int{1}; _ = p.size(q)", true},
		{"q := []int{1}; N(p.l).put(q)", true},
		{"_ = p.num()", false},
		{"q := p.list(); _ = q[0]", false},
		{"q := []int{1}; _ = p.back(q)", false},
		{"q := []int{1}; _ = p.vnum(q)", false},
		{"q := []int{1}; set(q)", false},
		{"q := []int{1}; x := L(q); x[0] = 5", false},
	} {
		src := head + "func (d *K) use(p *T) { " + c.body + " }\n\nfunc F() { def.use(&T{}) }\n"
		if got := stopsAfterStart(t, "gno.land/p/demo/as", src); got != c.refused {
			t.Errorf("%s: refused %v", c.body, got)
		}
		// On an object of the caller's own, all of it runs as the caller.
		own := strings.Replace(src, "def.use(", "(&K{1}).use(", 1)
		if stopsAfterStart(t, "gno.land/p/demo/as", own) {
			t.Errorf("%s: refused without a start value", c.body)
		}
	}
}

// TestRealmConvertsACallersValue: the VM stops a realm that turns another
// realm's list or map into its own named type. The run says so and is outside.
func TestRealmConvertsACallersValue(t *testing.T) {
	const head = "// PKGPATH: gno.land/r/demo/cv\npackage cv\n\ntype L []int\n\ntype M map[string]int\n\nvar kept L\n\nfunc size(l L) int { return len(l) }\n\n"
	for body, cut := range map[string]bool{
		"func F(l []int) int { x := L(l); return len(x) }":          true,
		"func F(m map[string]int) int { x := M(m); return len(x) }": true,
		"func F(l []int) int { return size(l) }":                    true,
		"func F(l []int) int { var x L = l; return len(x) }":        true,
		"func F(l []int) int { return len(l) }":                     false,
		"func F(l L) int { return size(l) }":                        false,
		"func F() int { l := []int{1}; x := L(l); return len(x) }":  false,
		"func F() int { return size(kept) }":                        false,
		"func F(s string) int { b := []byte(s); return len(b) }":    false,
		"func F(b []byte) string { return string(b) }":              false,
	} {
		vpr, tr := translateSrcWithTranslator(t, head+body+"\n")
		out := strings.Join(tr.outsideRange(vpr), ";")
		if got := len(tr.cuts) > 0; got != cut || (out != "") != cut {
			t.Errorf("%s: cut %v, outside %q", body, got, out)
		}
	}
}

// TestOwnMethodIsNotAnothersCode: a method that writes what its receiver's own
// method returns runs no code of others, unlike one that calls an interface.
func TestOwnMethodIsNotAnothersCode(t *testing.T) {
	_, tr := translateSrcWithTranslator(t, `package p

type Part interface{ list() []int }

type K struct {
	l []int
	p Part
}

func (k *K) part() []int   { return k.l }
func (k *K) fill(q []int)  { q[0] = 5 }
func (k *K) own()          { q := k.part(); q[0] = 5; k.fill(k.l) }
func (k *K) others()       { q := k.p.list(); q[0] = 5 }
`)
	for name, others := range map[string]bool{"own": false, "others": true} {
		o, _, _ := types.LookupFieldOrMethod(types.NewPointer(tr.ti.pkg.Scope().Lookup("K").Type()), true, tr.ti.pkg, name)
		if got := !tr.writeKindsVia(o.(*types.Func), -1, false, returned).none(); got != others {
			t.Errorf("%s: writes what code of others returns: %v", name, got)
		}
	}
}
