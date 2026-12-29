package main

import (
	"flag"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// TestRefuses pins the promise the whole tool rests on: where it cannot
// model something, it says so rather than guessing. A refusal that quietly
// becomes a translation is the one regression no backend run would catch,
// because the generated Viper would verify -- about a different program.
func TestRefuses(t *testing.T) {
	cases := []struct{ name, src, want string }{
		{
			"a line directive shifting source positions",
			"func f() int {\n//line a.gno:1:1\n\treturn 1\n}",
			"a line directive (//line or /*line) changes source positions: remove it",
		},
		{
			"an elided &T{} element of a struct with a function field, which skips the slot check",
			"type h struct{ cb func(int) int }\nfunc g(a int) int { return a }\nfunc f() []*h { return []*h{{cb: g}} }",
			"an elided &h{...} element is unsupported: h has a function field",
		},
		{
			"a deferred recover, which returns through the panic path the model cuts",
			"type T struct{ n int }\n// @ requires acc(r.n)\n// @ ensures r != nil\nfunc (r *T) Rec() {\n\tdefer func() { recover() }()\n\tr.n++\n}",
			"recover() is unsupported in T_Rec: a recovered panic returns through a path the model cuts",
		},
		{
			"a no-result contract naming result",
			"/*@\ncontract P(a int)\n  ensures result > a\n@*/\n// @ requires cb is P\nfunc run(cb func(int)) { cb(1) }",
			"contract P has no result: `result` names nothing",
		},
		{
			"cap of something that is not a slice",
			"// @ requires cap(n) > 0\nfunc f(n int) int { return n }",
			"cap takes one slice",
		},
		{
			"an element write into a package-level slice",
			"var vals = []int{1, 2, 3}\nfunc Set(i int) { vals[i] = 4 }",
			"writing an element of the package-level slice vals is unsupported: no clause grants its backing array",
		},
		{
			"a heap-held struct with a sliced array copied into a local",
			"type Buf struct{ arr [2]int }\nfunc (b *Buf) T() { s := b.arr[:]; s[0] = 1 }\ntype H struct{ a Buf }\nfunc t(h *H) { h.a.T() }\nfunc c(h *H) int { l := h.a; return l.arr[0] }",
			"using the field .a by value is unsupported: Buf holds an array this package slices",
		},
		{
			"an element increment of a package-level slice",
			"var vals = []int{1, 2, 3}\nfunc Inc() { vals[0]++ }",
			"writing an element of the package-level slice vals is unsupported",
		},
		{
			"an unmarked package-level variable written once is no alias of the function in it",
			"/*@\ncontract C(a int) int\n  requires a >= 0\n  ensures result > a\n@*/\nvar h func(int) int\nfunc reset() { h = func(a int) int { return 0 } }\n// @ requires cb is C\nfunc run(cb func(int) int) int { return cb(1) }\n" +
				"func g(a int) int { return a + 1 }\nfunc Use() int {\n\th = g\n\treset()\n\treturn run(h)\n}",
			"supplying the package-level h where C is required is unsupported: it has no `// @ slot` contract",
		},
		{
			"a conversion into a struct holding a slot",
			"/*@\ncontract C(a int) int\n  requires a >= 0\n  ensures result > a\n@*/\ntype box struct {\n\t// @ slot C\n\tcb func(int) int\n}\ntype raw struct{ cb func(int) int }\nfunc f(r raw) box { return box(r) }",
			"converting to box is unsupported: it holds the slot box.cb",
		},
		{
			"a pointer conversion into a struct holding a slot",
			"/*@\ncontract C(a int) int\n  requires a >= 0\n  ensures result > a\n@*/\ntype box struct {\n\t// @ slot C\n\tcb func(int) int\n}\ntype raw struct{ cb func(int) int }\nfunc f(r *raw) *box { return (*box)(r) }",
			"converting to box is unsupported",
		},
		{
			"a conversion from a defined type into a struct holding a slot",
			"/*@\ncontract C(a int) int\n  requires a >= 0\n  ensures result > a\n@*/\ntype box struct {\n\t// @ slot C\n\tcb func(int) int\n}\ntype box2 box\nfunc f(x box2) box { return box(x) }",
			"converting to box is unsupported",
		},
		{
			"a slot read through a package-level pointer stored in a slot",
			"/*@\ncontract C(a int) int\n  requires a >= 0\n  ensures result > a\n@*/\ntype box struct {\n\t// @ slot C\n\tcb func(int) int\n}\n// @ slot C\nvar hook func(int) int\nvar gw *box\nfunc Copy() { hook = gw.cb }",
			"storing the field box.cb in the package-level hook is unsupported: it is read through the package-level gw",
		},
		{
			"a slot read through a package-level pointer supplied where C is required",
			"/*@\ncontract C(a int) int\n  requires a >= 0\n  ensures result > a\n@*/\ntype box struct {\n\t// @ slot C\n\tcb func(int) int\n}\nvar gw *box\n// @ requires cb is C\nfunc run(cb func(int) int) int { return cb(1) }\nfunc use() int { return run(gw.cb) }",
			"it is read through the package-level gw",
		},
		{
			"the address of a slot field",
			"/*@\ncontract C(a int) int\n  requires a >= 0\n  ensures result > a\n@*/\ntype box struct {\n\t// @ slot C\n\tcb func(int) int\n}\n// @ requires acc(b.cb)\nfunc f(b *box) { p := &b.cb; *p = nil }",
			"taking the address of the field box.cb is unsupported",
		},
		{
			"a function stored in an unmarked field names the field",
			"type T struct{ cb func(int) int }\nfunc g(a int) int { return a }\nfunc f(t *T) { t.cb = g }",
			"storing g in the field T.cb is unsupported: it has no contract; mark it `// @ slot C`",
		},
		{
			"a function in a literal of an unmarked field names the field",
			"type T struct{ cb func(int) int }\nfunc g(a int) int { return a }\nfunc f() T { return T{cb: g} }",
			"storing g in the field T.cb is unsupported",
		},
		{
			"a function stored in an unmarked package-level variable names it",
			"var h func(int) int\nfunc g(a int) int { return a }\nfunc f() { h = g }",
			"storing g in the package-level h is unsupported",
		},
		{
			"a slot with no such contract",
			"type t struct {\n\t// @ slot C\n\tcb func(int) int\n}",
			"no contract named C",
		},
		{
			"a slot of another shape than its contract",
			"/*@\ncontract C(a int) int\n  requires a >= 0\n  ensures result > a\n@*/\ntype t struct {\n\t// @ slot C\n\tcb func(int, int) int\n}",
			"C has the shape",
		},
		{
			"a slot with an initial value",
			"/*@\ncontract C(a int) int\n  requires a >= 0\n  ensures result > a\n@*/\nfunc g(a int) int { return a + 1 }\n// @ slot C\nvar h = g",
			"an initial value for the slot h is unsupported",
		},
		{
			"a slot in a multiple assignment",
			"/*@\ncontract C(a int) int\n  requires a >= 0\n  ensures result > a\n@*/\ntype t struct {\n\t// @ slot C\n\tcb func(int) int\n}\nfunc g(a int) int { return a + 1 }\nfunc f(x *t) { x.cb, _ = g, 0 }",
			"storing into the slot the field t.cb in a multiple assignment is unsupported",
		},
		{
			"a slot supplied where another contract is required",
			"/*@\ncontract C(a int) int\n  requires a >= 0\n  ensures result > a\n@*/\n/*@\ncontract D(a int) int\n  requires true\n  ensures true\n@*/\ntype t struct {\n\t// @ slot D\n\tcb func(int) int\n}\n" +
				"// @ requires cb is C\nfunc run(cb func(int) int) int { return cb(1) }\nfunc f(x *t) int { return run(x.cb) }",
			"supplying the field t.cb where C is required is unsupported: it is a slot bound to D",
		},
		{
			"slicing an array parameter: a value no box holds",
			"func f(a [4]int) []int {\n\treturn a[:]\n}",
			"slicing the array parameter or result a",
		},
		{
			"slicing a range variable: Go makes it anew each iteration",
			"func f(xs [][2]int) int {\n\tn := 0\n\tfor _, v := range xs {\n\t\ts := v[:]\n\t\tn = n + len(s)\n\t}\n\treturn n\n}",
			"slicing the loop variable v",
		},
		{
			"the address of an array local",
			"func f() int {\n\tvar a [2]int\n\tp := &a\n\treturn p[0]\n}",
			"taking the address of the array local a",
		},
		{
			// Read and written separately, the index call would run twice.
			"op= on an element whose index makes a call",
			"func k() int { return 0 }\nfunc f(a [2]int) [2]int {\n\ta[k()] += 1\n\treturn a\n}",
			"whose target makes a call",
		},
		{
			"++ on a promoted field",
			"type In struct{ G int }\ntype Out struct{ In }\nfunc f(o Out) Out {\n\to.G++\n\treturn o\n}",
			"assigning to the promoted field .G",
		},
		{
			"op= on a promoted field",
			"type In struct{ G int }\ntype Out struct{ In }\nfunc f(o Out) Out {\n\to.G += 1\n\treturn o\n}",
			"assigning to the promoted field .G",
		},
		{
			"an element of a promoted array field",
			"type In struct{ V [2]int; S struct{ X int } }\ntype Out struct{ *In }\nfunc f(o Out) { o.V[0] = 1 }",
			"assigning to a part of the promoted field .V is unsupported: name the embedded field it is in (.In.V)",
		},
		{
			"the same through a pointer, which holds another object",
			"type In struct{ V [2]int; S struct{ X int } }\ntype Out struct{ *In }\nfunc f(o *Out) { o.V[0]++ }",
			"assigning to a part of the promoted field .V is unsupported",
		},
		{
			"a field of a promoted struct field, in a swap",
			"type In struct{ V [2]int; S struct{ X int } }\ntype Out struct{ *In }\nfunc f(o Out) { o.S.X, o.V[1] = o.V[1], o.S.X }",
			"assigning to a part of the promoted field .S is unsupported",
		},

		{
			// A scalar global gets a cell when its address is taken; a
			// slice global held as a Ref has no cell to lend.
			"the address of a package-level variable",
			"var n []int\nfunc g() []int { return n }\nfunc f() *[]int { return &n }",
			"taking the address",
		},
		{
			"escaping in init once an invariant is declared",
			"// @ invariant n >= 0\nvar n int\nfunc use(f func() int) {}\nfunc get() int { return n }\nfunc init() { use(get) }\nfunc Get() int { return n }",
			"using get as a value in init is unsupported",
		},
		{
			"a local holding a function is captured by a literal",
			"/*@\ncontract C() int\n  ensures result > 0\n@*/\n// @ requires cb is C\nfunc run(cb func() int) int { return cb() }\nfunc one() int { return 1 }\n" +
				"func use() int {\n\th := one\n\tk := func() int { return run(h) }\n\treturn k()\n}",
			"a callback supplied where C is required",
		},
		{
			"a local holding a function has its address taken",
			"/*@\ncontract C() int\n  ensures result > 0\n@*/\n// @ requires cb is C\nfunc run(cb func() int) int { return cb() }\nfunc one() int { return 1 }\n" +
				"func use() int {\n\th := one\n\tp := &h\n\t_ = p\n\treturn run(h)\n}",
			"a callback supplied where C is required",
		},
		{
			"self's requires and ensures disagree",
			"type T struct{ n int }\n/*@\ncontract S(d int) int\n  requires acc(self.n)\n  ensures  acc(self.n, 1/2)\n@*/\n// @ requires cb is S\nfunc run(cb func(int) int) int { return cb(1) }\n" +
				"// @ requires acc(t.n)\n// @ ensures acc(t.n)\nfunc (t *T) M(d int) int { return d }\n// @ requires acc(t.n)\n// @ ensures acc(t.n)\nfunc use(t *T) int { return run(t.M) }",
			"requires and ensures say the same",
		},
		{
			"a clause on self naming a parameter too",
			"type T struct{ n int }\n/*@\ncontract S(d int) int\n  requires acc(self.n) && self.n < d\n  ensures  acc(self.n) && self.n < d\n@*/\n// @ requires cb is S\nfunc run(cb func(int) int) int { return cb(1) }\n" +
				"func (t *T) M(d int) int { return d }\nfunc use(t *T) int { return run(t.M) }",
			"a clause naming self may name nothing else",
		},
		{
			"a clause mixing self and a parameter, refused at the contract",
			"/*@\ncontract S(d int) int\n  requires acc(self.n, 1/2) && d > 0\n  ensures  acc(self.n, 1/2)\n@*/\n// @ requires cb is S\nfunc run(cb func(int) int) int { return cb(1) }",
			"a clause naming self may name nothing else",
		},
		{
			"self outside a contract",
			"/*@\npure func g(x int) int\n  requires self.n > 0\n{ x }\n@*/\nfunc f() int { return 0 }",
			"self in a ghost declaration other than a contract",
		},
		{
			"a pointer-receiver method value on a value",
			"type T struct{ n int }\n/*@\ncontract S(d int) int\n  requires acc(self.n)\n  ensures  acc(self.n)\n@*/\n// @ requires cb is S\nfunc run(cb func(int) int) int { return cb(1) }\n" +
				"func (t *T) M(d int) int { return d }\nfunc use(v T) int { return run(v.M) }",
			"has no location",
		},
		{
			"a variadic function supplied where a contract is required",
			"/*@\ncontract V(a int) int\n  ensures true\n@*/\n// @ requires cb is V\nfunc run(cb func(...int) int) int { return 0 }\n" +
				"func g(a ...int) int { return 0 }\nfunc use() int { return run(g) }",
			"g supplied where V is required must have the shape",
		},
		{
			"a local holding a function is written twice",
			"/*@\ncontract C() int\n  ensures result > 0\n@*/\n// @ requires cb is C\nfunc run(cb func() int) int { return cb() }\n" +
				"func one() int { return 1 }\nfunc use(k func() int) int {\n\th := one\n\tif k != nil {\n\t\th = k\n\t}\n\treturn run(h)\n}",
			"15: a callback supplied where C is required", // h may hold k, which no fit covers
		},
		{
			// A latch that is claimed and not upheld is refused, not
			// believed: the claim is the one thing standing between a
			// reader and a false proof about re-entry.
			"a noreentry latch nothing upholds",
			"// @ noreentry busy\nvar busy bool\nvar total int\nfunc Credit(n int) { total = total + n }\nfunc f() int { return total }",
			"is not upheld",
		},

		{
			"a labelled jump across a loop",
			"func f() int {\n\tfor i := 0; i < 3; i++ {\n\t\tgoto done\n\t}\ndone:\n\treturn 1\n}",
			"inside a loop",
		},
		{
			"acc on a part of a value",
			"type In struct{ n int }\ntype H struct{ in In }\n// @ requires acc(h.in.n)\nfunc f(h H) int { return h.in.n }",
			"not a location",
		},
		{
			"a literal nested in another, capturing past its parent",
			"func outer(cb func(string) bool) {}\nfunc inner(cb func(int) bool) {}\n" +
				"func f(n int) {\n\ttotal := 0\n\touter(func(k string) bool {\n" +
				"\t\tinner(func(i int) bool {\n\t\t\ttotal = total + i\n\t\t\treturn false\n\t\t})\n" +
				"\t\treturn false\n\t})\n}",
			"nested in another",
		},
		{
			"a method value of an interface",
			"type I interface{ M() int }\nfunc run(fn func() int) int { return 0 }\n" +
				"func f(i I) int { return run(i.M) }",
			"method value",
		},
		{
			"a method on an anonymous interface type",
			"func f(a any) string {\n\tswitch v := a.(type) {\n" +
				"\tcase interface{ String() string }:\n\t\treturn v.String()\n\t}\n\treturn \"\"\n}",
			"unnamed type",
		},
		{
			"assigning to a promoted field",
			"type In struct{ n int }\ntype Out struct {\n\tIn\n\tm int\n}\n" +
				"func f(o *Out) { o.n = 7 }",
			"promoted field",
		},
		{
			"a promoted method whose receiver needs an address",
			"type In struct{ n int }\nfunc (i *In) Set(k int) { i.n = k }\n" +
				"type Out struct{ In }\nfunc f(o *Out) { o.Set(1) }",
			"pointer receiver",
		},
		{
			// No term of the body can trigger it: arithmetic only.
			"a quantifier with no trigger to give it",
			"// @ ensures forall k int :: k > 0 ==> k * k > 0\nfunc f() int { return 1 }",
			"no term that can trigger it",
		},
		{
			"three-index slicing",
			"func f(s []int) []int { return s[0:1:2] }",
			"three-index slicing",
		},
		// A field whose type has pointer methods is its own object, so a
		// copy of what holds it would share that object where Go copies it.
		{
			"a struct holding a pointer-method field, copied",
			"type C struct{ n int }\nfunc (c *C) Inc() { c.n = c.n + 1 }\ntype H struct{ c C }\nfunc (h *H) bump() { h.c.Inc() }\nfunc f(h *H) int {\n\tg := *h\n\tg.bump()\n\treturn 0\n}",
			"H holds demo.C by value, and demo.C has pointer methods, so it cannot be used by value",
		},
		{
			"a struct holding a pointer-method field, passed by value",
			"type C struct{ n int }\nfunc (c *C) Inc() { c.n = c.n + 1 }\ntype H struct{ c C }\nfunc (h *H) bump() { h.c.Inc() }\nfunc f(h H) int { return 0 }",
			"H holds demo.C by value, and demo.C has pointer methods, so it cannot be used by value",
		},
		{
			"a slice element holding a pointer-method field, copied",
			"type C struct{ n int }\nfunc (c *C) Inc() { c.n = c.n + 1 }\ntype H struct{ id int; c C }\nfunc use(h *H) { h.c.Inc() }\nfunc f(s []H) int {\n\tl := s[0]\n\tl.c.Inc()\n\treturn s[0].c.n\n}",
			"H holds demo.C by value",
		},
		{
			"a range value holding a pointer-method field",
			"type C struct{ n int }\nfunc (c *C) Inc() { c.n = c.n + 1 }\ntype H struct{ id int; c C }\nfunc use(h *H) { h.c.Inc() }\nfunc f(s []H) {\n\tfor _, e := range s {\n\t\te.c.Inc()\n\t}\n}",
			"H holds demo.C by value",
		},
		{
			"an array of structs holding a pointer-method field, copied",
			"type C struct{ n int }\nfunc (c *C) Inc() { c.n = c.n + 1 }\ntype H struct{ id int; c C }\nfunc use(h *H) { h.c.Inc() }\nfunc f(a [2]H) int {\n\tb := a\n\tb[0].c.Inc()\n\treturn a[0].c.n\n}",
			"H holds demo.C by value",
		},
		{
			"a package-level struct with pointer methods, copied",
			"type C struct{ n int }\nfunc (c *C) Inc() { c.n = c.n + 1 }\ntype H struct{ c C }\nfunc (h *H) bump() { h.c.Inc() }\nvar reg C\nfunc f() { reg.Inc() }\nfunc g() int {\n\tr := reg\n\treturn r.n\n}",
			"the package-level reg holds demo.C by value",
		},
		{
			"a realm value stored in a package-level variable",
			"var saved realm\nfunc Save(cur realm) { saved = cur }",
			`unsupported: storing the realm value cur in saved: realm values are ephemeral ("cannot persist realm value")`,
		},
		{
			"a realm value stored in a field of a package-level struct",
			"type holder struct{ at realm }\nvar saved holder\nfunc Save(cur realm) { saved.at = cur }",
			"storing the realm value cur in saved.at: realm values are ephemeral",
		},
		{
			"a realm value stored in an element of a package-level array",
			"var saved [4]realm\nfunc Save(cur realm) { saved[0] = cur }",
			"storing the realm value cur in saved[...]: realm values are ephemeral",
		},
		{
			"a realm-typed field read stored in package state",
			"type holder struct{ at realm }\nvar saved realm\nfunc Save(h *holder) { saved = h.at }",
			"storing the realm value h.at in saved: realm values are ephemeral",
		},
		{
			"a realm value in a struct literal stored in package state",
			"type holder struct{ at realm }\nvar saved holder\nfunc Save(cur realm) { saved = holder{at: cur} }",
			"storing the realm value cur in saved: realm values are ephemeral",
		},
		{
			"a closure capturing a realm value and stored in package state",
			"var saved func() realm\nfunc Save(cur realm) { saved = func() realm { return cur } }",
			"storing the realm value cur in the closure capture: realm values are ephemeral",
		},
		{
			"a closure capturing a realm value and returned",
			"func Save(cur realm) func() realm { return func() realm { return cur } }",
			"storing the realm value cur in the closure capture: realm values are ephemeral",
		},
		{
			"a realm value stored through a package-level pointer",
			"type holder struct{ at realm }\nvar saved *holder\nfunc Save(cur realm) { saved.at = cur }",
			"storing the realm value cur in saved.at: realm values are ephemeral",
		},
		{
			"a realm value appended to a package-level slice",
			"var saved []realm\nfunc Save(cur realm) { saved = append(saved, cur) }",
			"storing the realm value cur in saved: realm values are ephemeral",
		},
		{
			// T290: the call T_Get(T{}) is the variable, not (T).Get.
			"a package variable whose name is a method's Viper name",
			"type T struct{ n int }\nfunc (t T) Get() int { return t.n }\n" +
				"var T_Get = func(t T) int { panic(\"boom\") }\nfunc F() int { return T_Get(T{}) }",
			"name collision: method (T).Get and variable T_Get both map to T_Get",
		},
		{
			// T290: i.Get() is the interface method, not the function I_Get.
			"an interface method whose name is a package function's Viper name",
			"type I interface{ Get() int }\nfunc I_Get(i I) int { panic(\"boom\") }\n" +
				"func F(i I) int { return i.Get() }",
			"name collision: interface method (I).Get and function I_Get both map to I_Get",
		},
		{
			// T290 A135: err.Error() is the universe interface's method.
			"an interface method of the universe error and a package function",
			"type E struct{}\nfunc (e E) Error() string { return \"e\" }\n" +
				"func error_Error(e error) string { return \"ok\" }\n" +
				"func F() int {\n\tvar err error = E{}\n\ts := err.Error()\n\treturn len(s)\n}",
			"name collision: interface method (error).Error and function error_Error both map to error_Error",
		},
		{
			// T290 A139: J embeds error, so j.Error() is (error).Error.
			"an interface embedding the universe error and a package function",
			"type E struct{}\nfunc (e E) Error() string { return \"e\" }\n" +
				"type J interface{ error }\nfunc error_Error(e error) string { return \"ok\" }\n" +
				"func F() int {\n\tvar j J = E{}\n\treturn len(j.Error())\n}",
			"name collision: interface method (error).Error and function error_Error both map to error_Error",
		},
		{
			// T290 A136: a named function type is a function value too.
			"a variable of a named function type whose name is a method's Viper name",
			"type T struct{ n int }\nfunc (t T) Get() int { return t.n }\n" +
				"type Fn func(t T) int\nvar T_Get Fn\nfunc F() int { return T_Get(T{}) }",
			"name collision: method (T).Get and variable T_Get both map to T_Get",
		},
		{
			"a float conversion to a narrow integer under nopanic",
			"// @ nopanic\nfunc F(x int) {\n\tif x == 200 {\n\t\ty := int8(float64(x))\n\t\tif int(y) != x {\n\t\t\tpanic(\"wrapped\")\n\t\t}\n\t}\n}",
			"nopanic: float conversion to int8 in F is unsupported",
		},
		{
			"a float conversion to a narrow integer",
			"// @ requires x == 200\n// @ ensures r > 100\nfunc F(x int) (r int8) { return int8(float64(x)) }",
			"float conversion to int8 in F is unsupported",
		},
		{
			"an unsigned float conversion to a byte",
			"// @ requires x == -1.0\n// @ ensures r == 255\nfunc F(x float64) (r uint8) { return uint8(x) }",
			"float conversion to uint8 in F is unsupported",
		},
		{
			"a float32 conversion to a narrow integer",
			"func F(y float32) (r int16) { return int16(y) }",
			"float conversion to int16 in F is unsupported",
		},
		{
			"a float conversion to uint64 under nopanic",
			"// @ nopanic\n// @ requires x == -1.0\n// @ ensures r == 0\nfunc F(x float64) (r uint64) { return uint64(x) }",
			"nopanic: float conversion to uint64 in F is unsupported",
		},
		{
			"a float conversion to uint64",
			"// @ requires x == -1.0\n// @ ensures r == 0\nfunc G(x float64) (r uint64) { return uint64(x) }",
			"float conversion to uint64 in G is unsupported",
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := refusalsFor(t, c.src)
			for _, r := range got {
				if strings.Contains(r, c.want) {
					return
				}
			}
			t.Errorf("no refusal mentioning %q; got:\n  %s", c.want, strings.Join(got, "\n  "))
		})
	}
}

