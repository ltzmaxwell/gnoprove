package main

import (
	"strings"
	"testing"
)

// refusedOrNot translates each source and compares what is refused with want.
func refusedOrNot(t *testing.T, top, want string, srcs map[string]bool) {
	t.Helper()
	for src, bad := range srcs {
		_, errs := translateSrc(t, top+src+"\n")
		all := strings.Join(errs, "\n")
		if got := strings.Contains(all, want); got != bad || !bad && all != "" {
			t.Errorf("refused %v, want %v: %s\n%s", got, bad, all, src)
		}
	}
}

// TestCopySharesInnerStruct: a struct that holds another as an object is not
// copied anywhere, whatever the copy is written as.
func TestCopySharesInnerStruct(t *testing.T) {
	const top = "package p\n\ntype T struct{ x int }\n\ntype E struct{ t T }\n\ntype P struct{ x int }\n\nfunc set(p *T) { p.x = 5 }\n\nfunc use(e E) {}\n\nvar pkg = E{t: T{x: 3}}\n\n"
	const mk = "\te := E{t: T{x: 3}}\n\tq := &e.t\n\tq.x = 5\n"
	refusedOrNot(t, top, "cannot be used by value", map[string]bool{
		"func F() {\n" + mk + "\tf := e\n\t_ = f\n}":        true,
		"func F() {\n" + mk + "\txs := []E{e}\n\t_ = xs\n}": true,
		"func F() {\n" + mk + "\tvar i any = e\n\t_ = i\n}": true,
		"func F() {\n" + mk + "\tuse(e)\n}":                 true,
		"func F() E {\n" + mk + "\treturn e\n}":             true,
		"func F() {\n\tset(&pkg.t)\n\te := pkg\n\t_ = e\n}": true,
		"func F(a P) {\n\ta.x = 5\n\tb := a\n\t_ = b\n}":    false,
	})
}

// TestLabelIsTheRule: old[L] goes back to the rule that sets L, not to a line
// that only looks like it.
func TestLabelIsTheRule(t *testing.T) {
	const top = "package p\n\ntype Box struct{ x int }\n\n// @ pure\nfunc pick(p *Box, k int) int { return k }\n\n"
	refusedOrNot(t, top, "old goes back in memory only", map[string]bool{
		"func F(p *Box, k int) {\n\t// @ label L\n\tk = 7\n\t/*\n\t// @ label L\n\t*/\n\t// @ assert pick(p, k) == old[L](pick(p, k))\n}":            true,
		"func F(p *Box, k int) {\n\t// @ label L\n\tk = 7\n\t_ = `\n\t// @ label L\n\t`\n\t// @ assert pick(p, k) == old[L](pick(p, k))\n}":          true,
		"func F(p *Box, k int) {\n\tk = 7\n\t// @ label L\n\t// @ assert pick(p, k) == old[L](pick(p, k))\n}":                                        false,
		"func F(p *Box, k int) {\n\t// @ label L\n\tk = 7\n\t// @ label M\n\t// @ assert pick(p, k) == old[M](pick(p, k))\n}":                        false,
		"func F(p *Box, k int) {\n\t// @ label L\n\tk = 7\n\t// @ assert old[L]((exists i int :: {pick(p, i)} pick(p, i) == k))\n}":                  true,
		"func F(p *Box, k int) {\n\tk = 7\n\t// @ assert old((forall i int :: {pick(p, i)} i == k ==> pick(p, i) == 7))\n}":                          true,
		"func F(p *Box, k int) {\n\t// @ assert old((forall i int :: {pick(p, i)} i == k ==> pick(p, i) == k))\n}":                                   false,
		"func F(p *Box, k int) {\n\tk = 7\n\t// @ assert old((forall k int :: {pick(p, k)} pick(p, k) == k))\n}":                                     false,
		"func F(p *Box, k int) {\n\t// @ label L\n\tk = 7\n\t// @ assert old[L]((forall i int :: {pick(p, i)} (exists j int :: j == k) || true))\n}": true,
	})
}

// TestHiddenNamesAreFree: a name the translation makes up is not one that the
// author's code or rules use.
func TestHiddenNamesAreFree(t *testing.T) {
	for src, want := range map[string]string{
		"func set(p *int) {}\n\nfunc G(k int) {\n\txs := []int{0, 1}\n\tk_obj := 10\n\tset(&k_obj)\n\t// @ assert for each x in xs: x == k_obj\n}":                                                                                     "[k_objb]",
		"var xs [3]int\n\nvar k_obj = 0\n\n// @ invariant k_obj == 0\n// @ invariant forall k int :: {xs[k]} 0 <= k && k < 3 ==> xs[k] <= k_obj\n\nfunc init() {}\n\nfunc Set(k int) { xs[2] = 1 }\n\nfunc Get() int { return xs[2] }": "forall k_objb: Int",
	} {
		out, errs := translateSrc(t, "package p\n\n"+src+"\n")
		if len(errs) > 0 || !strings.Contains(out, want) {
			t.Errorf("no %q: %v\n%s", want, errs, src)
		}
	}
}

