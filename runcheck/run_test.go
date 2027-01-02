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

// A parameter named like a word of Viper's has a second name, and where its
// address is taken a cell: its first value is no news after that.
func TestParameterRenamedTwice(t *testing.T) {
	p, err := Parse("field v: Int\nmethod one()\n{\n}\nmethod m(set_l: Int)\n{\n  var set_l_c: Ref\n  set_l_c := new(v)\n  set_l_c.v := set_l + 1\n  one()\n}\nmethod k(put: Int)\n{\n  var put_l: Int\n  put_l := put\n  one()\n}\n")
	if err != nil {
		t.Fatal(err)
	}
	snap := func(name string, n int64) *Snap {
		return &Snap{Objs: map[any]*Obj{}, Locals: map[string]Val{name: {K: KInt, T: gno.IntType, I: big.NewInt(n)}}, Globals: map[string]Val{},
			Twice: map[string]bool{}, At: map[string]Place{}, Static: map[string]any{}, Own: map[any]Place{}}
	}
	run := func(fn, name string) Result {
		in, after := snap(name, 3), snap(name, 4)
		one := &Kid{Fn: "one", Act: &Act{Fn: "one", In: after, Out: after, Done: true}, After: after}
		return Check(p, &Act{Fn: fn, Params: []string{name}, In: in, Out: after, Done: true, Kids: []*Kid{one}}, func(string, bool, *Clause) bool { return true })
	}
	if r := run("m", "set"); r.Found != nil {
		t.Errorf("a parameter in a cell: %+v", r.Found)
	}
	if r := run("k", "put"); r.Found == nil {
		t.Errorf("the VM has 4 and the translation 3, and nothing is reported: %+v", r)
	}
}
