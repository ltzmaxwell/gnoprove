package main

import (
	"strings"
	"testing"
)

// TestTypeRuleHandedOn: a T handed to code the package does not know must stay
// as good as it was then: the package may not write to it afterwards.
func TestTypeRuleHandedOn(t *testing.T) {
	const head = "// @ invariant T(t): t.n == 0\ntype T struct{ n int }\n\n// @ requires t != nil\nfunc Look(t *T) int { return t.n }\n\n" +
		"type S interface{ Take(t *T); Any(v any) }\n\n// @ requires s != nil\n"
	for src, bad := range map[string]bool{
		"func F(s S) { b := &T{}; s.Take(b); b.n = 5 }":                                 true,
		"func F(s S) { b := &T{}; s.Any(b); b.n = 5 }":                                  true,
		"func F(s S) { b := &T{}; s.Any(b) }":                                           false,
		"func F(s S) { b := &T{}; b.n = 0; s.Take(b) }":                                 false,
		"func F(s S) { b := &T{}; s.Any(*b); b.n = 5 }":                                 false,
		"func F(s S) { b := &T{}; for i := 0; i < 2; i++ { b.n = i; s.Any(b) } }":       true,
		"func F(s S) { b := &T{}; defer func() { b.n = 5 }(); s.Any(b) }":               true,
		"func F(s S) { b := &T{}; c := b; s.Any(b); c.n = 5 }":                          true,
		"func F(s S, t *T) { s.Any(t) }":                                                false,
		"func F(s S, t *T) { s.Any(t) }\n\nfunc G(s S) { t := &T{}; F(s, t); t.n = 5 }": true,
		"func f(s S, t *T) { s.Any(t) }\n\nfunc G(s S) { t := &T{}; f(s, t); t.n = 5 }": true,
		"func F(s S) { b := &T{}; var v any = b; b.n = 5; s.Any(v) }":                   true,
		"func F(s S) { b := &T{}; var v any = b; v.(*T).n = 5 }":                        true,
		"type E struct{ t *T }\n\nfunc F(s S) { b := &T{}; s.Any(E{b}); b.n = 5 }":      true,
		"func F(s S, xs []int) { s.Any(len(xs)) }":                                      false,
	} {
		_, errs := translateSrc(t, "package p\n\n"+head+src+"\n")
		if got := strings.Contains(strings.Join(errs, "\n"), "hands on a"); got != bad {
			t.Errorf("refused %v, want %v: %v\n%s", got, bad, errs, src)
		}
	}
}

// TestTypeRuleAddress: the address of what a rule reads stays in the package.
func TestTypeRuleAddress(t *testing.T) {
	const head = "type N int\n\nfunc (n *N) Self() *N { return n }\n\nfunc (n *N) Up() { *n++ }\n\nfunc (n N) Val() int { return int(n) }\n\n" +
		"// @ invariant T(t): t.n == 0 && t.a[0] == 0\ntype T struct{ n N; a [2]int; o int }\n\n// @ requires t != nil\nfunc Look(t *T) int { return int(t.n) }\n\n// @ requires t != nil\n"
	for src, bad := range map[string]bool{
		"func (t *T) P() *N { return &t.n }":       true,
		"func (t *T) P() *N { return t.n.Self() }": true,
		"func (t *T) P() []int { return t.a[:] }":  true,
		"func (t *T) P() *int { return &t.a[0] }":  true,
		"func (t *T) P() func() { return t.n.Up }": true,
		"func (t *T) P() int { return t.n.Val() }": false,
		"func (t *T) P() *int { return &t.o }":     false,
	} {
		_, errs := translateSrc(t, "package p\n\n"+head+src+"\n")
		if got := strings.Contains(strings.Join(errs, "\n"), "takes the address of what it reads"); got != bad {
			t.Errorf("refused %v, want %v: %v\n%s", got, bad, errs, src)
		}
	}
}

// TestTypeRulePanics: a panic halfway through a change is an assumption the run
// prints, and `// @ nopanic` is what removes it.
func TestTypeRulePanics(t *testing.T) {
	const head = "package p\n\n// @ invariant T(t): t.n == 0\ntype T struct{ n int; q *Q; m map[int]int }\n\ntype Q struct{ n int }\n\nfunc g() int { return 1 }\n\n// @ requires t != nil\n"
	for src, want := range map[string]bool{
		"func (t *T) F(ok bool) { t.n = 5; if !ok { panic(\"x\") }; t.n = 0 }":                     true,
		"func (t *T) F() { t.n = 0 }":                                                              false,
		"func (t *T) F() int { return t.n }":                                                       false,
		"// @ nopanic\nfunc (t *T) F() { t.n = 5; t.n = 0 }":                                       false,
		"func (t *T) F(k int) int { if k < 0 { panic(\"x\") }; t.n = 0; return t.n + len(t.m)/2 }": false,
		"func (t *T) F(k int) { if g() > k { return }; t.n = k; t.n = 0 }":                         false,
		"func (t *T) F(k int) { t.n = 5; t.n = g() }":                                              true,
		"func (t *T) F(k int) { t.n = 5; t.n = 0 / k }":                                            true,
		"func (t *T) F(k int) { t.n = 5; t.n /= k }":                                               true,
		"func (t *T) F(k int) { t.n = 5; t.m[k] = 1; t.n = 0 }":                                    true,
		"func (t *T) F(k int) { t.n = 5; t.q.n = 0; t.n = 0 }":                                     true,
		"func (t *T) F(xs []int) { t.n = xs[0]; t.n = 0 }":                                         false,
		"func (t *T) F(xs []int) { t.n = 5; t.n = xs[0] }":                                         true,
		"func (t *T) F(xs []int) { c := t; c.n = 5; c.n = xs[0] }":                                 true,
		"func (t *T) F() { defer g(); t.n = 0 }":                                                   true,
	} {
		_, tr := translateSrcWithTranslator(t, head+src+"\n")
		if got := strings.Contains(strings.Join(tr.premises, "\n"), "panics: "); got != want {
			t.Errorf("assumed %v, want %v: %v\n%s", got, want, tr.premises, src)
		}
	}
}

