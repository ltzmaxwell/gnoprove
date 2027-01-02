//go:build runcheck

package runcheck

import (
	"math/big"
	"testing"

	gno "github.com/gnolang/gno/gnovm/pkg/gnolang"
)

// A caller that gives one list as both parameters gives two whole tickets for
// it. No proof speaks of that call, so what it shows is no finding.
func TestOneListGivenTwice(t *testing.T) {
	p, err := Parse("field f: Ref\nfield v: Int\nmethod m(a: Ref, b: Ref)\n  requires acc(a.v) && acc(b.v)\n{\n  a.v := 1\n  b.v := 2\n  assert a.v == 1\n}\n")
	if err != nil {
		t.Fatal(err)
	}
	type T struct{ n int }
	run := func(a, b *T) Result {
		num := func(n int64) Val { return Val{K: KInt, T: gno.IntType, I: big.NewInt(n)} }
		ptr := func(x *T) Val { return Val{K: KPtr, T: &gno.PointerType{Elt: gno.IntType}, Id: x} }
		in := &Snap{Objs: map[any]*Obj{a: {F: []Val{num(0)}}, b: {F: []Val{num(0)}}},
			Locals: map[string]Val{"a": ptr(a), "b": ptr(b)}, Globals: map[string]Val{},
			Twice: map[string]bool{}, At: map[string]Place{}, Static: map[string]any{}, Own: map[any]Place{}}
		return Check(p, &Act{Fn: "m", Params: []string{"a", "b"}, In: in, Out: in, Done: true}, func(string, bool, *Clause) bool { return true })
	}
	x, y := &T{1}, &T{2}
	if r := run(x, x); r.Skipped == "" {
		t.Errorf("one object given twice: %+v, want the call left out", r)
	}
	if r := run(x, y); r.Skipped != "" {
		t.Errorf("two objects: %+v, want the call judged", r)
	}
}
