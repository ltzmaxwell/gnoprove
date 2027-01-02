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

// TestOwnerOfANewObject: an object the translation says is the package's own,
// and the VM made under another realm, is reported; the right owner is counted.
func TestOwnerOfANewObject(t *testing.T) {
	const own, other = "gno.land/r/demo/a", "gno.land/r/demo/b"
	p, err := Parse("// rlm(o): the realm o was allocated under (x); 1 is " + own + ".\nfunction rlm(o: Ref): Int\n// realm tags: 2 = " + other +
		"\nfield T_v: Int\nmethod m() returns (result: Ref)\n{\n  var n: Ref\n  n := new(T_v)\n  inhale rlm(n) == 1\n  n.T_v := 3\n  result := n\n}\n")
	if err != nil {
		t.Fatal(err)
	}
	if p.Realms[own] != 1 || p.Realms[other] != 2 {
		t.Fatalf("realms read from the comments: %v", p.Realms)
	}
	typ := &gno.StructType{Fields: []gno.FieldType{{Name: "v", Type: gno.IntType}}}
	run := func(realm string) Result {
		o := &gno.StructValue{}
		obj := Val{K: KStruct, T: typ, Id: o}
		out := &Snap{Objs: map[any]*Obj{o: {T: typ, F: []Val{{K: KInt, T: gno.IntType, I: big.NewInt(3)}}}, Place{"cell", 0}: {F: []Val{obj}}},
			Locals: map[string]Val{}, Globals: map[string]Val{}, Twice: map[string]bool{}, At: map[string]Place{}, Static: map[string]any{},
			Own: map[any]Place{o: {"cell", 0}}, Rlm: map[any]string{o: gno.PkgIDFromPkgPath(realm).String()}}
		in := &Snap{Objs: map[any]*Obj{}, Locals: map[string]Val{}, Globals: map[string]Val{}}
		res := Val{K: KPtr, T: &gno.PointerType{Elt: typ}, Id: Place{"cell", 0}}
		return Check(p, &Act{Fn: "m", In: in, Out: out, Done: true, Res: []Val{res}, ResT: []any{res.T}}, func(string, bool, *Clause) bool { return true })
	}
	if r := run(own); r.Found != nil || r.Unknown != "" || r.Checked == 0 {
		t.Errorf("its own object: %+v %+v", r, r.Found)
	}
	if r := run(other); r.Found == nil || r.Found.Point != "owner" {
		t.Errorf("an object of another realm, and nothing is reported: %+v", r)
	}
}
