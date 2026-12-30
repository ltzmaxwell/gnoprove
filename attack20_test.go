package main

import "testing"

const total20 = "// @ invariant total >= 0\nvar total int\n\nfunc Get() int { return total }\n\n"

const check20 = "/*@\ncontract Check(x int) bool\n  requires x >= 0\n@*/\n\n" + total20

// TestLostContract: a function bound to a contract that asks for something
// stays bound to it wherever it goes, or is refused.
func TestLostContract(t *testing.T) {
	setGnoRoot(t)
	const lost = "becomes a plain value"
	const f = "// @ requires f is Check\nfunc ap(f func(x int) bool) { "
	const free = "/*@\ncontract Any(x int) bool\n@*/\n\n// @ requires f is Any\nfunc ap(f func(x int) bool) { "
	for _, c := range []round19{
		{"kept in a variable", check20 + f + "g := f; g(-5) }", lost, ""},
		{"handed to one that asks nothing", check20 + f + "run(f) }\n\nfunc run(g func(x int) bool) { g(-5) }", lost, ""},
		{"returned", check20 + "// @ requires f is Check\nfunc ap(f func(x int) bool) func(x int) bool { return f }", lost, ""},
		{"called", check20 + f + "f(5) }", "", "assert"},
		{"handed to one that asks for it", check20 + f + "run(f) }\n\n// @ requires g is Check\nfunc run(g func(x int) bool) { g(5) }", "", ""},
		{"compared with nil", check20 + f + "if f == nil { return }; f(5) }", "", ""},
		{"a contract that asks nothing", free + "g := f; g(-5) }", "", ""},
		{"asks nothing, but the package has a rule", total20 + free + "g := f; g(-5) }\n\nfunc F() { ap(func(x int) bool { total = x; return true }) }", lost, ""},
	} {
		c.run(t)
	}
}

// TestAskedInOtherWords: what a method requires is asked in every spelling,
// and nobody answers for it where only the VM calls it.
func TestAskedInOtherWords(t *testing.T) {
	setGnoRoot(t)
	const s = "import \"sort\"\n\n" + total20 + "type S struct{ n string }\n\nfunc (s S) Len() int { return len(s.n) }\n\nfunc (s S) Swap(i, j int) {}\n\n" +
		"// @ requires j < len(s.n)\nfunc (s S) Less(i, j int) bool { return true }\n\n"
	const e = total20 + "type E struct{ n int }\n\n"
	const pos = "/*@\npredicate Pos(e *E) { owns(e.n) && e.n >= 0 }\n@*/\n\n// @ requires owns(Pos(e))\nfunc (e *E) Go() {}\n\ntype I interface{ Go() }\n\n"
	for _, c := range []round19{
		{"sort asks Less for what it keeps", s + "func F() { sort.Sort(S{\"ab\"}) }", "", ""},
		{"Less as a value", s + "func F() { f := S{\"ab\"}.Less; f(0, 5) }", "Less", ""},
		{"a Len of its own", s + "type W struct{ S }\n\nfunc (w W) Len() int { return 9 }\n\nfunc F() { sort.Sort(W{S{\"a\"}}) }", "data.Less may run it", ""},
		{"println of an error", e + "// @ requires e.n >= 0\nfunc (e E) Error() string { return \"e\" }\n\nfunc F() { println(E{-5}) }", "Error", ""},
		{"println of an error that asks nothing", e + "func (e E) Error() string { return \"e\" }\n\nfunc F() { println(E{-5}) }", "", ""},
		{"a bundle with a rule in it", e + pos + "func F() { var i I = &E{-5}; i.Go() }", "i.Go may run it", ""},
	} {
		c.run(t)
	}
}

// TestTypesTheVMDrops: where the VM keeps no type, or another one, than Go. Each
// answer was looked up on the VM.
func TestTypesTheVMDrops(t *testing.T) {
	setGnoRoot(t)
	const pre = "type S string\n\ntype B bool\n\ntype P [2]int\n\nconst u = \"z\"\n\nconst big = 1<<60 + 1<<36 + 1\n\n" +
		"func isS(x any) bool { _, ok := x.(S); return ok }\n\nfunc isB(x any) bool { _, ok := x.(B); return ok }\n\n" +
		"// @ requires len(s) > 2\nfunc F(s S, a, b int) bool {\n\t"
	const none, left, twice, part = "straight in an interface no type", "the type of its left part", "rounds a whole number this big twice", "began as a part x[a:b]"
	for _, c := range []round19{
		{"a bare comparison", "return isB(any((a == b)))", none, ""},
		{"a comparison turned round", "return isB(any(!(a == b)))", "", ""},
		{"a comparison handed on", "return isB(a == b)", "", ""},
		{"a constant and a part", "return isS(\"z\" + s[0:1])", left, ""},
		{"a named constant and a part", "return isS(u + s[0:1])", left, ""},
		{"a part and a constant", "return isS(s[0:1] + u)", "", ""},
		{"converted", "return isS(S(\"z\" + s[0:1]))", "", ""},
		{"a constant declared again below", "ok := len(u) == a\n\tu := 1\n\t_ = u\n\treturn ok", "declares the name again further on", ""},
		{"a constant declared again above", "u := \"x\"\n\treturn len(u) == a", "", ""},
		{"a comparison joined with a named one", "return isB(any(a > 3 && B(true)))", "the VM leaves it a bool", ""},
		{"both named", "return isB(any(B(a > 3) && B(true)))", "", ""},
		{"the address of a part", "x := s[0:2]\n\tp := &x\n\t*p = \"zz\"\n\treturn isS(x)", part, ""},
		{"the address of a named variable", "x := S(s[0:2])\n\tp := &x\n\t*p = \"zz\"\n\treturn isS(x)", "", ""},
		{"a big whole constant", "var f float32 = big\n\treturn int(f) == a", twice, ""},
		{"the same in a product", "x := float32(1)\n\treturn int(x*big) == a", twice, ""},
		{"through a float64", "f := float32(float64(big))\n\treturn int(f) == a", "", ""},
		{"a small whole constant", "var f float32 = 16777217\n\treturn int(f) == a", "", ""},
		{"a whole variable", "return int(float32(a)) == b", "", "fInt32(a)"},
	} {
		c.src = pre + c.src + "\n}"
		c.run(t)
	}
}

// TestRouterIsTaken: the box a library makes to hand to our code is not what
// that library keeps, so writing it is no write of a kept object.
func TestRouterIsTaken(t *testing.T) {
	setGnoRoot(t)
	round19{"mux", "import \"gno.land/p/nt/mux/v0\"\n\nvar router = mux.NewRouter()\n\nfunc init() { router.HandleFunc(\"\", home) }\n\n" +
		"func home(res *mux.ResponseWriter, req *mux.Request) { res.Write(\"hi\") }\n\nfunc Render(path string) string { return router.Render(path) }", "", ""}.run(t)
}

// TestLocalNameOfAFunction: a variable named like a function is not that function.
func TestLocalNameOfAFunction(t *testing.T) {
	setGnoRoot(t)
	const pre = "/*@\ncontract One() int\n  ensures result == 1\n@*/\n\n// @ requires f is One\n// @ ensures result == 1\nfunc call(f func() int) int { return f() }\n\n" +
		"// @ ensures result == 1\nfunc one() int { return 1 }\n\nfunc bad() int { return 2 }\n\n"
	round19{"a variable", pre + "func F() int { one := bad; return call(one) }", "", "fit_One_bad"}.run(t)
	round19{"the function", pre + "func F() int { return call(one) }", "", "fit_One_one"}.run(t)
}
