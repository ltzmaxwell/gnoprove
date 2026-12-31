package main

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// TestHalfwayPanics: each way a function may stop between two writes, one by
// one; the last ones stop at no place, or before anything was written.
func TestHalfwayPanics(t *testing.T) {
	const head = "// @ invariant total == 0\nvar total int\n\nvar (\n\tstop = true\n\tneg = -1\n\tfar = 9\n\tm map[int]int\n)\n\n" +
		"type T struct{ n int }\n\ntype P struct{ a any }\n\ntype R interface{ Run() }\n\nfunc Do(r R) { r.Run() }\n\n"
	const own = "type I interface{ set() }\n\nfunc (t *T) set() {\n\ttotal = 5\n\tif stop {\n\t\tpanic(\"x\")\n\t}\n\ttotal = 0\n}\n\nvar hook I = &T{}\n\n"
	body := func(lines ...string) string { return "func Set() {\n\t" + strings.Join(lines, "\n\t") + "\n}" }
	mid := func(before, at string) string { return body(before, "total = 5", at, "total = 0") }
	const says = "it may run Set, stop its panic at line"
	for src, want := range map[string]string{
		mid("y := 1", "y <<= neg"):                                                          says,
		mid("y := 1", "y >>= neg"):                                                          says,
		mid("y := 1", "y <<= 2"):                                                            "",
		mid("var x, y any = 1, 2", "_ = x == y"):                                            says,
		mid("x, y := P{1}, P{1}", "_ = x != y"):                                             says,
		mid("var x any = 1", "_ = x == nil"):                                                "",
		mid("x, y := T{}, T{}", "_ = x == y"):                                               "",
		mid("var x any = 1", "switch x {\n\tcase x:\n\t}"):                                  says,
		mid("", "m[1]++"):                                                                   says,
		mid("", "m[1] = 1"):                                                                 says,
		mid("d := map[any]int{}", "delete(d, any(1))"):                                      says,
		mid("var k any", "_ = map[any]int{k: 1}"):                                           says,
		mid("d := map[any]int{}", "_ = d[any(1)]"):                                          says,
		mid("", "_ = m[1]"):                                                                 "",
		mid("var p *[2]int", "for range p {\n\t}"):                                          says,
		mid("var x any = 1", "println(x)"):                                                  says,
		mid("", "println(1)"):                                                               "",
		body("var p *T", "total, p.n = 5, 1", "total = 0"):                                  says,
		body("a := []int{1}", "total, a[far] = 5, 1", "total = 0"):                          says,
		body("a, b := 1, 2", "a, b = b, a", "_, _ = a, b", "total = 0"):                     "",
		body("for total = range 6 {", "}", "if stop {", "\tpanic(\"x\")", "}", "total = 0"): says,
		body("i := 0", "again:", "if i == 1 && stop {", "\tpanic(\"x\")", "}", "total = 5", "i++", "if i < 2 {", "\tgoto again", "}", "total = 0"): says,
		"func fix() {\n\tif stop {\n\t\tpanic(\"x\")\n\t}\n\ttotal = 0\n}\n\nfunc Set() {\n\tdefer fix()\n\ttotal = 5\n}":                          says,
		own + "func Set() { hook.set() }": says,
	} {
		refusedHalfway(t, want, head+src)
	}
}

// TestHalfwayRunOrder: next writes total, so a stop that comes after it in the
// VM's order is halfway, and one before it is not.
func TestHalfwayRunOrder(t *testing.T) {
	const head = "// @ invariant total == 0\nvar total int\n\nvar far = 9\n\nvar xs = []int{1, 2}\n\ntype T struct{ n int }\n\ntype R interface{ Run() }\n\nfunc Do(r R) { r.Run() }\n\n" +
		"func next(k int) int {\n\ttotal = 5\n\treturn k\n}\n\nfunc add(a, b int) int { return a + b }\n\nfunc at(k int) *T {\n\ttotal = 5\n\treturn nil\n}\n\n"
	const says = "it may run Set, stop its panic at line"
	for line, halfway := range map[string]bool{
		"_ = xs[next(9)]":             true,
		"_ = xs[next(9):]":            true,
		"_ = xs[0:next(9)]":           true,
		"_ = xs[next(0):far]":         true,
		"xs[next(9)] = 1":             true,
		"xs[far] = next(1)":           true, // the store comes last
		"xs[next(9)]++":               true,
		"at(1).n = 1":                 true,
		"_ = at(1).n":                 true,
		"_ = *at(1)":                  true,
		"_ = 1 / next(0)":             true,
		"_ = add(next(1), xs[far])":   true,
		"_ = add(xs[far], next(1))":   true, // add runs after next, and any call may stop
		"_ = xs[far] + next(1)":       false,
		"_ = []int{next(1), xs[far]}": true,
		"_ = []int{xs[far], next(1)}": false,
		"var x, y any = 1, 2\n\tvar a [3]bool\n\ta[next(1)] = x == y": true,
		"var x any = next(1)\n\t_ = x.(string)":                       true,
		"var x any = xs[far]\n\t_ = next(1)":                          false,
		"_ = make([]int, next(-1))":                                   true,
		"_ = next(1) == 1 && xs[far] == 1":                            true,
		"_ = xs[far] == 1 && next(1) == 1":                            false,
	} {
		want := ""
		if halfway {
			want = says
		}
		refusedHalfway(t, want, head+"func Set() {\n\t"+line+"\n\ttotal = 0\n}")
	}
}