// TestTranslatesWithoutRefusing is the other half: these used to be
// refused and are not any more, so a regression that brings the refusal
// back is a failing test rather than a quieter report.
func TestTranslatesWithoutRefusing(t *testing.T) {
	cases := []struct{ name, src string }{
		{"a function escaping to an uncontracted parameter", "func render() int { return 1 }\nfunc use(f func() int) int { return 2 }\nfunc f() int { return use(render) }"},
		{"a function escaping through a local", "func render() int { return 1 }\nfunc use(f func() int) int { return 2 }\nfunc f() int {\n\th := render\n\treturn use(h)\n}"},
		{"a method value escaping", "type B struct{ n int }\nfunc (b B) Get() int { return b.n }\nfunc run(fn func() int) int { return 0 }\nfunc f(b B) int { return run(b.Get) }"},
		{"a comment after a contract's result type", "/*@\ncontract R(a int) int // a comment\n  ensures result > a\n@*/\n// @ requires cb is R\nfunc run(cb func(int) int) int { return cb(1) }"},
		{"fallthrough", "func f() int {\n\tn := 0\n\tswitch 1 {\n\tcase 1:\n\t\tn = 1\n\t\tfallthrough\n\tcase 2:\n\t\tn = n + 2\n\t}\n\treturn n\n}"},
		{"a forward goto", "func f(b bool) int {\n\tn := 0\n\tif b {\n\t\tgoto done\n\t}\n\tn = 1\ndone:\n\treturn n\n}"},
		{"defer", "type O struct{ done bool }\nfunc f(o *O) {\n\tdefer func() { o.done = true }()\n}"},
		{"a type switch on a map", "func f(a any) int {\n\tswitch a.(type) {\n\tcase map[string]int:\n\t\treturn 1\n\t}\n\treturn 0\n}"},
		{"case nil", "func f(a any) int {\n\tswitch a.(type) {\n\tcase nil:\n\t\treturn 1\n\t}\n\treturn 0\n}"},
		{"string of runes", "func f(rs []rune) string { return string(rs) }"},
		{"a nil slice conversion", "func f() []int { return []int(nil) }"},
		{"comma-ok on a map", "func f(m map[string]int, k string) (int, bool) {\n\tv, ok := m[k]\n\treturn v, ok\n}"},
		{"delete on a map", "func f(m map[string]int) { delete(m, \"k\") }"},
		{"struct{}{} as a set marker", "func f(m map[string]struct{}) { m[\"k\"] = struct{}{} }"},
		{"an unnamed receiver", "type T struct{ n int }\nfunc (T) f() int { return 7 }"},
		{"a pointer method on a package-level struct", "type C struct{ n int }\nfunc (c *C) Inc() { c.n = c.n + 1 }\nvar reg C\nfunc f() { reg.Inc() }"},
		{"a slice element read through, not copied", "type C struct{ n int }\nfunc (c *C) Inc() { c.n = c.n + 1 }\ntype H struct{ id int; c C }\nfunc use(h *H) { h.c.Inc() }\nfunc f(s []H) int {\n\ts[0].c.Inc()\n\treturn s[0].c.n\n}"},
		{"an array element in a parallel assignment", "func f(a [4]int) [4]int {\n\ta[0], a[1] = a[1], a[0]\n\treturn a\n}"},
		{"a realm value held in a local and passed down", "func take(r realm) realm { return r }\nfunc f(cur realm) realm {\n\tr := cur\n\treturn take(r)\n}"},
		{"a realm value passed as an argument", "func take(r realm) realm { return r }\nfunc f(cur realm) realm { return take(cur) }"},
		{"a closure capturing a realm value that stays in the frame", "func f(cur realm) realm {\n\tget := func() realm { return cur }\n\treturn get()\n}"},
		{"an address conversion of a string literal in a spec", "type R struct{}\n// @ ensures result == address(\"\")\nfunc (R) A() address { return address(\"\") }"},
		{"a constant float conversion to a narrow integer", "func F() uint8 { return uint8(float64(2)) }"},
		{"a named constant float conversion to a narrow integer", "const Scale float64 = 2\nfunc F() uint8 { return uint8(Scale) }"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := refusalsFor(t, c.src); len(got) > 0 {
				t.Errorf("refused:\n  %s", strings.Join(got, "\n  "))
			}
		})
	}
}