// TestDroppedClauses: a contract line nothing reads is refused, however it is
// written.
func TestDroppedClauses(t *testing.T) {
	const sw = "func F(n int) int {\n\tswitch n {\n\tcase 7:\n\t\tLINE\n\t\tfallthrough\n\tcase 8:\n\t}\n\treturn n\n}"
	for src, want := range map[string]string{
		strings.Replace(sw, "LINE", "// @ assert n == 5", 1):                          "attached to nothing",
		"// @ pure\nfunc P(n int) int {\n\t// @ assert n == 5\n\treturn n\n}":         "inside a pure function",
		"// @ pure\nfunc P(n int) int {\n\treturn n\n\t// @ assert n == 5\n}":         "inside a pure function",
		"func F() {\n\t// @ nopanic\n\tprintln(1)\n}":                                 "attached to nothing",
		"// @ ensures(result == 5)\nfunc F() int { return 7 }":                        "write a space after `ensures`",
		"// @ rule: n == old(n)\nvar n int":                                           "write a space after `rule`",
		"// @ invariant(n == 0)\nvar n int":                                           "write a space after `invariant`",
		"// @ rule\tn == old(n)\n\nvar n int":                                         "attached to nothing",
		"// @ noreentry\n\nvar n int":                                                 "attached to nothing",
		"// @ ensures result > 0 // @ ensures result == 5\nfunc F() int { return 7 }": "on the same line is read as a note",
		"// @ ensures result > 0 // the usual @ sign\nfunc F() int { return 7 }":      "",
		"func F(x int) int {\n\t// @ assume(x == 1)\n\treturn x\n}":                   "write a space after `assume`",
		"// @ ensures result == 5\nfunc F(result int) (_ int) { return 7 }":           "result is the unnamed result here and also a parameter",
	} {
		refusedWith(t, want, src, nil)
	}
}

// TestRuneWithInt: the VM gives 'a' + 1 the type int, so a value that takes
// the constant's own type is refused, and one whose place gives a type is not.
func TestRuneWithInt(t *testing.T) {
	const head = "package p\n\nconst (\n\tN = 1\n\tA = 'a'\n\tM = A + N\n\tR rune = 'a' + 1\n)\n\nfunc Any(v any) {}\n\nfunc Rune(v rune) {}\n\n"
	for src, bad := range map[string]bool{
		"func F() int { x := 'a' + 1; return int(x) }":                    true,
		"func F() int { x := -(A + N); return int(x) }":                   true,
		"func F() int { x := M; return int(x) }":                          true,
		"func F() int { x := 'a' + 1<<2; return int(x) }":                 true,
		"func F() any { return 'a' + 1 }":                                 true,
		"func F() any { return M }":                                       true,
		"func F() { Any('a' * 2) }":                                       true,
		"var g = 'a' + 1\n\nfunc F() int { return 1 }":                    true,
		"func F() int { x := 'a' + 'b'; return int(x) }":                  false,
		"func F() int { x := 'a' << 1; return int(x) }":                   false,
		"func F() int { x := R; return int(x) }":                          false,
		"func F() rune { return 'a' + 1 }":                                false,
		"func F() rune { return M }":                                      false,
		"func F() rune { var x rune = 'a' + 1; return x }":                false,
		"func F(r rune) bool { return r == 'a'+1 || r > M || r-'a' < 3 }": false,
		"func F() { Rune('a' + 1); Any(int('a' + 1)) }":                   false,
		"func F() any { return rune('a') + 1 }":                           false,
		"var g ['a' + 1]int\n\nfunc F() int { return g[0] }":              false,
		"var g = ['a' + 1]any{'a' + 1}\n\nfunc F() int { return 1 }":      true,
	} {
		_, tr := translateSrcWithTranslator(t, head+src+"\n")
		if got := strings.Contains(strings.Join(tr.errs, "\n"), "an untyped rune with an untyped int"); got != bad {
			t.Errorf("refused %v, want %v: %v\n%s", got, bad, tr.errs, src)
		}
	}
}

// TestStartKeepsBodies: working out a variable's first value with the function
// it calls leaves that function's own body as it was.
func TestStartKeepsBodies(t *testing.T) {
	vpr, _ := translateSrc(t, "package p\n\ntype T struct{ X int }\n\n// @ invariant a.X >= 0 && b.X >= 0\nvar a = Mk(3)\n\nvar b = Mk(5)\n\nfunc Mk(n int) T { return T{X: n + 1} }\n")
	for _, want := range []string{"(n + 1)", "(3 + 1)", "(5 + 1)"} {
		if !strings.Contains(vpr, want) {
			t.Errorf("no %s in\n%s", want, vpr)
		}
	}
}