// TestHalfwayThroughTickets: what a rule reads of an object is found through
// every variable that leads to it, and a ticket through a pointer says it is
// not nil.
func TestHalfwayThroughTickets(t *testing.T) {
	const tail = "var stop = true\n\ntype R interface{ Run() }\n\nfunc Do(r R) { r.Run() }\n\nfunc Set() {\n\tSET\n\tif stop {\n\t\tpanic(\"x\")\n\t}\n}"
	const types = "type In struct{ n int }\n\ntype T struct {\n\tp *In\n\tn int\n}\n\n"
	for src, bad := range map[string]bool{ // the variables, and what Set does
		"// @ invariant acc(g.n) && g.n == 0\nvar g = &T{}\n\nvar h = g|h.n = 5":                 true,
		"// @ invariant acc(g.n) && g.n == 0\nvar g = &T{}\n\nvar h = []*T{g}|h[0].n = 5":        true,
		"// @ invariant acc(g.n) && g.n == 0\nvar g = &T{}\n\nvar h = &T{}|h.n = 5":              false,
		"// @ invariant acc(g.p) && acc(g.p.n)\nvar g = &T{p: &In{}}|g.p = nil":                  true,
		"// @ invariant acc(g.p) && acc(g.p.n)\nvar g = &T{p: &In{}}|g.p.n = 5":                  true, // cautious
		"// @ invariant acc(g.n)\nvar g = &T{}|g.n = 5":                                          false,
		"// @ invariant acc(g.p) && (g.p != nil ==> acc(g.p.n))\nvar g = &T{p: &In{}}|g.p.n = 5": true, // more than tickets
	} {
		decls, set, _ := strings.Cut(src, "|")
		want := ""
		if bad {
			want = "it may run Set, stop its panic at line"
		}
		refusedHalfway(t, want, types+decls+"\n\n"+strings.Replace(tail, "SET", set, 1))
	}
}