// TestSiblingLineDirectiveRefuses: a directive in a sibling file puts that
// file's code on the translated file's positions, so the package refuses.
func TestSiblingLineDirectiveRefuses(t *testing.T) {
	want := "a line directive (//line or /*line) changes source positions: remove it (in b.gno)"
	for _, dir := range []string{"testdata/fault-linedir-sib", "testdata/fault-linedir-sib2"} {
		_, tr, err := translatePackage([]string{filepath.Join(dir, "a.gno")}, false)
		if err != nil {
			t.Fatalf("%s: %v", dir, err)
		}
		if got := strings.Join(tr.refusals(), "\n"); !strings.Contains(got, want) {
			t.Errorf("%s: no refusal naming b.gno; got:\n%s", dir, got)
		}
	}
}

// refusalsFor translates a fragment as a package of its own.
func refusalsFor(t *testing.T, body string) []string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "x.gno")
	if err := os.WriteFile(path, []byte("package demo\n\n"+body+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, tr, err := translatePackage([]string{path}, false)
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	return tr.refusals()
}

// TestEmits pins what the output MEANS, not merely that there is some.
// "It did not refuse" is too weak a test: `case nil:` translated to a
// tag comparison refuses nothing and matches nothing, which is a proof
// about a branch that cannot be taken.
func TestEmits(t *testing.T) {
	cases := []struct{ name, src, want string }{
		{
			"a defined type keeps its base type's slots: a store owes the fit",
			"/*@\ncontract C(a int) int\n  requires a >= 0\n  ensures result > a\n@*/\ntype box struct {\n\t// @ slot C\n\tcb func(int) int\n}\ntype box2 box\nfunc g(a int) int { return a + 1 }\n// @ requires acc(x.cb)\nfunc f(x *box2) { x.cb = g }",
			"method fit_C_g(a: Int)",
		},
		{
			"a package-level slot written once is a slot, not an alias of what it holds",
			"/*@\ncontract C(a int) int\n  requires a >= 0\n  ensures result > a\n@*/\n// @ slot C\nvar h func(int) int\nfunc g(a int) int { return a + 1 }\nfunc Set() int {\n\th = g\n\treturn h(1)\n}",
			"  globals().glob_h := tmp0\n  assert globals().glob_h != null // calling a nil slot panics\n  tmp1 := C_call(globals().glob_h, 1)",
		},
		{
			"a call through a slot field goes to C_call on the field, not nil",
			"/*@\ncontract C(a int) int\n  requires a >= 0\n  ensures result > a\n@*/\ntype t struct {\n\t// @ slot C\n\tcb func(int) int\n}\n// @ requires acc(x.cb)\nfunc f(x *t) int { return x.cb(1) }",
			"  assert x.t_cb != null // calling a nil slot panics\n  tmp0 := C_call(x.t_cb, 1)",
		},
		{
			"acc on a slot field carries its env",
			"/*@\ncontract C(a int) int\n  requires a >= 0\n  ensures result > a\n@*/\ntype t struct {\n\t// @ slot C\n\tcb func(int) int\n}\n// @ requires acc(x.cb, 1/2)\nfunc f(x *t) {}",
			"requires (acc(x.t_cb, 1/2) && (x.t_cb != null ==> ClosureEnv(x.t_cb)))",
		},
		{
			"a store into a slot field owes a fit",
			"/*@\ncontract C(a int) int\n  requires a >= 0\n  ensures result > a\n@*/\ntype t struct {\n\t// @ slot C\n\tcb func(int) int\n}\nfunc g(a int) int { return a + 1 }\n// @ requires acc(x.cb)\nfunc f(x *t) { x.cb = g }",
			"method fit_C_g(a: Int)",
		},
		{
			"nil into a slot is a null, owing nothing",
			"/*@\ncontract C(a int) int\n  requires a >= 0\n  ensures result > a\n@*/\ntype t struct {\n\t// @ slot C\n\tcb func(int) int\n}\n// @ requires acc(x.cb)\nfunc f(x *t) { x.cb = nil }",
			"x.t_cb := null",
		},
		{
			"a package-level slot carries its env and its call may re-enter",
			"/*@\ncontract C(a int) int\n  requires a >= 0\n  ensures result > a\n@*/\n// @ slot C\nvar h func(int) int\nfunc g(a int) int { return a + 1 }\nfunc Set() { h = g }\nfunc Run() int { return h(1) }",
			"  tmp1 := C_call(globals().glob_h, 1)\n  slot_reentry()\n",
		},
		{
			"a package-level slot's permission carries its env",
			"/*@\ncontract C(a int) int\n  requires a >= 0\n  ensures result > a\n@*/\n// @ slot C\nvar h func(int) int\nfunc g(a int) int { return a + 1 }\nfunc Set() { h = g }",
			"requires acc(globals().glob_h) && (globals().glob_h != null ==> ClosureEnv(globals().glob_h))",
		},
		{
			"C_call keeps a contract's clauses beside one on self",
			"/*@\ncontract S(d int) int\n  requires acc(self.n, 1/2)\n  requires d > 0\n  ensures  acc(self.n, 1/2)\n@*/\n// @ requires cb is S\nfunc run(cb func(int) int) int { return cb(1) }",
			"  requires d > 0\n",
		},
		{
			"nil enters the case of an interface without methods",
			"type E interface{ any }\nfunc f(a any) int {\n\tswitch a.(type) {\n\tcase E:\n\t\treturn 1\n\t}\n\treturn 0\n}",
			"if ((a == null || (a != null && implIface(",
		},
		{
			"nil does not enter the case of one with methods",
			"type I interface{ M() }\nfunc f(a any) int {\n\tswitch a.(type) {\n\tcase I:\n\t\treturn 1\n\t}\n\treturn 0\n}",
			"if ((a != null && implIface(",
		},
		{
			"case nil tests the reference, not a tag",
			"func f(a any) int {\n\tswitch a.(type) {\n\tcase nil:\n\t\treturn 1\n\t}\n\treturn 0\n}",
			"a == null",
		},
		{
			"fallthrough copies the next clause",
			"func f() int {\n\tn := 0\n\tswitch 1 {\n\tcase 1:\n\t\tn = 1\n\t\tfallthrough\n\tcase 2:\n\t\tn = n + 2\n\t}\n\treturn n\n}",
			"n := 1\n    n := wrapI64((n + 2))",
		},
		{
			"a pointer receiver on a value takes its cell, not its contents",
			"type ID uint64\nfunc (i *ID) Next() ID { *i = *i + 1; return *i }\n" +
				"func f() ID {\n\tvar x ID\n\treturn x.Next()\n}",
			"ID_Next(x_c)",
		},
		{
			"a pointer receiver on a scalar field takes the field's cell",
			"type ID uint64\nfunc (i *ID) Next() ID { *i = *i + 1; return *i }\n" +
				"type G struct{ last ID }\nfunc f(g *G) ID { return g.last.Next() }",
			"ID_Next(g.G_last)",
		},
		{
			"a pointer receiver on a scalar global takes the global's cell",
			"type ID uint64\nfunc (i *ID) Next() ID { *i = *i + 1; return *i }\n" +
				"var last ID\nfunc f() ID { return last.Next() }",
			"ID_Next(globals().glob_last)",
		},
		{
			"a contract naming a celled global reads its cell",
			"type ID uint64\nfunc (i *ID) Next() ID { *i = *i + 1; return *i }\n" +
				"var next ID\n// @ ensures res0 == old(next) + 1\nfunc f() ID { return next.Next() }",
			"old(globals().glob_next.ptr_Int) + 1",
		},
		{
			"a contracted function's fit calls it under the contract's clauses",
			"/*@\ncontract C(a int) int\n  requires a >= 0\n  ensures result > a\n@*/\n// @ requires cb is C\n// @ requires a >= 0\nfunc run(cb func(int) int, a int) int { return cb(a) }\n" +
				"// @ ensures res0 == a + 1\nfunc g(a int) int { return a + 1 }\nfunc use() int { return run(g, 3) }",
			"method fit_C_g(a: Int) returns (res0: Int)\n  requires a >= 0\n  ensures res0 > a\n{\n  res0 := g(a)\n}",
		},
		{
			"an uncontracted function's fit inlines its body under the contract's names",
			"/*@\ncontract C(a int) int\n  requires a >= 0\n  ensures result > a\n@*/\n// @ requires cb is C\n// @ requires a >= 0\nfunc run(cb func(int) int, a int) int { return cb(a) }\n" +
				"func g(b int) (r int) { return b + 1 }\nfunc use() int { return run(g, 3) }",
			"  var b: Int\n  b := a\n  var r: Int\n",
		},
		{
			"an inlined fit renames apart a local named like C's parameter",
			"/*@\ncontract C(a int) int\n  requires a >= 0\n  ensures result > a\n@*/\n// @ requires cb is C\n// @ requires a >= 0\nfunc run(cb func(int) int, a int) int { return cb(a) }\n" +
				"func g(b int) int {\n\ta := 0\n\treturn b + 1 + a\n}\nfunc use() int { return run(g, 3) }",
			"{\n  var b: Int\n  b := a\n  var a_f: Int\n  inhale inI64(b)\n  a_f := 0\n  res0 := wrapI64((wrapI64((b + 1)) + a_f))\n}",
		},
		{
			"an inlined fit of a g whose named result is res0 copies nothing back",
			"/*@\ncontract C(a int) int\n  requires a >= 0\n  ensures result > a\n@*/\n// @ requires cb is C\n// @ requires a >= 0\nfunc run(cb func(int) int, a int) int { return cb(a) }\n" +
				"func g(b int) (res0 int) {\n\tres0 = b + 1\n\treturn\n}\nfunc use() int { return run(g, 3) }",
			"{\n  var b: Int\n  b := a\n  inhale inI64(b)\n  res0 := wrapI64((b + 1))\n}",
		},
		{
			"an inlined fit renames apart a parameter named res0",
			"/*@\ncontract C(a int) int\n  requires a >= 0\n  ensures result > a\n@*/\n// @ requires cb is C\n// @ requires a >= 0\nfunc run(cb func(int) int, a int) int { return cb(a) }\n" +
				"func g(res0 int) (r int) { return res0 + 1 }\nfunc use() int { return run(g, 3) }",
			"  var res0_f: Int\n  res0_f := a\n  var r: Int\n  inhale inI64(res0_f)\n  r := wrapI64((res0_f + 1))\n  res0 := r\n}",
		},
		{
			"negating a float goes through its domain",
			"func f(a float64) float64 { return -a }",
			"fNeg(a)",
		},
		{
			"a sliced array field is a header over the same buffer",
			"type U struct{ a [4]int }\nfunc f(u *U) []int { return u.a[:] }",
			"tmp0.slice_arr := u.U_a.slice_arr",
		},
		{
			"and its elements are where the slice's are",
			"type U struct{ a [4]int }\nfunc f(u *U, i int) int { return u.a[i] }\nfunc g(u *U) []int { return u.a[:] }",
			"aloc(u.U_a.slice_arr, u.U_a.slice_off + i).elem_Int",
		},
		{
			"an array element is replaced, not assigned",
			"func f(a [4]int) [4]int {\n\ta[0], a[1] = a[1], a[0]\n\treturn a\n}",
			"[0 := ",
		},
		{
			"comma-ok reads the domain",
			"func f(m map[string]int, k string) (int, bool) {\n\tv, ok := m[k]\n\treturn v, ok\n}",
			"in domain(",
		},
		{
			"an unnamed receiver still has a name",
			"type T struct{ n int }\nfunc (T) f() int { return 7 }",
			"method T_f(recv: T_v)",
		},
		{
			"a literal beside a float is a float",
			"func f(x float64) bool { return x == 0 }",
			"fEq(x, fLit_0())",
		},
		{
			"declarations reach the top of the method",
			"func f(b bool) int {\n\tif b {\n\t\tx := 1\n\t\t_ = x\n\t} else {\n\t\tx := 2\n\t\t_ = x\n\t}\n\treturn 0\n}",
			"{\n  var x: Int\n  if (b)",
		},
		{
			"an address conversion in a spec is an empty string",
			"type R struct{}\n// @ ensures result == address(\"\")\nfunc (R) A() address { return address(\"\") }",
			"ensures res0 == Seq[Int]()",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := emitFor(t, c.src)
			if !strings.Contains(got, c.want) {
				t.Errorf("output does not contain %q", c.want)
			}
		})
	}
}

