package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestLineDirectivePastTheEnd: a line number the file does not have is
// refused like any other line directive.
func TestLineDirectivePastTheEnd(t *testing.T) {
	const src = "package p\n\n//line x.gno:99999999\n// @ ensures result == 1\nfunc F() int { return 1 }\n"
	_, tr := readOf(t, map[string]string{"p.gno": src}, "p.gno")
	if got := strings.Join(tr.errs, "\n"); !strings.Contains(got, "a line directive") {
		t.Errorf("not refused: %q", got)
	}
}

// TestUnreadPromiseFile: promises in X.spec.gno count only with -spec, so a
// run that leaves the file out names it.
func TestUnreadPromiseFile(t *testing.T) {
	dir := t.TempDir()
	src, spec := filepath.Join(dir, "a.gno"), filepath.Join(dir, "a.spec.gno")
	for _, path := range []string{src, spec} {
		if err := os.WriteFile(path, []byte("package a\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if got := unreadSidecars([]string{src}); !slices.Equal(got, []string{spec}) {
		t.Errorf("not named: %v", got)
	}
	if got := unreadSidecars([]string{src, spec}); len(got) > 0 {
		t.Errorf("read as a package file, yet named: %v", got)
	}
	defer func(was string) { sidecarSpecFlag = was }(sidecarSpecFlag)
	sidecarSpecFlag = spec
	if got := unreadSidecars([]string{src}); len(got) > 0 {
		t.Errorf("given with -spec, yet named: %v", got)
	}
}

// TestConstantCarriesCode: a constant whose type has methods of ours hands
// those methods over like any other value of that type.
func TestConstantCarriesCode(t *testing.T) {
	const sink = `// PKGPATH: gno.land/r/demo/w
package w

// @ invariant a == b
var a, b int

type T int

type N int

const (
	X T = 1
	Y N = 1
)

func (T) Error() string {
	a++
	if a > 0 {
		panic("x")
	}
	b++
	return ""
}

func F(cur realm, g func(any)) int {
	CALL
	return a - b
}
`
	for call, bad := range map[string]bool{"g(X)": true, "g(X + 1)": true, "g(T(1))": true, "g(Y)": false, "g(1)": false} {
		_, tr := runTempRealms(t, map[string]string{"w.gno": strings.Replace(sink, "CALL", call, 1)}, "w.gno")
		if errs := strings.Join(tr.errs, "\n"); strings.Contains(errs, "which is given code") != bad || !bad && errs != "" {
			t.Errorf("%s: refused must be %v\n%s", call, bad, errs)
		}
	}
	const lib = "package num\n\ntype Giver interface{ Give() func() }\n\ntype K struct{}\n\ntype Q struct{}\n\ntype Doer interface{}\n\nfunc Go(v any) { v.(Giver).Give()() }\n"
	const top = `// PKGPATH: gno.land/r/demo/w
package w

import (
	"gno.land/p/demo/num"
	"gno.land/p/nt/avl/v0"
)

// @ use "avl/ledger"

var keep *avl.Tree

var cb func()

type T int

const X T = 1

func (T) Give() func() { return cb }

func Get() *avl.Tree { return keep }

func F(cur realm, f func()) {
	cb = f
	t := avl.NewTree()
	keep = t
	num.Go(X)
	_ = t.Get("a")
}
`
	_, tr := runTempRealms(t, map[string]string{
		"p/gno.land/p/demo/num/gnomod.toml": "module = \"gno.land/p/demo/num\"\ngno = \"0.9\"\n",
		"p/gno.land/p/demo/num/num.gno":     lib,
		"w.gno":                             top,
	}, "w.gno")
	if errs := strings.Join(tr.errs, "\n"); !strings.Contains(errs, "the model in use says what") {
		t.Errorf("a constant given to a library beside a tree is not refused: %q", errs)
	}
}

// TestBareInterfaceCompared: the VM drops the conversion in any(nil) == p and
// any(1) == x, so nil gets p's type and the constant none.
func TestBareInterfaceCompared(t *testing.T) {
	const top = "package p\n\ntype P struct{ n int }\n\n"
	refusedOrNot(t, top, "the VM drops the conversion", map[string]bool{
		"func F(p *P) bool { return any(nil) == p }":                                          true,
		"func F(x any) bool { return x != any(1) }":                                           true,
		"func F(x any) bool { return any(any(\"a\")) == x }":                                  true,
		"func F(x any) int {\n\tswitch x {\n\tcase any(1):\n\t\treturn 1\n\t}\n\treturn 0\n}": true,
		"func F(x any) bool { y := any(1); return x == y }":                                   false,
		"func F(x any, n int) bool { return x == any(n) }":                                    false,
		"func F(x any) bool { return x == nil }":                                              false,
	})
}

// TestStartValueUnderARule: a first value runs before init makes the rule true,
// so it may not run code that takes the rule as given.
func TestStartValueUnderARule(t *testing.T) {
	const head = "// @ invariant late == 5\nvar late int\n\nfunc init() { late = 5 }\n\ntype T struct{}\n\n// @ ensures result == 5\nfunc (T) Get() int { return late }\n\n" +
		"type I interface{ Get() int }\n\nfunc fi(i I) int { return i.Get() }\n\nfunc seven() int { return 7 }\n\ntype plain struct{ n int }\n\n"
	for start, bad := range map[string]bool{
		"T{}.Get()": true, "fi(T{})": true, "T.Get(T{})": true, "any(T{}).(I).Get()": true, "errors.New(\"x\")": false, "seven()": false, "plain{1}.n": false,
	} {
		src := head + "var v = " + start
		if strings.Contains(start, "errors") {
			src = "import \"errors\"\n\n" + src
		}
		want := ""
		if bad {
			want = "no rule holds there yet"
		}
		refusedWith(t, want, src, nil)
	}
	refusedWith(t, "no rule holds there yet", "type T struct{ n, m int }\n\n// @ invariant T(t): t.n == t.m\n\n// @ ensures result == 0\nfunc Use(t *T) int { return t.n - t.m }\n\nvar v = Use(&T{3, 0})", nil)
}

// TestPromisesApartAreInferredFrom: what a -spec file promises is known before
// the inference runs, as the source's own lines are.
func TestPromisesApartAreInferredFrom(t *testing.T) {
	dir := t.TempDir()
	spec := filepath.Join(dir, "p.spec.gno")
	if err := os.WriteFile(spec, []byte("package p\n\n// @ nopanic\n// @ ensures result == 7\nfunc F(n int) int\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	defer func(was string) { sidecarSpecFlag = was }(sidecarSpecFlag)
	sidecarSpecFlag = spec
	refusedWith(t, "nopanic needs a decreases clause on recursion in F", "func F(n int) int { return F(n) + 1 }", nil)
}

// TestStringRuleBesideNumberKeys: [1]int{300} is no string, yet a map keyed by
// such lists reads like one keyed by strings.
func TestStringRuleBesideNumberKeys(t *testing.T) {
	const f = "// @ requires reads(m)\n// @ requires forall s string :: {has(m, s)} len(s) == 1 && !has(m, s) ==> s[0] <= 255\n// @ ensures result == 5\n" +
		"func B(m map[string]int) int {\n\tm2 := map[KEY]int{}\n\t_ = m2\n\treturn 5\n}"
	for key, want := range map[string]string{"[1]int": "has lists of numbers for keys", "[1]byte": "", "string": "", "int": ""} {
		refusedWith(t, want, strings.Replace(f, "KEY", key, 1), nil)
	}
}