// TestReadBeforeHalfway: p.n in the middle cannot stop when a read of it before
// surely ran, and nothing set p since.
func TestReadBeforeHalfway(t *testing.T) {
	const head = "// @ invariant total == 0\nvar total int\n\nvar stop = true\n\n" +
		"type E struct{ n int }\n\ntype T struct {\n\t*E\n\tn, k int\n}\n\ntype W struct {\n\t*E\n\tk int\n}\n\nfunc (w *W) clr() { w.E = nil }\n\nfunc get() *T { return &T{} }\n\nfunc nop() {}\n\n" +
		"var gp = &T{}\n\ntype R interface{ Run() }\n\nfunc Do(r R) { r.Run() }\n\n"
	const says = "it may run Set, stop its panic at line"
	for before, safe := range map[string]bool{ // p is a *T, w a *W, u a W
		"_ = p.n":                              true,
		"_ = p.k":                              true, // p is not nil
		"p.k = 1":                              true,
		"if p.n == 0 {\n\t}":                   true,
		"if x := p.n; x == 0 {\n\t}":           true,
		"for i := p.n; i < 1; i++ {\n\t}":      true,
		"for p.n > 5 {\n\t}":                   true,
		"switch p.n {\n\t}":                    true,
		"_ = p.n\n\tnop()":                     true,
		"_ = p.n\n\tif stop {\n\t\tnop()\n\t}": true,
		"":                                     false,
		"_ = p.n\n\tp = get()":                 false,
		"_ = p.n\n\tif stop {\n\t\tp = get()\n\t}":                                                                false,
		"_ = p.n\n\tif stop {\n\t\tp = get()\n\t\tif !stop {\n\t\t\t_ = p.n\n\t\t}\n\t}":                          false,
		"_ = p.n\n\tfor i := 0; i < 1; i++ {\n\t\tp = get()\n\t\tif stop {\n\t\t\tbreak\n\t\t}\n\t\t_ = p.n\n\t}": false,
		"if stop {\n\t\t_ = p.n\n\t}":                                                                             false,
		"if stop {\n\t} else if p.n == 0 {\n\t}":                                                                  false,
		"_ = stop || p.n == 0":                                                                                    false,
		"for i := 0; i < 0; _ = p.n {\n\t}":                                                                       false,
		"for i := 0; i < 0; i++ {\n\t\t_ = p.n\n\t}":                                                              false,
		"for stop && p.n > 5 {\n\t}":                                                                              false,
		"switch {\n\tcase stop, p.n == 0:\n\t}":                                                                   false,
		"switch {\n\tcase stop:\n\tcase p.n == 0:\n\t}":                                                           false,
		"_ = p.n\n\tpp := &p\n\t*pp = nil":                                                                        false,
		"pp := &p\n\t_ = p.n\n\t*pp = nil":                                                                        false,
		"f := func() { p = nil }\n\t_ = p.n\n\tf()":                                                               false,
		"_ = p.n\n\tp, w = nil, nil":                                                                              false,
		"_ = p.n\n\tvar x any = p\n\tp, _ = x.(*T)":                                                               false,
	} {
		want := says
		if safe {
			want = ""
		}
		refusedHalfway(t, want, head+"func Set() {\n\tp, w := get(), &W{}\n\t_ = w\n\t"+before+"\n\ttotal = 5\n\t_ = p.n\n\ttotal = 0\n}")
	}
	for _, before := range []string{ // n of the embedded pointer
		"_ = w.k", "_ = w.n\n\tw.E = nil", "_ = w.n\n\tw.clr()", "_ = w.n\n\tv := w\n\tv.E = nil", "_ = w.E",
	} {
		for _, w := range []string{"w := &W{E: &E{}}", "w := W{E: &E{}}"} {
			refusedHalfway(t, says, head+"func Set() {\n\t"+w+"\n\t"+before+"\n\ttotal = 5\n\t_ = w.n\n\ttotal = 0\n}")
		}
	}
	for _, body := range []string{
		"\tp := gp\n\tdefer func() {\n\t\ttotal = 5\n\t\t_ = p.n\n\t\ttotal = 0\n\t}()\n\t_ = p.n",
		"\tp := gp\n\tfor i := 0; i < 2; i++ {\n\t\ttotal = 5\n\t\t_ = p.n\n\t\ttotal = 0\n\t\tp = nil\n\t}",
		"\tp := gp\n\tswitch {\n\tcase stop:\n\t\tfallthrough\n\tcase p.n == 0:\n\t\ttotal = 5\n\t\t_ = p.n\n\t\ttotal = 0\n\t}",
	} {
		refusedHalfway(t, says, head+"func Set() {\n"+body+"\n}")
	}
}