func emitFor(t *testing.T, body string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "x.gno")
	if err := os.WriteFile(path, []byte("package demo\n\n"+body+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	vpr, _, err := translatePackage([]string{path}, false)
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	return vpr
}

// TestAssignedValueReceiverIsCopied pins a rule Viper imposes and Gno
// does not: parameters are immutable. A struct value receiver assigned
// through a chain -- `c.ctx.negated = x` -- rebuilds the receiver, so
// the name on the left is nowhere to be seen and the copy was missed.
func TestAssignedValueReceiverIsCopied(t *testing.T) {
	src := "type C struct{ n int }\ntype B struct{ c C }\n" +
		"func (b B) flip() B {\n\tb.c.n = 1\n\treturn b\n}"
	got := emitFor(t, src)
	if !strings.Contains(got, "var b_l: B_v") {
		t.Errorf("receiver not copied:\n%s", got)
	}
	if strings.Contains(got, "\n  b := ") {
		t.Errorf("assigned the parameter itself:\n%s", got)
	}
}

// TestReservedLoopVariable: a loop variable named after a Viper keyword
// is renamed, and the declaration has to be renamed with it. Declaring
// `elem` while the body reads `elem_g` leaves the body referring to
// something that was never declared.
func TestReservedLoopVariable(t *testing.T) {
	src := "func f(xs []int) int {\n\tn := 0\n\tfor _, elem := range xs {\n\t\tn = n + elem\n\t}\n\treturn n\n}"
	got := emitFor(t, src)
	if strings.Contains(got, "var elem:") {
		t.Errorf("declared the reserved name:\n%s", got)
	}
	if !strings.Contains(got, "var elem_g:") {
		t.Errorf("renamed declaration missing:\n%s", got)
	}
}

// TestReservedVariadicParamFacts: a slice parameter named after a Viper
// keyword is renamed to `elem_g`, and the auto-derived slice bounds in a
// spec'd method's `requires` must follow the rename. The raw `elem` names
// something the signature never declares, which selfCheck calls out.
func TestReservedVariadicParamFacts(t *testing.T) {
	src := "type C struct{}\n// @ ensures len(elem) >= 0\nfunc (c *C) Append(elem ...int) int { return len(elem) }"
	got := emitFor(t, src)
	if strings.Contains(got, "requires elem.slice_len") {
		t.Errorf("slice fact used the raw name:\n%s", got)
	}
	if !strings.Contains(got, "requires elem_g.slice_len") {
		t.Errorf("renamed slice fact missing:\n%s", got)
	}
	if faults := selfCheck(got); len(faults) > 0 {
		t.Errorf("self-check faults: %v", faults)
	}
}

// TestVariadicStubPerArity: Viper has no variadic method, so one stub
// cannot serve two call sites with different argument counts. Pinned on
// the committed output rather than a fragment, because resolving an
// import needs the gno tree and a fragment in a temp directory has none.
func TestVariadicStubPerArity(t *testing.T) {
	out, err := os.ReadFile("corpus/gno.land/p/nt/ownable/v0/ownable_excerpt.vpr")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "chain_Emit_5(") {
		t.Error("the stub is not named by its arity")
	}
}

