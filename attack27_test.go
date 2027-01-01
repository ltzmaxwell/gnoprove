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
