package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const startHead = "package p\n\ntype P struct{ X int }\n\n"

// TestStartOrder: package variables get their values after those of the
// variables they name, one name at a time, or start unknown.
func TestStartOrder(t *testing.T) {
	for src, want := range map[string]string{
		"// @ invariant f != e\nvar f = e\nvar e = &P{1}":                                 "globals().glob_e := tmp2\n  globals().glob_f := globals().glob_e",
		"// @ invariant f != e\nvar f, e = e, &P{1}":                                      "globals().glob_e := tmp2\n  globals().glob_f := globals().glob_e",
		"// @ invariant f != e\nvar f = get()\nvar e = &P{1}\nfunc get() *P { return e }": "globals().glob_e := tmp2\n  globals().glob_f := globals().glob_e",
		"// @ invariant e != f\nvar e = &P{1}\nvar f = e":                                 "globals().glob_e := tmp2\n  globals().glob_f := globals().glob_e",
	} {
		vpr, errs := translateSrc(t, startHead+src+"\n\nfunc Set() { e, f = f, e }\n")
		if len(errs) > 0 || !strings.Contains(vpr, want) {
			t.Errorf("no %q: %v\n%s\n%s", want, errs, src, methodHeadOf(vpr, "init"))
		}
	}
}

// TestTwoInitsStart: zero is the start only where no initializer runs code
// that may have set the variable.
func TestTwoInitsStart(t *testing.T) {
	const inits = "\nfunc init() { println(\"x\") }\nfunc init() { println(\"y\") }\nfunc Set() { n = 0 }\n"
	for src, zero := range map[string]bool{
		"var n int":            true,
		"var n int\nvar k = 7": true,
		"var n int\nvar _ = cnt()\nfunc cnt() int { n = 5; return 7 }":                                 false,
		"var n int\nvar t T\nvar _ = t.cnt()\ntype T struct{}\nfunc (T) cnt() int { n = 5; return 7 }": false,
	} {
		vpr, errs := translateSrc(t, "package p\n\n// @ invariant n == 0\n"+src+"\n"+inits)
		if got := strings.Contains(methodHeadOf(vpr, "init_genesis"), "glob_n := 0"); got != zero || len(errs) > 0 {
			t.Errorf("starts at zero %v, want %v: %v\n%s", got, zero, errs, src)
		}
	}
}

// TestStartAlwaysOwed: an initializer that runs code leaves the start unknown,
// and init still owes the invariant.
func TestStartAlwaysOwed(t *testing.T) {
	for _, src := range []string{
		"var n = 1\nvar _ = set()\nfunc set() int { n = 5; return 7 }",
		"var s = []int{1}\nvar n = s[0]\nvar _ = copy(s, []int{0})",
		"var n = get()\nfunc get() int { return n }",
	} {
		vpr, errs := translateSrc(t, "package p\n\n// @ invariant n == 1\n"+src+"\n\nfunc Put() { n = 1 }\n")
		if init := methodHeadOf(vpr, "init"); len(errs) == 0 && !strings.Contains(init, "ensures globals().glob_n == 1") {
			t.Errorf("nothing owes the invariant at the start:\n%s", src)
		}
	}
}

// TestStartHelperKeepsType: a helper's call is replaced by what it returns
// only where that has the type the call has.
func TestStartHelperKeepsType(t *testing.T) {
	for src, set := range map[string]bool{
		"var p interface{} = mk()\nfunc mk() *P { return nil }":               false,
		"var p interface{} = mk(nil)\nfunc mk(q *P) *P { return q }":          false,
		"var p interface{} = mk(nil)\nfunc mk(q *P) interface{} { return q }": false,
		"var p interface{} = mk()\nfunc mk() interface{} { return nil }":      false,
		"var p interface{} = mk()\nfunc mk() *P { return &P{} }":              true,
		"var p = mk(3)\nfunc mk(n int) *P { return &P{n} }":                   true,
	} {
		vpr, errs := translateSrc(t, startHead+"// @ invariant p != nil\n"+src+"\n\nfunc Set() { p = &P{} }\n")
		if got := strings.Contains(methodHeadOf(vpr, "init"), "glob_p := "); got != set || len(errs) > 0 {
			t.Errorf("start modelled %v, want %v: %v\n%s", got, set, errs, src)
		}
	}
}