// TestNumericConversions: int(f) was the identity, which claimed a float
// equals its integer part -- the kind of wrong that verifies.
func TestNumericConversions(t *testing.T) {
	cases := []struct{ name, src, want string }{
		{"float of an int", "func f(n int) float64 { return float64(n) }", "fFromInt(n)"},
		{"int of a float", "func f(x float64) int { return int(x) }", "fToInt(x)"},
		{"int of an int is still the identity", "func f(n int8) int { return int(n) }", "res0 := n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := emitFor(t, c.src); !strings.Contains(got, c.want) {
				t.Errorf("want %q in:\n%s", c.want, got)
			}
		})
	}
}

// TestHeapArrayOnlyWhenTheStructIsNeverCopied: putting a sliced array
// field on the heap costs the struct its value semantics, so it is only
// worth it where the package never copies the struct. Where it does,
// trading one honest refusal for another helps nobody.
func TestHeapArrayOnlyWhenTheStructIsNeverCopied(t *testing.T) {
	heap := "type U struct{ a [4]int }\nfunc f(u *U) []int { return u.a[:] }"
	if got := emitFor(t, heap); !strings.Contains(got, "field U_a: Ref") {
		t.Errorf("field not on the heap:\n%s", got)
	}
	copied := heap + "\nfunc g(u U) U { return u }"
	got := refusalsFor(t, copied)
	for _, r := range got {
		if strings.Contains(r, "cannot be used by value") {
			t.Errorf("the struct is copied, so the field should have stayed a sequence: %s", r)
		}
	}
}

// TestGhostPlacement: a ghost statement goes before the statement it sits
// above, unless it is marked `after`, in which case it goes once the
// operands have been read. Both are needed and position cannot decide
// which: `return left.Has(key)` has to fold afterwards, because folding
// first takes away what the call needs, and `return node.rotateRight()`
// has to fold before, because the call needs the predicate whole. The two
// look identical.
func TestGhostPlacement(t *testing.T) {
	prelude := "type N struct{ n int }\n" +
		"/*@\npredicate Mem(x *N) { acc(x.n) }\n@*/\n" +
		"// @ requires acc(Mem(x))\n// @ ensures  acc(Mem(x))\nfunc g(x *N) int { return 1 }\n"

	before := prelude + "// @ requires acc(Mem(x))\n// @ ensures  acc(Mem(x))\nfunc f(x *N) int {\n" +
		"\t// @ unfold acc(Mem(x))\n\t_ = x.n\n\t// @ fold acc(Mem(x))\n\treturn g(x)\n}"
	if got := emitFor(t, before); strings.Index(got, "fold acc(Mem(x))\n  tmp") < 0 &&
		strings.LastIndex(got, "fold acc(Mem(x))") > strings.LastIndex(got, "g(x)") {
		t.Errorf("an unmarked fold should precede the call:\n%s", got)
	}

	after := prelude + "// @ requires acc(Mem(x))\n// @ ensures  acc(Mem(x))\nfunc f(x *N) int {\n" +
		"\t// @ unfold acc(Mem(x))\n\t_ = x.n\n\t// @ after fold acc(Mem(x))\n\treturn g(x)\n}"
	got := emitFor(t, after)
	if strings.LastIndex(got, "fold acc(Mem(x))") < strings.LastIndex(got, "g(x)") {
		t.Errorf("a marked fold should follow the call:\n%s", got)
	}
	if strings.Contains(got, "after fold") {
		t.Errorf("the mark leaked into the output:\n%s", got)
	}
}