// refusedHalfway looks only at the refusals about halfway panics: some of
// these lines are refused for a reason of their own too.
func refusedHalfway(t *testing.T, want, src string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "p.gno")
	if err := os.WriteFile(path, []byte("package p\n\n"+src+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, tr, err := translatePackage([]string{path}, false)
	if err != nil {
		t.Fatalf("%v\n%s", err, src)
	}
	got := strings.Join(slices.DeleteFunc(tr.refusals(), func(r string) bool { return !strings.Contains(r, "stop its panic at line") }), "\n")
	if (want == "") != (got == "") || !strings.Contains(got, want) {
		t.Errorf("want %q, got %q for\n%s", want, got, src)
	}
}

// TestPrintRunsOthers: println runs Error or String of a value others wrote.
func TestPrintRunsOthers(t *testing.T) {
	const head = "// @ invariant total == 0\nvar total int\n\ntype T struct{ n int }\n\nfunc (t T) String() string { return \"t\" }\n\nfunc Set() {\n\ttotal = 5\n\tpanic(\"x\")\n}\n\n"
	const says = "it may run Set, stop its panic at line"
	for src, want := range map[string]string{
		"func Do(e any) { println(e) }":                            says,
		"func Do(e error) { print(1, e) }":                         says,
		"func Do(n int, s string, a address) { println(n, s, a) }": "",
		"func Do(t T) { println(t) }":                              "",
		"func Do(e any) { println(e == nil) }":                     "",
	} {
		refusedHalfway(t, want, head+src)
	}
}

// TestOkIntoNamedBool: the ok of a map read or a type test stays a bool.
func TestOkIntoNamedBool(t *testing.T) {
	const flag, says = "type Flag bool\n\n", "a bool taken from several values at once"
	for src, want := range map[string]string{
		"func F(m map[int]int) Flag { var f Flag; _, f = m[1]; return f }":                         says,
		"func F(m map[int]int) Flag { var f Flag; _, (f) = (m[1]); return f }":                     says,
		"func F(v any) Flag { var f Flag; _, f = v.(int); return f }":                              says,
		"func F(m map[int]int, s []Flag) { _, s[0] = m[1] }":                                       says,
		"func F(m map[int]int) int { var f Flag; if _, f = m[1]; bool(f) { return 1 }; return 0 }": says,
		"func F(m map[int]int) bool { var f bool; _, f = m[1]; return f }":                         "",
		"func F(m map[int]int) Flag { _, ok := m[1]; return Flag(ok) }":                            "",
		"func F(m map[int]Flag) Flag { f, _ := m[1]; return f }":                                   "",
	} {
		refusedWith(t, want, flag+src, nil)
	}
}

// TestCallsKeptOnce: a call whose value nothing here holds still runs, once.
func TestCallsKeptOnce(t *testing.T) {
	const head = "package a\n\ntype T struct{ n int }\n\nfunc (t T) M() {}\n\n// @ requires owns(*c)\n// @ ensures owns(*c) && result != nil && owns(result.n)\nfunc mk(c *int) *T { return &T{} }\n\nfunc takef(f func()) { f() }\n\nfunc R() {\n\tc := 0\n\t"
	for _, line := range []string{
		"f := mk(&c).M\n\t_ = f", "takef(mk(&c).M)", "fs := []func(){mk(&c).M}\n\t_ = fs", "p := &mk(&c).n\n\t*p = 1",
	} {
		vpr, _ := translateOneBlind(t, head+line+"\n}\n")
		_, r, _ := strings.Cut(vpr, "\nmethod R(")
		if n := strings.Count(r, ":= mk("); n != 1 {
			t.Errorf("%q makes the call %d times:\n%s", line, n, r)
		}
	}
}

// TestClaimsBehindAName: what a contract says of its receiver counts however
// it is spelled: through a predicate, a pure function, or a share.
func TestClaimsBehindAName(t *testing.T) {
	const src = `// PKGPATH: gno.land/r/x/a
package a

type U struct{ id int }

type T struct {
	n, k int
	next *U
}

type I interface{ Go() }

func (t *T) Set(n int, u *U) { t.n, t.k, t.next = n, n, u }

/*@
predicate Own(t *T) { acc(t.n) }

pure func val(t *T) int
  requires acc(Own(t), wildcard)
{ unfolding acc(Own(t), wildcard) in t.n }

contract Zero() int
  requires SAYS
  ensures  SAYS
@*/

// @ requires f is Zero
// @ ensures true
func call(i I, f func() int) {
	i.Go()
	f()
}

// @ requires SELF
// @ ensures SELF
func (t *T) Get() int { return 0 }

// @ requires acc(t) && SELF
// @ ensures true
func R(i I, t *T) { call(i, t.Get) }
`
	for says, want := range map[string]bool{
		"acc(Own(self))": false,
		"acc(Own(self)) && (unfolding acc(Own(self)) in self.n == 0)":                  true,
		"acc(Own(self)) && val(self) == 0":                                             true,
		"acc(self.n) && acc(self.k) && acc(self.next) && *self == T{}":                 true,
		"acc(self.next) && self.next != nil && acc(self.next.id) && self.next.id == 0": true,
		"acc(self.k) && acc(self.n)":                                                   false,
	} {
		self := strings.ReplaceAll(says, "self", "t")
		vpr, _ := translateOneBlind(t, strings.NewReplacer("SAYS", says, "acc(t) && ", "", "SELF", self).Replace(src))
		if got := strings.Contains(vpr, "closureTag(opq_q0) != 1 ==> acc("); got != want {
			t.Errorf("%s: method value kept back=%v, want %v", says, got, want)
		}
	}
	for fn, want := range map[string]bool{"requires acc(t.T_n)": true, "requires Own(t)": true, "ensures result > 0": false} {
		if got := heapFuncs("function f(t: Ref): Int\n  "+fn+"\n", map[string]bool{"Own": false})["f"]; got != want {
			t.Errorf("%s: reads=%v, want %v", fn, got, want)
		}
	}
	for body, want := range map[string]bool{
		"acc(t.T_n) && acc(t.T_k, 1/2)":                         false,
		"acc(t.T_k) && acc(t.T_n, t.T_k == 0 ? none : write)":   true,
		"acc(t.T_k) && (t.T_k == 0 ? true : acc(t.T_n, write))": true,
	} {
		if got := predClaims("predicate Q(t: Ref) {\n  "+body+"\n}\n", nil)["Q"]; got != want {
			t.Errorf("%s: claims=%v, want %v", body, got, want)
		}
	}
}

// TestPromotedWriter: outside code reaches a hidden embedded type's methods.
func TestPromotedWriter(t *testing.T) {
	const base = "type base struct{ n int }\n\nfunc (x *base) SetV(n int) { x.n = n }\n\nfunc (x *base) set(n int) { x.n = n }\n\nfunc (x base) V() int { return x.n }\n\n"
	const get = "func (t *T) Get() T { return *t }\n\n"
	const says = "the method SetV of an embedded field"
	for src, want := range map[string]string{
		"// @ invariant T: t.base == base{}\ntype T struct{ base }":       says,
		"// @ invariant T(t): t.n == 0\ntype T struct{ base }":            "it reads no field of T through t",
		"// @ invariant T: t.k == 0\ntype T struct {\n\tbase\n\tk int\n}": "",
	} {
		refusedWith(t, want, get+base+src, nil)
	}
	refusedWith(t, "", get+"type base struct{ n int }\n\nfunc (x base) V() int { return x.n }\n\n// @ invariant T: t.k == 0\ntype T struct {\n\tbase\n\tk int\n}", nil)
}

// TestFixedFieldNeedsARealm: a field nothing here sets stays what it is only
// for a type a realm declares; a library's object may be overwritten whole.
func TestFixedFieldNeedsARealm(t *testing.T) {
	for path, want := range map[string]bool{"gno.land/r/x/a": true, "gno.land/p/x/a": false, "": false} {
		src := "package a\n\ntype tt struct{ n int }\n\ntype I interface{ Go() }\n\n/*@\npredicate Good(t *tt) { acc(t.n) && t.n == 0 }\n@*/\n\n// @ requires acc(Good(t))\n// @ ensures true\nfunc run(i I, t *tt) { i.Go() }\n"
		if path != "" {
			src = "// PKGPATH: " + path + "\n" + src
		}
		vpr, _ := translateOneBlind(t, src)
		if got := strings.Contains(vpr, "} acc(Good(opq_q0), old["); got != want {
			t.Errorf("%q: given back=%v, want %v", path, got, want)
		}
	}
}

// TestLibraryAnswersMayChange: a shipped function of a pointer or an interface
// asks for a ticket, or is a name the contracts give and no program reads.
func TestLibraryAnswersMayChange(t *testing.T) {
	names := []string{
		"grc20/reg.spec knownTeller", "grc20/token.spec tokName", "grc20/token.spec tokSymbol", "mux/router.spec muxQueryKey",
		"chain/banker.spec canonicalBanker", "chain/banker.spec btype", "chain/banker.spec bpkgaddr", "chain/banker.spec bpkgpath",
		"chain/banker_slice.spec canonicalBanker",
	}
	decl := regexp.MustCompile(`(?m)^(?:assume )?pure func (?:\((\w+ [^)]*)\) )?(\w+)\(([^)]*)\).*\n((?:[ \t]+\S.*\n|\{.*\n)*)`)
	looks := regexp.MustCompile(`\*|\[\]|map\[|\bany\b|\berror\b|Banker|Teller`)
	files, err := filepath.Glob("speclib/*/*.spec")
	if err != nil || len(files) == 0 {
		t.Fatal(err, len(files))
	}
	found := 0
	for _, f := range files {
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range decl.FindAllStringSubmatch(string(src), -1) {
			found++
			at := strings.TrimPrefix(filepath.ToSlash(f), "speclib/") + " " + m[2]
			if looks.MatchString(m[1]+","+m[3]) && !strings.Contains(m[4], "requires") && !slices.Contains(names, at) {
				t.Errorf("%s answers for an object that may change, and asks for no ticket", at)
			}
		}
	}
	if found < 100 {
		t.Fatalf("read only %d functions", found)
	}
}
