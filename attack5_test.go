package main

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// refusedWith: translating src in a package of files refuses with want, or
// refuses nothing when want is "".
func refusedWith(t *testing.T, want, src string, files map[string]string) {
	t.Helper()
	dir := t.TempDir()
	files = maps.Clone(files)
	if files == nil {
		files = map[string]string{}
	}
	files["p.gno"] = "package p\n\n" + src + "\n"
	for _, name := range slices.Sorted(maps.Keys(files)) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(files[name]), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	_, tr, err := translatePackage([]string{filepath.Join(dir, "p.gno")}, false)
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Join(tr.refusals(), "\n")
	if want == "" && got != "" || !strings.Contains(got, want) {
		t.Errorf("want %q, got %q for\n%s", want, got, src)
	}
}

// TestTextAfterBody: what follows a ghost body's brace is read or refused.
func TestTextAfterBody(t *testing.T) {
	const use = "\n@*/\n\n// @ ensures result == Pos(n)\nfunc F(n int) int { return n }"
	for src, want := range map[string]string{
		"pure func Pos(x int) int { x }\n  ensures result > 0":   "after the closing brace, which is unsupported",
		"pure func Pos(x int) int { x } ensures result > 0":      "after the closing brace, which is unsupported",
		"pure func Pos(x int) int\n  ensures result == x\n{ x }": "",
		"pure func Pos(x int) int { x } // a note":               "",
	} {
		refusedWith(t, want, "/*@\n"+src+use, nil)
	}
}

// TestRulesNeedEveryFile: a rule or a slot is refused while a file of the
// package that may break it is not in the run.
func TestRulesNeedEveryFile(t *testing.T) {
	const rule = "var n int\n\n// @ rule Mono: n >= old(n)\n\nfunc Up() { n = n }"
	const slot = "/*@\ncontract C() int\n  ensures result == 5\n@*/\n\n// @ slot C\nvar h func() int\n\nfunc F() int { return h() }"
	other := map[string]string{"q.gno": "package p\n\nfunc Down() { n-- }\n"}
	fills := map[string]string{"q.gno": "package p\n\nfunc init() { h = func() int { return 7 } }\n"}
	refusedWith(t, "unsupported: the rule `Mono", rule, other)
	refusedWith(t, "", rule, map[string]string{"q.gno": "package p\n\ntype T struct{}\n"})
	refusedWith(t, "unsupported: `slot C` on h", slot, fills)
	refusedWith(t, "", slot, nil)
}

// TestTypeRuleLeaks: each way a T gets out with no entry answering for it.
func TestTypeRuleLeaks(t *testing.T) {
	const head = "// @ invariant T(t): t.n == 0\ntype T struct{ n int }\n\n// @ requires t != nil\nfunc Look(t *T) int { return t.n }\n\n"
	for src, want := range map[string]string{
		"func Mk() **T { t := &T{3}; return &t }":                                "every T to be a direct receiver",
		"func Bad() { panic(&T{3}) }":                                            "hands on a",
		"func Bad() { panic([]*T{{3}}) }":                                        "hands on a",
		"type E struct{ t *T }\nfunc Bad() { panic(E{&T{3}}) }":                  "hands on a",
		"func Bad() { var e any = &T{3}; panic(e) }":                             "hands on a",
		"func Bad() { panic(\"no\") }":                                           "",
		"func Bad(e error) { panic(e) }":                                         "",
		"func New() *T { return &T{} }":                                          "",
		"func sum(ts []int) (n int) { for _, x := range ts { n += x }; return }": "",
	} {
		refusedWith(t, want, head+src, nil)
	}
}

// TestTypeRuleSharedMemory: a rule may read a T's own fields, not what a
// copy of the T shares with it.
func TestTypeRuleSharedMemory(t *testing.T) {
	for src, want := range map[string]string{
		"// @ invariant T(t): t.m != nil && len(t.m) == t.n\ntype T struct { m map[string]int; n int }":                                               "it reads what t.m points at",
		"// @ invariant T(t): t.p != nil && owns(*t.p) && *t.p == 0\ntype T struct{ p *int }":                                                         "it reads what t.p points at",
		"// @ invariant T(t): len(t.s) == t.n\ntype T struct { s []int; n int }":                                                                      "",
		"// @ invariant T(t): t.p != nil\ntype T struct{ p *int }":                                                                                    "",
		"type S string\n\n// @ pure\nfunc (s S) Ok() bool { return s != \"\" }\n\n// @ invariant T(t): t.s == \"\" || t.s.Ok()\ntype T struct{ s S }": "",
	} {
		refusedWith(t, want, src+"\n\n// @ requires t != nil\nfunc Look(t *T) int { return 1 }", nil)
	}
}