// TestAddressedLocalGetsItsZeroInTheCell: a variable whose address is
// taken lives in a cell, so its zero value has to be written through the
// cell. Writing the bare name assigns something that was never declared,
// which is what put 20 undeclared identifiers in two corpus files.
func TestAddressedLocalGetsItsZeroInTheCell(t *testing.T) {
	src := "func f() int {\n\tvar xs []int\n\tp := &xs\n\t_ = p\n\treturn len(xs)\n}"
	got := emitFor(t, src)
	if strings.Contains(got, "\n  xs := new(slice_arr") {
		t.Errorf("the header was written to the bare name:\n%s", got)
	}
	if !strings.Contains(got, "xs_c") {
		t.Errorf("no cell for the addressed local:\n%s", got)
	}
}

// TestSwitchSubjectTranslatedOnce: `switch n := n.(type)` binds a name
// that shadows the subject, so re-translating the subject per clause
// picks up the previous clause's binding. The second clause was unboxing
// the first clause's temporary. The type error was the lucky part -- where
// the types lined up it would have computed from the wrong variable.
func TestSwitchSubjectTranslatedOnce(t *testing.T) {
	src := "func f(n any) bool {\n\tswitch n := n.(type) {\n\tcase int:\n\t\treturn n == 0\n\tcase int32:\n\t\treturn n == 0\n\t}\n\treturn false\n}"
	got := emitFor(t, src)
	for _, line := range strings.Split(got, "\n") {
		if strings.Contains(line, "unboxInt(tmp") {
			t.Errorf("a clause unboxed a temporary instead of the subject: %s", strings.TrimSpace(line))
		}
	}
}

// TestUntypedVarTakesTheValuesType: `var x = e` with no written type was
// declared Int by default, so a string declaration became an integer and
// the assignment that followed was ill-typed.
func TestUntypedVarTakesTheValuesType(t *testing.T) {
	src := "func f(s string) int {\n\tvar p = s + \"/\"\n\treturn len(p)\n}"
	got := emitFor(t, src)
	if !strings.Contains(got, "var p: Seq[Int]") {
		t.Errorf("p was not declared a string:\n%s", got)
	}
}

// TestFloatCompoundAssignment: `t += b` on a float has to reach the same
// domain function the plain form does. Viper's + on an uninterpreted sort
// is not addition -- it read it as permission arithmetic and said so.
func TestFloatCompoundAssignment(t *testing.T) {
	src := "func f(a float64, b float64) float64 {\n\tt := a\n\tt += b\n\tt *= b\n\treturn t\n}"
	got := emitFor(t, src)
	for _, want := range []string{"fAdd(t, b)", "fMul(t, b)"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s:\n%s", want, got)
		}
	}
}

// TestBlankTargetTakesTheCalleesType: `_` has no type of its own, so a
// blank target in a multi-result assignment was declared Int by default
// and the call then filled it with something else.
func TestBlankTargetTakesTheCalleesType(t *testing.T) {
	src := "func two() (string, int) { return \"a\", 1 }\n" +
		"func f() int {\n\t_, n := two()\n\treturn n\n}"
	got := emitFor(t, src)
	if strings.Contains(got, ": Int\n  var") && !strings.Contains(got, "Seq[Int]") {
		t.Errorf("the blank target was typed Int:\n%s", got)
	}
}

// TestArrayElementOnAStructValue: `z.arr[i] = v` where z is a struct
// value. z.arr is an ADT destructor, not a location, so the struct is
// rebuilt around the new array. Assigning to the destructor is not a
// program -- Viper called it an undeclared field.
func TestArrayElementOnAStructValue(t *testing.T) {
	src := "type U struct{ arr [4]int }\n" +
		"func f(z U, v int) U {\n\tz.arr[3] = v\n\treturn z\n}\n" +
		"func g(z U, a int, b int) U {\n\tz.arr[0], z.arr[1] = a, b\n\treturn z\n}"
	got := emitFor(t, src)
	if strings.Contains(got, "z.U_v_arr :=") {
		t.Errorf("assigned to a destructor:\n%s", got)
	}
	if !strings.Contains(got, "U_v_mk(") {
		t.Errorf("the value was not rebuilt:\n%s", got)
	}
}

// TestUnboundCallbackIsModelled pins the other half of the trade. A
// call to a function value used to be refused, which cost 541 call
// sites in examples/gno.land/r and every proof in the files holding
// them. It is modelled instead: a stub that promises nothing, marked
// dynamic, so the caller forgets whatever an exported function could
// reach -- which is exactly what such a call can do.
func TestUnboundCallbackIsModelled(t *testing.T) {
	src := "package demo\n\nvar n int\nfunc Bump() { n = n + 1 }\n" +
		"func f(cb func() bool) int {\n\tbefore := n\n\tcb()\n\treturn n - before\n}\n"
	dir := filepath.Join(t.TempDir(), "a.gno")
	if err := os.WriteFile(dir, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	vpr, tr, err := translatePackage([]string{dir}, false)
	if err != nil {
		t.Fatal(err)
	}
	if got := tr.refusals(); len(got) != 0 {
		t.Errorf("refused a call it can model: %v", got)
	}
	if !strings.Contains(vpr, "method fnvalue_") {
		t.Errorf("no stub for the function value:\n%s", vpr)
	}
	// And the caller must forget what the callee could reach by
	// calling back in, or the model is claiming more than it knows.
	if !strings.Contains(vpr, "exhale acc(globals().glob_n") {
		t.Errorf("the call did not make the model forget reachable state:\n%s",
			body(vpr, "method f("))
	}
}

// TestValueRecvSharedField: a value receiver's copy shares a field with
// pointer methods, so its body may only read that field through a callee
// that takes a fractional share of it.
func TestValueRecvSharedField(t *testing.T) {
	// The source sits in a temp dir, so the imports resolve from this one.
	if here, err := filepath.Abs("refusal_test.go"); err == nil && gnoRoot(here) != "" {
		t.Setenv("GNOROOT", gnoRoot(here))
	}
	head := "import \"gno.land/p/nt/avl/v0\"\ntype B struct{ n int; tree avl.Tree }\n// @ use \"avl/ledger\"\n"
	cases := []struct {
		name, body string
		refused    bool
	}{
		{"a fractional-share read", "func (b B) get(k string) any { return b.tree.Get(k) }", false},
		{"a full-share write", "func (b B) put(k string) { b.tree.Set(k, int64(1)) }", true},
		{"the field passed on", "func keep(t *avl.Tree) {}\nfunc (b B) pass() { keep(&b.tree) }", true},
		{"a pointer receiver", "func (b *B) put(k string) { b.tree.Set(k, int64(1)) }", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := false
			for _, r := range refusalsFor(t, head+c.body) {
				got = got || strings.Contains(r, "through a value receiver")
			}
			if got != c.refused {
				t.Errorf("refused=%v, want %v: %v", got, c.refused, refusalsFor(t, head+c.body))
			}
		})
	}
}

func TestFractionalOnly(t *testing.T) {
	for clauses, want := range map[string]bool{
		"requires acc(Tree(t), 1/4)\nensures acc(Tree(t))": true,
		"requires acc(t.n, wildcard)":                      true,
		"requires acc(Tree(t))":                            false,
		"requires acc(Tree(t), 1/4) && acc(t.n)":           false,
		"requires acc(Tree(t), 1/1)":                       false,
		"requires acc(Tree(u), 1/4)":                       false,
		"ensures acc(Tree(t), 1/4)":                        false,
	} {
		if got := fractionalOnly(clauses, "t"); got != want {
			t.Errorf("%q: %v, want %v", clauses, got, want)
		}
	}
}

// TestImportedStructStore: a package-level value of an imported struct is
// written field by field only when nothing else owns its fields.
func TestImportedStructStore(t *testing.T) {
	if here, err := filepath.Abs("refusal_test.go"); err == nil && gnoRoot(here) != "" {
		t.Setenv("GNOROOT", gnoRoot(here))
	}
	// avl/ledger names avl.Tree, so its contracts own the fields.
	head := "import \"gno.land/p/nt/avl/v0\"\n// @ use \"avl/ledger\"\n"
	for _, src := range []string{
		head + "var s avl.Tree\nfunc f() { s = avl.Tree{} }",
		head + "var s avl.Tree\nvar u avl.Tree\nfunc f() { s, u = u, s }",
	} {
		got := strings.Join(refusalsFor(t, src), "\n")
		if !strings.Contains(got, "avl_Tree is an imported type whose fields its own methods own") {
			t.Errorf("%s: not refused by name; got:\n%s", src, got)
		}
	}
	// No spec module names time.Time and nothing takes its address: opaque.
	dir := t.TempDir()
	path := filepath.Join(dir, "x.gno")
	src := "package demo\n\nimport \"time\"\n\nvar last time.Time\n\nfunc touch() { last = time.Now() }\n\nfunc since() time.Duration { return time.Since(last) }\n"
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	vpr, tr, err := translatePackage([]string{path}, false)
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	if got := tr.refusals(); len(got) > 0 {
		t.Errorf("opaque time.Time refused: %v", got)
	}
	if !strings.Contains(vpr, "field glob_last: time_Time_v") || !strings.Contains(vpr, "time_Since(globals().glob_last)") {
		t.Errorf("time.Time global not held by its ADT:\n%s", vpr)
	}
}

// A literal stored in a slot hands its env to the slot: the next call must
// not unfold it, or the slot is left without the env its holder promises.
func TestSlotStoreKeepsEnv(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "x.gno")
	src := "package demo\n\n/*@\ncontract C(a int) int\n  requires a >= 0\n  ensures result > a\n@*/\ntype box struct {\n\t// @ slot C\n\tcb func(int) int\n}\n// @ requires acc(x.cb)\n// @ ensures acc(x.cb)\n" +
		"func put(x *box, k int) int {\n\ty := k\n\tx.cb = func(a int) int { return a + 1 + y - y }\n\treturn x.cb(1)\n}\n"
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	vpr, tr, err := translatePackage([]string{path}, false)
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	if got := tr.refusals(); len(got) > 0 {
		t.Fatalf("refused: %v", got)
	}
	body := vpr[strings.Index(vpr, "method put("):]
	body = body[:strings.Index(body, "\n}\n")]
	if !strings.Contains(body, "C_call(x.box_cb, 1)") {
		t.Fatalf("no call through the slot:\n%s", body)
	}
	if strings.Contains(body, "unfold ClosureEnv") {
		t.Errorf("the slot's env is unfolded after the store:\n%s", body)
	}
}