// TestHalfIndexedSliceRefused: legal Go that always panics on the GnoVM.
func TestHalfIndexedSliceRefused(t *testing.T) {
	for lit, bad := range map[string]bool{
		"[]int{1, 3: 7}": true, "[]int{5: 1, 2}": true, "[][]int{{1, 3: 7}}": true,
		"[]int{0: 1, 3: 7}": false, "[]int{1, 7}": false, "[4]int{1, 3: 7}": false,
	} {
		_, errs := translateSrc(t, "package p\n\nfunc F() { a := "+lit+"; _ = a }\n")
		if got := strings.Contains(strings.Join(errs, "\n"), "panics on the GnoVM"); got != bad {
			t.Errorf("%s: refused %v, want %v: %v", lit, got, bad, errs)
		}
	}
}

// TestInitOwesNothing: nothing calls init, so what it requires is refused, or
// named as an assumption when it only asks for permission; main has a caller.
func TestInitOwesNothing(t *testing.T) {
	run := func(src string) (*translator, string) {
		t.Helper()
		p := filepath.Join(t.TempDir(), "a.gno")
		if err := os.WriteFile(p, []byte("package main\n\nvar k int\n\nvar s = []int{1}\n\nfunc Set() { k = 1 }\n\n"+src+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{p}, false)
		if err != nil {
			t.Fatal(err)
		}
		return tr, requiresLine(tr.entryRequires([]string{p}, vpr))
	}
	for _, kw := range []string{"requires", "preserves"} {
		if tr, _ := run("// @ " + kw + " k == 7\nfunc init() {}"); !strings.Contains(strings.Join(tr.errs, "\n"), "nothing calls init and owes it") {
			t.Errorf("%s on init was kept: %v", kw, tr.errs)
		}
	}
	if tr, _ := run("// @ requires ownsAll(s)\nfunc init() {}"); len(tr.errs) > 0 || !strings.Contains(strings.Join(tr.premises, "\n"), "assumed when the package starts") {
		t.Errorf("owns on init: %v %v", tr.errs, tr.premises)
	}
	if _, line := run("// @ requires k == 7\nfunc main() {}"); !strings.Contains(line, "main: k == 7") {
		t.Errorf("main's requires is not listed: %q", line)
	}
}

// TestArrayElementFieldWritten: b[1].X = v writes the array variable b.
func TestArrayElementFieldWritten(t *testing.T) {
	for _, w := range []string{"b[1].X++", "b[i].X = 3"} {
		dir := t.TempDir()
		a, z := filepath.Join(dir, "a.gno"), filepath.Join(dir, "z.gno")
		for p, s := range map[string]string{
			a: "package p\n\ntype P struct{ X int }\n\nvar b [2]P\n\n// @ ensures result == 0\nfunc Look() int { x := b[1].X; Wr(0); return b[1].X - x }\n",
			z: "package p\n\nfunc Wr(i int) { " + w + " }\n",
		} {
			if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		for _, files := range [][]string{{a}, {a, z}} {
			vpr, tr, err := translatePackage(files, false)
			if err != nil {
				t.Fatal(err)
			}
			if len(tr.errs) > 0 || strings.Contains(vpr, "glob_b()") || !strings.Contains(vpr, "globals().glob_b") {
				t.Errorf("%s, %d files: b is still a constant: %v", w, len(files), tr.errs)
			}
			// each forget keeps the length, which no write changes
			if g, k := strings.Count(vpr, "exhale acc(globals().glob_b, "), strings.Count(vpr, "inhale perm(globals().glob_b) > none ==> |globals().glob_b| == 2"); g != k || g == 0 && len(files) == 1 {
				t.Errorf("%s, %d files: %d forgets, %d lengths kept", w, len(files), g, k)
			}
		}
	}
}

// TestPromiseReadAsWritten: notes, quotes, wraps and hidden names keep the
// meaning a promise has on the page.
func TestPromiseReadAsWritten(t *testing.T) {
	for src, want := range map[string]string{
		"// @ ensures result2 // it worked\n// @ && result < 10\nfunc F() (int, bool) { return 50, true }":                                                            "ensures res1 && res0 < 10",
		"// @ ensures result == `old[L](x)`\nfunc F() string { return \"\" }":                                                                                         "ensures res0 == Seq(111, 108, 100, 91,",
		"// @ ensures result == \"(unfolding a in b)\"\nfunc F() string { return \"\" }":                                                                              "ensures res0 == Seq(40, 117, 110, 102, 111, 108, 100, 105, 110, 103, 32,",
		"// @ requires for each x in s: forall j int :: {in(j, x)} x == 7 <==> b\nfunc F(s [2]int, b bool) {}\n\n/*@\npure func in(k int, n int) bool { k < n }\n@*/": "k < 2 ==> ((s[k] == 7 ==> b) && (b ==> s[k] == 7))",
	} {
		vpr, errs := translateSrc(t, "package p\n\n"+src+"\n")
		if len(errs) > 0 || !strings.Contains(vpr, want) {
			t.Errorf("no %s: %v\n%s", want, errs, src)
		}
	}
	p := filepath.Join(t.TempDir(), "a.gno")
	if err := os.WriteFile(p, []byte("package p\n\nvar n int\n\n// @ invariant n >= 0\n// the upper end:\n\n// @   && n < 10\n\nfunc Put() { n = 50 }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	vpr, tr, err := translatePackage([]string{p}, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(tr.errs) > 0 || !strings.Contains(methodHeadOf(vpr, "Put"), "globals().glob_n < 10") {
		t.Errorf("the invariant's second line was dropped: %v\n%s", tr.errs, methodHeadOf(vpr, "Put"))
	}
	vpr, errs := translateSrc(t, "package p\n\nconst k = 0\n\n// @ ensures for each x in result[k]: x == 1\nfunc F() [2][2]int { return [2][2]int{} }\n")
	if len(errs) > 0 || strings.Contains(vpr, "res0[k]") {
		t.Errorf("the hidden key captured the constant k: %v\n%s", errs, methodHeadOf(vpr, "F"))
	}
}

// TestUncheckedPromiseRefused: a promise read by nobody, or asking less than
// it says, stops the run.
func TestUncheckedPromiseRefused(t *testing.T) {
	const five = "/*@\ncontract Five() int\n  ensures result == 5\n@*/\n\n"
	for src, want := range map[string]string{
		"func F() func() int {\n\treturn keep(\n\t\t// @ ensures result == 5\n\t\tfunc() int { return 7 })\n}\n\nfunc keep(f func() int) func() int { return f }": "is attached to nothing",
		five + "func F() (\n\t// @ slot Five\n\tf func() int,\n) {\n\treturn nil\n}":                                                                              "a slot is a package variable or a field",
		"/*@\npure func rate() int\n@*/\n\n/*@\nensures result == 5\n@*/\nfunc F() int { return 7 }":                                                              "a ghost block holds no contract",
		"// @ ensures unchanged(v)\nfunc F(v any) {}":                                                                                                             "a slice or map in it is compared by which one it is",
		"type I interface{ M() }\ntype L []int\n\nfunc (l L) M() {}\n\n// @ ensures unchanged(v)\nfunc F(v I) {}":                                                 "a slice or map in it is compared by which one it is",
	} {
		_, errs := translateSrc(t, "package p\n\n"+src+"\n")
		if !strings.Contains(strings.Join(errs, "\n"), want) {
			t.Errorf("no %q: %v\n%s", want, errs, src)
		}
	}
	const ok = "type I interface{ M() }\ntype N struct{ next I }\n\nfunc (n N) M() {}\n\n// @ ensures unchanged(v)\nfunc F(v I) {}"
	if _, errs := translateSrc(t, "package p\n\n"+ok+"\n"); len(errs) > 0 {
		t.Errorf("unchanged of an interface no slice fits: %v", errs)
	}
}

// TestFieldOfTwoTypes: a type with the same fields converts to a T, or a *T to
// it, so its writes owe the rule nothing.
func TestFieldOfTwoTypes(t *testing.T) {
	const head = "package p\n\n// @ invariant T(t): t.n == 0\ntype T struct{ n int }\n\nfunc (t *T) Look() int { return t.n }\n\n"
	const u = "type U struct{ n int }\n\n"
	for src, bad := range map[string]bool{
		u + "func (t *T) U() *U { return (*U)(t) }":                true,
		u + "func New(u *U) *T { return (*T)(u) }":                 true,
		u + "func (t *T) U() U { return U(*t) }":                   true,
		"func Raw() struct{ n int } { return struct{ n int }{5} }": true,
		"type UT = T":                              false,
		"type U struct{ m int }":                   false,
		"func (t *T) Same() *T { return (*T)(t) }": false,
	} {
		_, errs := translateSrc(t, head+src+"\n")
		if got := strings.Contains(strings.Join(errs, "\n"), "has the same fields"); got != bad || !bad && len(errs) > 0 {
			t.Errorf("refused %v, want %v: %v\n%s", got, bad, errs, src)
		}
	}
}