// TestInvariantAboutCaller: who called is another value in the next one.
func TestInvariantAboutCaller(t *testing.T) {
	const head = "import \"chain/runtime/unsafe\"\n\n// @ use \"std/realm\"\n\n"
	const tail = "\nvar a address\n\nfunc init() { a = unsafe.OriginCaller() }"
	refusedWith(t, "it reads originCaller()", head+"// @ invariant a == originCaller()"+tail, nil)
	refusedWith(t, "it reads previousRealm()", head+"// @ invariant a == previousRealm().Address()"+tail, nil)
}

// TestPointerToAnotherType: the VM gives the place the type written there.
func TestPointerToAnotherType(t *testing.T) {
	const head = "type my int\ntype A struct{ n int }\ntype B struct{ n int }\ntype alias = A\n\n"
	for src, want := range map[string]string{
		"func F(p *int) *my { return (*my)(p) }":     "converting a *int to *my is unsupported",
		"func F(p *A) *B { return (*B)(p) }":         "converting a *A to *B is unsupported",
		"func F(p *A) *A { return (*A)(p) }":         "",
		"func F(p *A) *alias { return (*alias)(p) }": "",
		"func F(a A) B { return B(a) }":              "",
	} {
		refusedWith(t, want, head+src, nil)
	}
	refusedWith(t, "the conversion to (*B) at q.gno", head+"func F() int { return 1 }",
		map[string]string{"q.gno": "package p\n\nfunc G(p *A) *B { return (*B)(p) }\n"})
}

// TestImportedRetype: a library's conversion counts where the package can
// reach it: by a call, a function value, a variable or an interface.
func TestImportedRetype(t *testing.T) {
	const lib = `package retag

type my int

func Three(p *int) { *(*my)(p) = 3 }
func By(p *int)    { Three(p) }
func One() int     { return 1 }

var Kept = Three

type W struct{}

func (W) Put(p *int) { By(p) }
func (W) Get() int   { return 1 }
`
	for src, want := range map[string]string{
		"func F() { x := 0; retag.Three(&x) }":                                                   "Three may run the conversion to (*my)",
		"func F() { x := 0; retag.By(&x) }":                                                      "By may run",
		"func F() { x := 0; g := retag.By; g(&x) }":                                              "By may run",
		"func F() { x := 0; retag.Kept(&x) }":                                                    "Kept may run",
		"func F() { x := 0; retag.W{}.Put(&x) }":                                                 "Put may run",
		"func F() int { return retag.One() + retag.W{}.Get() }":                                  "",
		"type P interface{ Put(p *int) }\n\nfunc F() { var p P = retag.W{}; x := 0; p.Put(&x) }": "Put may run",
	} {
		_, tr := runTempRealms(t, map[string]string{
			"w.gno":                               "// PKGPATH: gno.land/r/demo/wit\npackage wit\n\nimport \"gno.land/p/demo/retag\"\n\n" + src + "\n",
			"p/gno.land/p/demo/retag/retag.gno":   lib,
			"p/gno.land/p/demo/retag/gnomod.toml": "module = \"gno.land/p/demo/retag\"\ngno = \"0.9\"\n",
		}, "w.gno")
		if got := strings.Join(tr.refusals(), "\n"); want == "" && strings.Contains(got, "may run") || !strings.Contains(got, want) {
			t.Errorf("want %q, got %q for\n%s", want, got, src)
		}
	}
}

// TestLiteralKeyIsVariable: a map literal's key is a use of a variable to
// each pass that asks where a name is read.
func TestLiteralKeyIsVariable(t *testing.T) {
	for _, c := range []struct{ src, fn, want string }{
		// A result read by a later one is written last.
		{"func G() (n, r int) {\n\tn = 5\n\treturn 7, map[int]int{n: 1}[5]\n}", "G", "n := 7\n  r := tmp1"},
		// A captured x and a later x are two variables.
		{"func D() (r int) {\n\tb := true\n\tif b {\n\t\tx := 5\n\t\tdefer func() { r = map[int]int{x: 9}[5] }()\n\t}\n\tif b {\n\t\tx := 6\n\t\tx++\n\t}\n\treturn 1\n}", "D", "x_s := 6"},
	} {
		vpr, errs := translateSrc(t, "package p\n\n"+c.src+"\n")
		if _, m, _ := strings.Cut(vpr, "\nmethod "+c.fn+"("); len(errs) > 0 || !strings.Contains(m, c.want) {
			t.Errorf("no %q: %v\n%s", c.want, errs, m)
		}
	}
}