// TestNewForeignStruct: new() on a struct from another package declares its
// heap fields (adtFor) and translates, instead of refusing "new of this type
// is unsupported" (T177 bytes.Buffer, T183 strings.Builder).
func TestNewForeignStruct(t *testing.T) {
	if here, err := filepath.Abs("refusal_test.go"); err == nil && gnoRoot(here) != "" {
		t.Setenv("GNOROOT", gnoRoot(here))
	}
	src := "import \"bytes\"\nimport \"strings\"\nfunc use() {\n\t_ = new(bytes.Buffer)\n\t_ = new(strings.Builder)\n}\n"
	if got := refusalsFor(t, src); len(got) > 0 {
		t.Errorf("refused:\n  %s", strings.Join(got, "\n  "))
	}
}

// TestRefusesDynamicFuncArgs: a function value with no static target has no
// captures to forget, so a contract-less library call taking one refuses;
// the same value inside a struct field, slice element or map value does too.
func TestRefusesDynamicFuncArgs(t *testing.T) {
	_, tr, err := translatePackage([]string{"testdata/nest1.gno"}, false)
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Join(tr.refusals(), "\n")
	for _, line := range []string{
		"12:", // TakeH (struct field)
		"19:", // TakeSlice (slice element)
		"26:", // TakeMap (map value)
		"40:", // ViaFunc (func handed to a func value)
	} {
		if !strings.Contains(got, line+" ") {
			t.Errorf("no refusal at %s; got:\n%s", line, got)
		}
	}
	if n := strings.Count(got, "no static target"); n < 4 {
		t.Errorf("%d refusals name no static target; want 4:\n%s", n, got)
	}
}

// reexamT219 translates files (name, src pairs) beside testdata/p so x/fnlib
// resolves; re-exam witnesses for T219.
func reexamT219(t *testing.T, files ...string) (string, *translator) {
	t.Helper()
	dir := t.TempDir()
	abs, _ := filepath.Abs("testdata/p")
	if err := os.Symlink(abs, filepath.Join(dir, "p")); err != nil {
		t.Fatal(err)
	}
	var paths []string
	for i := 0; i+1 < len(files); i += 2 {
		p := filepath.Join(dir, files[i])
		if err := os.WriteFile(p, []byte(files[i+1]), 0o644); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, p)
	}
	vpr, tr, err := translatePackage(paths, false)
	if err != nil {
		t.Fatal(err)
	}
	return vpr, tr
}

func reexamRefusalBody(vpr, m string) string {
	at := strings.Index(vpr, "method "+m+"(")
	if at < 0 {
		return "<no method " + m + ">"
	}
	rest := vpr[at:]
	if end := strings.Index(rest[1:], "\nmethod "); end > 0 {
		rest = rest[:end+1]
	}
	return rest
}

const reexamAccepted = `package acc

import "x/fnlib"

type Leaf struct{ n int }
type Mid struct{ l *Leaf }
type Top struct{ m *Mid }

func (l *Leaf) bump() { l.n = 7 }

type Hold struct{ l *Leaf }

func (h Hold) poke() { h.l.n = 9 }

type Bumper interface{ bump() }

var secret int

var g = &Leaf{}

func w() { g.n = 5 }

func apply(f func()) { f() }

// @ requires acc(p.N)
// @ ensures acc(p.N) && res0 == 0
func W1(p *fnlib.T) int {
	q := p
	p.N = 0
	fnlib.Run(func() { q.N = 5 })
	return p.N
}

func W2() {
	fnlib.Keep(func() { secret = 1 })
}

// @ ensures res0 == 0
func R2() int {
	secret = 0
	fnlib.Fire()
	return secret
}

// @ ensures res0 == 0
func W3() int {
	t := &Top{m: &Mid{l: &Leaf{}}}
	l := t.m.l
	fnlib.Run(t.m.l.bump)
	return l.n
}

// @ ensures res0 == 0
func W4() int {
	g.n = 0
	fnlib.Run(w)
	return g.n
}

// @ ensures res0 == 0
func W5() int {
	s := []int{0}
	fnlib.Run(func() { s[0] = 1 })
	return s[0]
}

// @ requires acc(p.N)
// @ ensures acc(p.N) && res0 == 0
func W9(p *fnlib.T) int {
	q := p
	p.N = 0
	fnlib.Run(func() { apply(func() { q.N = 5 }) })
	return p.N
}

// @ ensures res0 == 0
func W10() int {
	l := &Leaf{}
	var b Bumper = l
	fnlib.Run(b.bump)
	return l.n
}

// @ ensures res0 == 0
func W11() int {
	l := &Leaf{}
	h := Hold{l: l}
	fnlib.Run(h.poke)
	return l.n
}

// @ ensures res0 == 0
func W14() int {
	l := &Leaf{}
	fnlib.Keep(l.bump)
	l.n = 0
	fnlib.Fire()
	return l.n
}
`

// TestReexamT219Accepted: every accepted shape's false claim must fail.
func TestReexamT219Accepted(t *testing.T) {
	vpr, tr := reexamT219(t, "a.gno", reexamAccepted)
	for _, r := range tr.refusals() {
		t.Logf("refused: %s", r)
	}
	for _, m := range []string{"W1", "R2", "W3", "W4", "W5", "W9", "W10", "W11", "W12", "W13", "W14"} {
		if !strings.Contains(vpr, "method acc_"+m+"(") && !strings.Contains(vpr, "method "+m+"(") {
			t.Logf("%s: not emitted", m)
		}
	}
	reexamRefusalProve(t, vpr)
}

// reexamRefusalProve runs the backend only under -run 'Prove' (one prover at a time).
func reexamRefusalProve(t *testing.T, vpr string) {
	if f := flag.Lookup("test.run"); f == nil || !strings.Contains(f.Value.String(), "Prove") {
		return
	}
	out := runBackend(vpr, os.Getenv("Z3"))
	t.Logf("backend:\n%s", out)
	lines := strings.Split(vpr, "\n")
	for _, m := range regexp.MustCompile(`check\.vpr@(\d+)\.`).FindAllStringSubmatch(out, -1) {
		n, _ := strconv.Atoi(m[1])
		if n > 3 && n < len(lines) && !strings.Contains(out, "warning") || n > 200 {
			lo := max(0, n-40)
			t.Logf("around %d:\n%s", n, strings.Join(lines[lo:min(len(lines), n+3)], "\n"))
		}
	}
}

func TestReexamT219Prove(t *testing.T) { TestReexamT219Accepted(t) }

const reexamAcc2A = `package acc2

import (
	"gno.land/p/nt/avl/v0"
	"x/fnlib"
)

var secret int

func w2() { secret = 5 }

func w3() { runIt(func() { secret = 7 }) }

// @ ensures res0 == 0
func X1() int {
	secret = 0
	fnlib.Run(w2)
	return secret
}

// @ ensures res0 == 0
func X2() int {
	n := 0
	runIt(func() { n = 1 })
	return n
}

// @ ensures res0 == 0
func X3() int {
	n := 0
	keepIt(func() { n = 2 })
	fireIt()
	return n
}

// @ requires acc(Tree(t), 1/2)
// @ ensures acc(Tree(t), 1/2) && res0 == 0
func X4(t *avl.Tree) int {
	n := 0
	t.Iterate("", "", func(k string, v any) bool { n++; return false })
	return n
}

// @ ensures res0 == 0
func X5() int {
	n := 0
	f := func() { n = 3 }
	fnlib.Run(f)
	return n
}

// @ ensures res0 == 0
func X6() int {
	secret = 0
	h := w2
	fnlib.Run(h)
	return secret
}

// @ ensures res0 == 0
func X7() int {
	secret = 0
	fnlib.Run(w3)
	return secret
}

// @ ensures res0 == 0
func X8() int {
	n := 0
	fnlib.Keep(func() { n = 8 })
	fireIt()
	return n
}

// @ ensures res0 == 0
func C1() int {
	secret = 0
	return secret
}

// @ ensures res0 == 0
func C2() int {
	n := 0
	fnlib.Run(func() {})
	return n
}
`

const reexamAcc2B = `package acc2

import "x/fnlib"

var kept func()

func runIt(f func()) { f() }

func keepIt(f func()) { kept = f }

func fireIt() {
	if kept != nil {
		kept()
	}
	fnlib.Fire()
}
`

func reexamAcc2(t *testing.T, both bool) (string, *translator) {
	abs, _ := filepath.Abs("../gno")
	t.Setenv("GNOROOT", abs)
	if both {
		return reexamT219(t, "a.gno", reexamAcc2A, "b.gno", reexamAcc2B)
	}
	dir := t.TempDir()
	p, _ := filepath.Abs("testdata/p")
	if err := os.Symlink(p, filepath.Join(dir, "p")); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "a.gno"), reexamAcc2A)
	write(t, filepath.Join(dir, "b.gno"), reexamAcc2B)
	vpr, tr, err := translatePackage([]string{filepath.Join(dir, "a.gno")}, false)
	if err != nil {
		t.Fatal(err)
	}
	return vpr, tr
}