// TestAssumedForallKeepsItsRange: an int rule that is taken for true speaks of
// the ints only; one that is owed may say more.
func TestAssumedForallKeepsItsRange(t *testing.T) {
	const top = "package p\n\n// @ pure\nfunc idt(i int) int { return i }\n\n"
	for src, guarded := range map[string]bool{
		"// @ requires forall i int :: {idt(i)} idt(i) <= MaxInt64 || x == 5\nfunc B(x int) {}":           true,
		"func B(x int) {\n\t// @ assume forall i int :: {idt(i)} idt(i) <= MaxInt64\n}":                   true,
		"func B(x int) {\n\t// @ assert forall i int :: {idt(i)} idt(i) == i\n}":                          false,
		"// @ requires forall i int :: {xs[i]} 0 <= i && i < len(xs) ==> xs[i] == 5\nfunc B(xs []int) {}": false,
	} {
		out, errs := translateSrc(t, top+src+"\n")
		if got := strings.Contains(out, "inI64(i) ==> ("); got != guarded || len(errs) > 0 {
			t.Errorf("guarded %v, want %v: %v\n%s", got, guarded, errs, src)
		}
	}
}

// TestContractNameInALiteral: a rule in a function literal may not use the
// name the literal's contract has for a parameter the literal calls otherwise.
func TestContractNameInALiteral(t *testing.T) {
	const top = "package p\n\n/*@\ncontract Same(a int) int\n  ensures result == a\n@*/\n\n// @ requires f is Same\nfunc use(f func(int) int) {}\n\n"
	refusedOrNot(t, top, "a is unsupported here: this function literal's contract", map[string]bool{
		"func G() {\n\ta := 100\n\tuse(func(x int) int {\n\t\t// @ assert a == x\n\t\treturn x\n\t})\n\t_ = a\n}": true,
		"func G() {\n\tuse(func(x int) int {\n\t\t// @ assert x == x\n\t\treturn x\n\t})\n}":                      false,
		"func G() {\n\tuse(func(a int) int {\n\t\t// @ assert a == a\n\t\treturn a\n\t})\n}":                      false,
	})
}

// TestNopanicTestForAnInterface: a pointer to an interface in an any stops the
// VM when the any is tested for an interface with methods.
func TestNopanicTestForAnInterface(t *testing.T) {
	const top = "package p\n\ntype I interface{ M() }\n\ntype T struct{ x int }\n\nfunc (t T) String() string { return \"t\" }\n\ntype P *T\n\ntype N *int\n\n// @ nopanic\n"
	refusedOrNot(t, top, "unsupported", map[string]bool{
		"func F(a any) { _, _ = a.(I) }":                                            true,
		"func F(a any) {\n\tswitch a.(type) {\n\tcase int:\n\tcase I:\n\t}\n}":      true,
		"func F(a any) { _, _ = a.(int) }":                                          false,
		"func F(a any) {\n\tswitch a.(type) {\n\tcase int:\n\tcase string:\n\t}\n}": false,
		"func F(p P) { println(p) }":                                                true,
		"func F(e *error) { println(e) }":                                           true,
		"func F(n int) { println(n) }":                                              false,
	})
}

// TestFallthroughAfterARedeclaredName: the VM lets the next clause see a name
// of the switch header that a clause declared again.
func TestFallthroughAfterARedeclaredName(t *testing.T) {
	const top = "package p\n\n"
	refusedOrNot(t, top, "fallthrough is unsupported here", map[string]bool{
		"func F() (r int) {\n\tswitch a := 1; a {\n\tcase 1:\n\t\ta := 5\n\t\tr = a\n\t\tfallthrough\n\tcase 2:\n\t\tr += a\n\t}\n\treturn r\n}":                             true,
		"func F() (r int) {\n\tswitch a := 1; a {\n\tcase 1:\n\t\tvar a = 5\n\t\tr = a\n\t\tfallthrough\n\tcase 2:\n\t\tr += a\n\t}\n\treturn r\n}":                          true,
		"func F() (r int) {\n\tswitch a := 1; a {\n\tcase 1:\n\t\tb := 5\n\t\tr = b\n\t\tfallthrough\n\tcase 2:\n\t\tr += a\n\t}\n\treturn r\n}":                             false,
		"func F() (r int) {\n\tswitch a := 1; a {\n\tcase 1:\n\t\tif r == 0 {\n\t\t\ta := 5\n\t\t\tr = a\n\t\t}\n\t\tfallthrough\n\tcase 2:\n\t\tr += a\n\t}\n\treturn r\n}": false,
		"func F() (r int) {\n\tswitch a := 1; a {\n\tcase 1:\n\t\ta := 5\n\t\tr = a\n\tcase 2:\n\t\tr += a\n\t}\n\treturn r\n}":                                              false,
	})
}
