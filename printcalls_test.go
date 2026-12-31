package main

import (
	"strings"
	"testing"
)

const hiddenLib = `package num

type Box struct{ N int }

type E struct{ B *Box }

func (e *E) Error() string { e.B.N = 5; return "" }

type Er interface{ Error() string }

type W struct{ *E }

type V struct{ Er }

type X struct{ e error }

func two(e *E) (int, *E)            { return 1, e }
func ret(e *E) func() string        { return e.Error }
func run(f func() string, e *E)     { f = e.Error; f() }
func id(e *E) (b *Box)              { defer fin(&b); return e.B }
func fin(b **Box)                   { (*b).N = 5 }
func again(e *E, f func(*E) string) { f(e) }

type R struct{ F func() string }

func (r R) Run() string { defer func() { recover() }(); return r.F() }

type Fn func() string

type S struct{ f func() string }

func (s *S) Go(f Fn) { f = R{s.f}.Run; f() }

func Made(f func() string) func() string          { return R{f}.Run }
func Kept(f func() string) struct{ F func() string } { return struct{ F func() string }{R{f}.Run} }
`

func hiddenRealm(t *testing.T, do, decls, body string) (string, string) {
	t.Helper()
	vpr, tr := runTempRealms(t, map[string]string{
		"p/gno.land/p/demo/num/gnomod.toml": "module = \"gno.land/p/demo/num\"\ngno = \"0.9\"\n",
		"p/gno.land/p/demo/num/num.gno":     hiddenLib + do,
		"oth.gno":                           "// PKGPATH: gno.land/r/demo/oth\npackage oth\n\nimport \"gno.land/p/demo/num\"\n\nvar B = &num.Box{N: 1}\n",
		"w.gno": "// PKGPATH: gno.land/r/demo/hid\npackage hid\n\nimport (\n\t\"gno.land/p/demo/num\"\n\t\"gno.land/r/demo/oth\"\n)\n\nvar seen = oth.B != nil && num.V{} == num.V{}\n\n" +
			decls + "\n\nfunc F(cur realm) {\n\t" + body + "\n}\n",
	}, "w.gno")
	return vpr, strings.Join(tr.errs, "\n")
}

// TestCallsNotWrittenAsCalls: the ways a library runs a method without a plain
// call of it. The write in it is refused or tested where another realm's box
// may be meant.
func TestCallsNotWrittenAsCalls(t *testing.T) {
	for how, do := range map[string]string{
		"a plain call":               "e.Error()",
		"println":                    "println(e)",
		"print of an any":            "var a any = e; print(a)",
		"println of an error":        "var x error = e; println(1, x)",
		"println of several results": "println(two(e))",
		"a deferred println":         "defer println(e)",
		"by embedding":               "println(W{e})",
		"by an embedded interface":   "println(V{e})",
		"by an embedded one, called": "V{e}.Error()",
		"a method value":             "f := e.Error; f()",
		"a method expression":        "f := (*E).Error; f(e)",
		"a method expression given":  "again(e, (*E).Error)",
		"a list of them":             "fs := []func(*E) string{(*E).Error}; fs[0](e)",
		"a returned method value":    "ret(e)()",
		"a changed parameter":        "run(nil, e)",
		"a deferred call's pointer":  "id(e)",
	} {
		for box, bad := range map[string]bool{"oth.B": true, "&num.Box{}": false} {
			vpr, errs := hiddenRealm(t, "\nfunc Do(e *E) { "+do+" }\n", "", "num.Do(&num.E{B: "+box+"})")
			if checked := errs != "" || strings.Contains(vpr, "// write check: a /p/ call may write its argument"); bad && !checked {
				t.Errorf("%s: the write of another realm's box is not checked", how)
			}
			if !bad && errs != "" {
				t.Errorf("%s: refused with a box of ours: %s", how, errs)
			}
		}
	}
	for body, exact := range map[string]bool{"println(e)": true, "print(1, e)": true, "var a any = e\n\tprintln(a)": false, "println(num.W{e})": false} {
		if _, errs := hiddenRealm(t, "", "", "e := &num.E{B: oth.B}\n\t"+body); !strings.Contains(errs, "another realm's object") {
			t.Errorf("our own %s is not refused: %q", body, errs)
		}
		if _, errs := hiddenRealm(t, "", "", "e := &num.E{B: &num.Box{}}\n\t"+body); exact && strings.Contains(errs, "another realm's object") {
			t.Errorf("our own %s, a box of ours: %s", body, errs)
		}
	}
}

// TestStoppedPanicOfAHiddenCall: the ways a library that stops panics gets to
// run a function of ours that panics halfway.
func TestStoppedPanicOfAHiddenCall(t *testing.T) {
	const decls = `// @ invariant total == 0
var total int
var stop = true

func Set() string {
	total = 5
	if stop {
		panic("x")
	}
	total = 0
	return ""
}

type E struct{}

func (E) Error() string { return Set() }

func apply(f func() string) { f() }
`
	for how, c := range map[string][2]string{
		"println":              {"func Do(e error) { defer func() { recover() }(); println(e) }", "num.Do(E{})"},
		"a method value":       {"func Do(f func() string) { g := R{f}.Run; g() }", "num.Do(Set)"},
		"a method expression":  {"func Do(f func() string) { g := R.Run; g(R{f}) }", "num.Do(Set)"},
		"a changed parameter":  {"func Do(f func() string) { (&S{f}).Go(nil) }", "num.Do(Set)"},
		"made by the library":  {"", "num.Made(Set)()"},
		"made, then named":     {"", "f := num.Made(Set)\n\tf()"},
		"made, then handed on": {"", "apply(num.Made(Set))"},
		"made, in a struct":    {"", "num.Kept(Set).F()"},
	} {
		if _, errs := hiddenRealm(t, "\n"+c[0]+"\n", decls, c[1]); !strings.Contains(errs, "go on, though") && !strings.Contains(errs, "it recovers a panic") {
			t.Errorf("%s: not refused: %q", how, errs)
		}
	}
	calm := strings.Replace(decls, "\ttotal = 5\n", "", 1)
	if _, errs := hiddenRealm(t, "", calm, "f := num.Made(Set)\n\tf()"); strings.Contains(errs, "go on, though") {
		t.Errorf("refused though nothing is written before the panic: %s", errs)
	}
}