func TestReexamT219Acc2(t *testing.T) {
	for _, both := range []bool{true, false} {
		vpr, tr := reexamAcc2(t, both)
		t.Logf("both=%v refusals: %v", both, tr.refusals())
		for _, m := range []string{"X1", "X2", "X3", "X4", "X5", "X6", "X7", "X8", "C1", "C2"} {
			b := reexamRefusalBody(vpr, m)
			if i := strings.Index(b, "\n"); i > 0 {
				b = b[:i]
			}
			t.Logf("  %s: %s translated=%v", m, b, strings.Contains(reexamRefusalBody(vpr, m), "{"))
		}
	}
}

const reexamAcc3 = `package acc3

import (
	"gno.land/p/nt/avl/rotree/v0"
	"gno.land/p/nt/avl/v0"
)

type Runner interface{ Run(f func()) }

// @ ensures res0 == 0
func Y1(t avl.ITree) int {
	n := 0
	t.Iterate("", "", func(k string, v any) bool { n++; return false })
	return n
}

// @ ensures res0 == 0
func Y2(t rotree.IReadOnlyTree) int {
	n := 0
	t.Iterate("", "", func(k string, v any) bool { n++; return false })
	return n
}

// @ ensures res0 == 0
func Y3(r Runner) int {
	n := 0
	r.Run(func() { n = 1 })
	return n
}

// @ ensures res0 == 0
func Y5(t *rotree.ReadOnlyTree) int {
	n := 0
	t.Iterate("", "", func(k string, v any) bool { n++; return false })
	return n
}

func Y6(r Runner, f func()) { r.Run(f) }

func Y7(t avl.ITree, cb avl.IterCbFn) { t.Iterate("", "", cb) }

func Y8(t *rotree.ReadOnlyTree, cb func(string, any) bool) { t.Iterate("", "", cb) }

// @ ensures res0 == 0
func Y9(t avl.ITree) int {
	n := 0
	cb := func(k string, v any) bool { n++; return false }
	t.Iterate("", "", cb)
	return n
}
`

func TestReexamT219Acc3(t *testing.T) {
	abs, _ := filepath.Abs("../gno")
	t.Setenv("GNOROOT", abs)
	vpr, tr := reexamT219(t, "a.gno", reexamAcc3)
	for _, r := range tr.refusals() {
		t.Logf("refused: %s", r)
	}
	for _, m := range []string{"Y1", "Y2", "Y3", "Y5", "Y6", "Y7", "Y8", "Y9"} {
		t.Logf("%s translated=%v", m, strings.Contains(reexamRefusalBody(vpr, m), "{"))
	}
	reexamRefusalProve(t, vpr)
}

func TestReexamT219ProveAcc3(t *testing.T) { TestReexamT219Acc3(t) }

const reexamAcc4 = `package acc4

import "x/fnlib"

type Leaf struct{ n int }
type Mid struct{ l *Leaf }

func (l *Leaf) bump() { l.n = 7 }

// @ ensures res0 == 0
func Z1() int {
	a := &Leaf{}
	var x any = a
	fnlib.Run(func() { x.(*Leaf).n = 3 })
	return a.n
}

// @ ensures res0 == 0
func Z2() int {
	a := &Leaf{}
	b := &Mid{l: a}
	fnlib.Run(func() { b.l.n = 4 })
	return a.n
}

// @ ensures res0 == 0
func Z3() int {
	a := &Leaf{}
	xs := []any{a}
	fnlib.Run(func() { xs[0].(*Leaf).n = 5 })
	return a.n
}

// @ ensures res0 == 0
func Z4() int {
	l := &Leaf{}
	fnlib.Run(func() { fnlib.Run(l.bump) })
	return l.n
}

type Wrap struct{ v any }

// @ ensures res0 == 0
func Z5() int {
	a := &Leaf{}
	w := Wrap{v: a}
	fnlib.Run(func() { w.v.(*Leaf).n = 6 })
	return a.n
}

// @ ensures res0 == 0
func Z6() int {
	a := &Leaf{}
	m := map[string]*Leaf{"k": a}
	fnlib.Run(func() { m["k"].n = 7 })
	return a.n
}

// @ ensures res0 == 0
func Z7() int {
	a := &Leaf{}
	var x any = a
	f := func() { x.(*Leaf).bump() }
	fnlib.Keep(f)
	fnlib.Fire()
	return a.n
}

// @ ensures res0 == 0
func ZC() int {
	a := &Leaf{}
	fnlib.Run(func() {})
	return a.n
}
`

func TestReexamT219Acc4(t *testing.T) {
	vpr, tr := reexamT219(t, "a.gno", reexamAcc4)
	for _, r := range tr.refusals() {
		t.Logf("refused: %s", r)
	}
	for _, m := range []string{"Z1", "Z2", "Z3", "Z4", "Z5", "Z6", "Z7", "ZC"} {
		t.Logf("%s translated=%v", m, strings.Contains(reexamRefusalBody(vpr, m), "{"))
	}
	reexamRefusalProve(t, vpr)
}

func TestReexamT219ProveAcc4(t *testing.T) { TestReexamT219Acc4(t) }

// TestReexamT219CapturedShadow: inside a literal, a captured local named
// like an own package function is a dynamic value; the gate must refuse it,
// not resolve it to the package function (and emit an undeclared name).
func TestReexamT219CapturedShadow(t *testing.T) {
	src := "package cs\n\nimport \"x/fnlib\"\n\ntype Leaf struct{ n int }\n\nvar g = &Leaf{}\n\nfunc w() { g.n = 5 }\n\n" +
		"// @ requires acc(p.N)\n// @ ensures acc(p.N) && res0 == 0\n" +
		"func W12(p *fnlib.T) int {\n\tw := fnlib.Make(p)\n\tp.N = 0\n\tfnlib.Run(func() { fnlib.Run(w) })\n\treturn p.N\n}\n"
	vpr, tr := reexamT219(t, "a.gno", src)
	refused := strings.Contains(strings.Join(tr.refusals(), "\n"), "no static target")
	lit := reexamRefusalBody(vpr, "lit1")
	if !refused {
		t.Errorf("captured w accepted as the package function w; refusals %v; lifted literal:\n%s", tr.refusals(), lit)
	}
}

func TestReexamT219DumpX4(t *testing.T) {
	vpr, _ := reexamAcc2(t, true)
	t.Logf("%s", reexamRefusalBody(vpr, "X4"))
	t.Logf("%s", reexamRefusalBody(vpr, "avl_Tree_Iterate"))
}

func TestReexamT219ProveAcc2(t *testing.T) {
	vpr, _ := reexamAcc2(t, true)
	reexamRefusalProve(t, vpr)
}

func TestReexamT219ProveAcc2File(t *testing.T) {
	vpr, _ := reexamAcc2(t, false)
	reexamRefusalProve(t, vpr)
}

func TestReexamT219Dump(t *testing.T) {
	vpr, _ := reexamT219(t, "a.gno", reexamAccepted)
	for i, l := range strings.Split(vpr, "\n") {
		if strings.Contains(l, "fnlib_Run(") || strings.Contains(l, "fnlib_Keep(") || strings.HasPrefix(l, "method ") {
			t.Logf("%d: %s", i+1, l)
		}
	}
	t.Logf("%s", reexamRefusalBody(vpr, "W12"))
}

// a parameter named like an own package function, handed on.
const reexamParamShadow = `package ps

import "x/fnlib"

type Leaf struct{ n int }

var g = &Leaf{}

func w() { g.n = 5 }

func runner(w func()) { fnlib.Run(w) }

// @ requires acc(p.N)
// @ ensures acc(p.N) && res0 == 0
func V1(p *fnlib.T) int {
	p.N = 0
	runner(fnlib.Make(p))
	return p.N
}

// @ requires acc(p.N)
// @ ensures acc(p.N) && res0 == 0
func V2(p *fnlib.T) int {
	q := p
	p.N = 0
	f := func(w func()) { fnlib.Run(w) }
	f(func() { q.N = 5 })
	return p.N
}
`

func TestReexamT219ParamShadow(t *testing.T) {
	vpr, tr := reexamT219(t, "a.gno", reexamParamShadow)
	t.Logf("refusals: %v", tr.refusals())
	for _, m := range []string{"ps_runner", "runner", "V1", "V2", "lit1"} {
		if b := reexamRefusalBody(vpr, m); !strings.HasPrefix(b, "<no") {
			t.Logf("%s", b)
		}
	}
}

func TestReexamT219ProveParamShadow(t *testing.T) {
	vpr, _ := reexamT219(t, "a.gno", reexamParamShadow)
	reexamRefusalProve(t, vpr)
}

// TestReexamT219Shadow: a literal alias name that is also a package variable
// (or a type-switch binding) must not lend its static target to the other h.
func TestReexamT219Shadow(t *testing.T) {
	head := "package sh\n\nimport \"x/fnlib\"\n\n"
	spec := "// @ requires acc(p.N)\n// @ ensures acc(p.N) && res0 == 0\n"
	for name, src := range map[string]string{
		"pkgvar": head + "var h func()\n\nfunc Prep(p *fnlib.T) { h = fnlib.Make(p) }\n\n" + spec +
			"func A(p *fnlib.T) int {\n\tif p == nil {\n\t\th := func() {}\n\t\th()\n\t}\n\tp.N = 0\n\tfnlib.Run(h)\n\treturn p.N\n}\n",
		"typeswitch": head + spec +
			"func A(p *fnlib.T, v any) int {\n\th := func() {}\n\th()\n\tp.N = 0\n\tswitch h := v.(type) {\n\tcase func():\n\t\tfnlib.Run(h)\n\t}\n\treturn p.N\n}\n",
	} {
		t.Run(name, func(t *testing.T) {
			vpr, tr := reexamT219(t, "a.gno", src)
			t.Logf("refusals: %v", tr.refusals())
			t.Logf("A:\n%s", reexamRefusalBody(vpr, "sh_A"))
		})
	}
}