// TestResultBesideParameter: with unnamed results, a parameter called result
// makes the word mean two things.
func TestResultBesideParameter(t *testing.T) {
	const c = "// @ ensures result > 0\n"
	refusedWith(t, "result is the unnamed result here and also a parameter", c+"func F(result int) (int, int) { return 1, 2 }", nil)
	refusedWith(t, "result is the unnamed result here and also a parameter", c+"func F(result int) int { return 1 }", nil)
	refusedWith(t, "", c+"func F(result int) (a, b int) { return 1, 2 }", nil)
}

// TestRulesFileDiffers: a rules file is read against the source only where
// the two say the same.
func TestRulesFileDiffers(t *testing.T) {
	prev := sidecarSpecFlag
	defer func() { sidecarSpecFlag = prev }()
	for _, c := range []struct{ src, spec, want string }{
		{"const Max = 100\n\nfunc F() int { return 50 }", "const Max = 10\n\n// @ ensures result <= Max\nfunc F() int", "Max is `10` here and `100` in the source: refused"},
		{"const Max = 100\n\nfunc F() int { return 50 }", "const Max = 100\n\n// @ ensures result <= Max\nfunc F() int", ""},
		{"type T struct{ f func(_, n int) (r bool) }\n\nfunc F(g func(k string)) int { return 1 }", "type T struct{ f func(int, int) bool }\n\n// @ ensures result == 1\nfunc F(g func(string)) int", ""},
		{"type T struct{ f func(_, n int) bool }\n\nfunc F() int { return 1 }", "type T struct{ f func(int) bool }\n\n// @ ensures result == 1\nfunc F() int", "T.f is `func(int) bool` here and `func(int, int) bool` in the source: refused"},
		{"var n int\n\nfunc init() { n = 1 }\n\nfunc init(cur realm) { n = 2 }", "// @ ensures true\nfunc init()\n\n// @ ensures true\nfunc init_2(cur realm)", ""},
		{"func F(a int) (x int, y int) { return 1, a }", "// @ ensures y == a\nfunc F(a int) (y int, x int)", "F: refused, result 1 is named"},
		{"var m = 50\n\nfunc F() int { return 1 }", "const m = 10\n\n// @ ensures result <= m\nfunc F() int", "m is `10` here and `a variable` in the source: refused"},
		{"const m = len([...]int{1, 2, 3})\n\nfunc F() int { return 3 }", "const m = len([...]int{1})\n\n// @ ensures result <= m\nfunc F() int", "in the source: refused"},
		{"type ID int\n\nfunc F() any { return ID(5) }", "type ID = int\n\n// @ ensures result == any(ID(5))\nfunc F() any", "ID is `= int` here and `int` in the source: refused"},
		{"// @ pure\nfunc L() int { return 50 }\n\nfunc F() int { return 40 }", "func L() int { return 10 }\n\n// @ ensures result <= L()\nfunc F() int", "the body of L is `return 10` here"},
		{"const Fee = 5\n\nfunc F(Fee int) int { return Fee }", "const Fee = 5\n\n// @ ensures result == Fee\nfunc F(int) int", "`Fee` in its promises is a name the source gives"},
		{"const Fee = 5\n\nfunc F(n int) (Fee int) { return n }", "const Fee = 5\n\n// @ ensures Fee == n\nfunc F(n int) int", "`Fee` in its promises is a name the source gives"},
		{"type C struct{ n int }\n\nfunc (c *C) F() int { return 1 }", "type C struct{ n int }\n\n// @ ensures result == 1\nfunc (c C) F() int", "its receiver is (C) here and (*C) in the source"},
		{"func F() int { return 1 }", "// @ ensures(result == 1)\nfunc F() int", "write a space after `ensures`"},
		{"func F() int { return 1 }", "// @ ensures result == 1\nfunc F() int\n\n// @ ensures result == 1\nfunc F() int", "F is written twice: refused"},
	} {
		dir := t.TempDir()
		p, spec := filepath.Join(dir, "p.gno"), filepath.Join(dir, "p.spec.gno")
		for f, s := range map[string]string{p: c.src, spec: c.spec} {
			if err := os.WriteFile(f, []byte("package p\n\n"+s+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		sidecarSpecFlag = spec
		_, tr, err := translatePackage([]string{p}, false)
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(tr.refusals(), "\n"); c.want == "" && got != "" || !strings.Contains(got, c.want) {
			t.Errorf("want %q, got %q for\n%s", c.want, got, c.spec)
		}
	}
}
