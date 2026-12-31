package main

import (
	"strings"
	"testing"
)

// TestOldOfAVariableRefused: old goes back in memory only, so old(r) of a
// result or of a variable the body sets is its value now.
func TestOldOfAVariableRefused(t *testing.T) {
	const want = "old goes back in memory only"
	for src, bad := range map[string]bool{
		"// @ ensures unchanged(r)\nfunc F(n int) (r int) { return n }":                                         true,
		"// @ ensures r == old(r)\nfunc F(n int) (r int) { return n }":                                          true,
		"// @ ensures old(r + n) == n\nfunc F(n int) (r int) { return n }":                                      true,
		"// @ ensures old(r.X) == 1\nfunc F(n int) (r T) { return T{n} }":                                       true,
		"func F(n int) int {\n\tn = 7\n\t// @ assert unchanged(n)\n\treturn n\n}":                               true,
		"func F(n int) int {\n\tn = 7\n\t// @ assert unchanged(ID(n))\n\treturn n\n}":                           true,
		"func F(n int) int {\n\tn = 7\n\t// @ assert unchanged(T{n})\n\treturn n\n}":                            true,
		"func F(n int) int {\n\tk := n\n\tk++\n\t// @ assert k == old(k)\n\treturn k\n}":                        true,
		"// @ ensures n == old(n)\nfunc F(n int) int { return n }":                                              false,
		"// @ requires owns(p.X)\n// @ ensures owns(p.X) && p.X == old(p.X)\nfunc F(p *T) {}":                   false,
		"// @ ensures owns(r.X) && r != nil\nfunc F() (r *T) { return &T{} }":                                   false,
		"// @ requires owns(p.X)\n// @ ensures owns(p.X) && r == old(p.X)\nfunc F(p *T) (r int) { return p.X }": false,
	} {
		_, errs := translateSrc(t, "package p\n\ntype T struct{ X int }\n\ntype ID int\n\n"+src+"\n")
		if got := strings.Contains(strings.Join(errs, "\n"), want); got != bad {
			t.Errorf("refused %v, want %v: %v\n%s", got, bad, errs, src)
		}
	}
}

// TestOldOfASetVariable: every way to set the variable a rule reads under old,
// and every way for that set to reach the rule.
func TestOldOfASetVariable(t *testing.T) {
	const want = "old goes back in memory only"
	const top = "package p\n\ntype V struct{ k int }\n\n// @ pure\nfunc id(p *V, k int) int { return k }\n\n"
	sets := map[string]string{ // the parameter, the set, what old reads
		"k int|k = 7": "k", "k int|(k) = 7": "k", "k int|((k)) = 7": "k", "k int|k++": "k", "k int|(k)++": "k",
		"k int|k += 7": "k", "k int|_, k = 1, 7": "k",
		"v V|v.k = 7": "v.k", "v V|(v).k++": "v.k", "v V|(v.k) = 7": "v.k", "v V|v = V{7}": "v.k",
		"v [2]int|v[0] = 7": "v[0]", "v [2]int|(v[0])++": "v[0]", "v [2]V|v[1].k = 7": "v[1].k",
	}
	flows := map[string]bool{ // SET and RULE placed, and whether the set reaches the rule
		"SET\n\tRULE":                                  true,
		"RULE\n\tSET":                                  false,
		"if c {\n\tSET\n\t}\n\tRULE":                   true,
		"if c {\n\tSET\n\treturn\n\t}\n\tRULE":         false,
		"for i := 0; i < 2; i++ {\n\tRULE\n\tSET\n\t}": true,
		"for {\n\tSET\n\tif c {\n\tbreak\n\t}\n\treturn\n\t}\n\tRULE":                       true,
		"for i := 0; i < 2; i++ {\n\tif c {\n\tSET\n\tcontinue\n\t}\n\treturn\n\t}\n\tRULE": true,
		"for i := 0; i < 2; i++ {\n\tif c {\n\tSET\n\treturn\n\t}\n\t}\n\tRULE":             false,
		"switch {\n\tcase c:\n\tSET\n\tbreak\n\tdefault:\n\treturn\n\t}\n\tRULE":            true,
		"{\n\tSET\n\t}\n\tRULE": true,
	}
	for set, reads := range sets {
		param, set, _ := strings.Cut(set, "|")
		for flow, bad := range flows {
			rule := "// @ assert id(p, " + reads + ") == old(id(p, " + reads + "))\n\t_ = c"
			src := "func F(p *V, " + param + ", c bool) {\n\t" + strings.NewReplacer("SET", set, "RULE", rule).Replace(flow) + "\n}"
			_, errs := translateSrc(t, top+src+"\n")
			if got := strings.Contains(strings.Join(errs, "\n"), want); got != bad {
				t.Errorf("refused %v, want %v: %v\n%s", got, bad, errs, src)
			}
		}
	}
	const rule = "// @ assert id(p, k) == old(id(p, k))\n\t\t_ = k\n\t"
	for _, body := range []string{ // a literal runs later than it stands
		"defer func() {\n\t\t" + rule + "}()\n\tk = 7", "f := func() {\n\t\t" + rule + "}\n\tk = 7\n\tf()", "f := func() {\n\t\t" + rule + "}\n\tk++\n\tf()",
	} {
		if _, errs := translateSrc(t, top+"func F(p *V, k int) {\n\t"+body+"\n}\n"); !strings.Contains(strings.Join(errs, "\n"), want) {
			t.Errorf("not refused: %v\n%s", errs, body)
		}
	}
}

// TestResultNameTakenRefused: res0 and result name the unnamed result, unless
// the program calls something else so.
func TestResultNameTakenRefused(t *testing.T) {
	for src, bad := range map[string]bool{
		"// @ ensures result == res0\nfunc F(res0 int) int { return 5 }":           true,
		"var res0 = 7\n\n// @ ensures result == res0\nfunc F() int { return 5 }":   true,
		"var result = 7\n\n// @ ensures result == 5\nfunc F() int { return 5 }":    true,
		"// @ ensures result == 5\nfunc F(result int) int { return 5 }":            true,
		"// @ ensures r == result\nfunc F(result int) (r int) { return result }":   false,
		"// @ ensures result == n\nfunc F(n int) int { return n }":                 false,
		"// @ requires result > 0\nfunc F(result int) int { return 5 }":            false,
		"// @ ensures res0 == n\nfunc F(n int) int { return n }":                   false,
		"var res0 = 7\n\n// @ ensures result == n\nfunc F(n int) int { return n }": false,
	} {
		_, errs := translateSrc(t, "package p\n\n"+src+"\n")
		if got := strings.Contains(strings.Join(errs, "\n"), "which one it means is not known"); got != bad {
			t.Errorf("refused %v, want %v: %v\n%s", got, bad, errs, src)
		}
	}
}

// TestBoundVariableKeepsItsType: `exists k uint8` is met only by a uint8.
func TestBoundVariableKeepsItsType(t *testing.T) {
	for clause, want := range map[string]string{
		"exists k uint8 :: {is(k, n)} is(k, n)":            "inU8(k) && (is(k, n))",
		"exists k int :: {is(k, n)} is(k, n)":              "inI64(k) && (is(k, n))",
		"forall k uint8 :: {is(k, n)} is(k, n) || k < 256": "inU8(k) ==> (",
	} {
		vpr, errs := translateSrc(t, "package p\n\n/*@\npure func is(a int, b int) bool { a == b }\n@*/\n\n// @ ensures "+clause+"\nfunc F(n int) int { return n }\n")
		if len(errs) > 0 || !strings.Contains(vpr, "{is(k, n)} "+want) {
			t.Errorf("%s: no %s: %v", clause, want, errs)
		}
	}
}

// TestNegatedQuantifierNamesItsRange: `!forall n int` is met by an int only;
// under no negation the range would only make the clause weaker.
func TestNegatedQuantifierNamesItsRange(t *testing.T) {
	const head = "package p\n\ntype P struct{ b uint8 }\n\n/*@\npure func ok(n int) bool { n < 9 }\npure func is(p P, n int) bool { p.b == n }\n@*/\n\n"
	for clause, want := range map[string]string{
		"!(forall n int :: {ok(n)} ok(n))":           "{ok(n)} inI64(n) ==> (ok(n))",
		"(forall n int :: {ok(n)} ok(n)) ==> k == 0": "{ok(n)} inI64(n) ==> (ok(n))",
		"k == 0 ==> (forall n int :: {ok(n)} ok(n))": "{ok(n)} ok(n)",
		"exists p P :: {is(p, k)} is(p, k)":          "{is(p, k)} inU8(p.P_v_b) && (is(p, k))",
	} {
		vpr, errs := translateSrc(t, head+"// @ ensures "+clause+"\nfunc F(k int) {}\n")
		if len(errs) > 0 || !strings.Contains(vpr, want) {
			t.Errorf("%s: no %s: %v", clause, want, errs)
		}
	}
}

// TestClauseReadAsWritten: notes, quotes and || keep the clause's meaning.
func TestClauseReadAsWritten(t *testing.T) {
	const head = "package p\n\nvar a, b bool\n\n"
	for src, want := range map[string]string{
		"// @ ensures result > 0 // positive\n// @ && result < 10\nfunc F() int { return 5 }": "ensures res0 > 0 && res0 < 10",
		"// @ ensures unchanged(a || b)\nfunc F() { a = true }":                               "ensures (globals().glob_a || glob_b()) == old(",
		"// @ ensures result == \"a ==> b\"\nfunc F() string { return \"\" }":                 "ensures res0 == Seq(97, 32, 61, 61, 62, 32, 98)",
	} {
		vpr, errs := translateSrc(t, head+src+"\n")
		if len(errs) > 0 || !strings.Contains(vpr, want) {
			t.Errorf("no %s: %v\n%s", want, errs, src)
		}
	}
}

// TestDroppedClauseRefused: a promise nothing would check stops the run.
func TestDroppedClauseRefused(t *testing.T) {
	const slots = "/*@\ncontract Pos(x int) int\n  ensures result > 0\ncontract Neg(x int) int\n  ensures result < 0\n@*/\n\n"
	for src, want := range map[string]string{
		"func F(n int) int {\n\t// @ after assert n == 5\n\tn = 7\n\treturn n\n}":                                          "above a statement that is not a return is unsupported",
		"func F(n int) int {\n\t// @ assert n == 5\nL:\n\tn++\n\tif n < 5 {\n\t\tgoto L\n\t}\n\treturn n\n}":               "is attached to nothing",
		"// @ ensures result == 5\nvar f = func() int { return 7 }":                                                        "is attached to nothing",
		"var f = func() int {\n\tn := 7\n\t// @ assert n == 5\n\treturn n\n}":                                              "is attached to nothing",
		"/*@\n// @ ensures result == 5\n@*/\nfunc F() int { return 7 }":                                                    "inside a ghost block",
		slots + "// @ slot Pos\n// @ slot Neg\nvar h func(int) int":                                                        "a second contract",
		"// @ requires ownsAll(s)\n// @ ensures ownsAll(s) && unchanged(s)\nfunc F(s []int) {}":                            "which slice or map this is",
		"// @ pure\nfunc old(n int) int { return n + 1 }\n\n// @ ensures result == old(n)\nfunc F(n int) int { return n }": "this package declares old",
	} {
		_, errs := translateSrc(t, "package p\n\n"+src+"\n")
		if !strings.Contains(strings.Join(errs, "\n"), want) {
			t.Errorf("no %q: %v\n%s", want, errs, src)
		}
	}
}

// TestLookalikeContractRefused: a comment the reader takes for a contract line
// is one, or stops the run.
func TestLookalikeContractRefused(t *testing.T) {
	for line, bad := range map[string]bool{
		"//\u00a0@ ensures result == 5":        true,
		"/// @ ensures result == 5":            true,
		"// \uff20 ensures result == 5":        true,
		"//\u200b @ ensures result == 5":       true,
		"// @\u00a0ensures result == n":        false, // named as an odd blank instead
		"//\u3000@ requires n == 5":            true,
		"// @ ensures result == n":             false,
		"// mail bob@ensures.example for help": false,
		"/// @author bob":                      false,
	} {
		_, errs := translateSrc(t, "package p\n\n"+line+"\nfunc F(n int) int { return n }\n")
		if got := strings.Contains(strings.Join(errs, "\n"), "reads as the contract line"); got != bad {
			t.Errorf("%q: refused %v, want %v: %v", line, got, bad, errs)
		}
	}
}

// TestOddBlankRefused: a blank that is no plain space, in a contract or beside
// one, stops the run; in a string of the program it does not.
func TestOddBlankRefused(t *testing.T) {
	for _, sign := range []string{"\u00a0", "\u2003", "\u3000", "\u200b", "\u00ad", "\v", "\f"} {
		for where, src := range map[string]string{
			"before the word": "// @" + sign + "ensures result == n\nfunc F(n int) int { return n }\n",
			"after the word":  "// @ ensures" + sign + "result == n\nfunc F(n int) int { return n }\n",
			"in a label":      "func F(n int) int {\n\t// @ label" + sign + "L\n\treturn n\n}\n",
			"in a block":      "/*@\ncontract Pos() int\n  ensures" + sign + "result > 0\n@*/\n\nfunc F(n int) int { return n }\n",
		} {
			if _, errs := translateSrc(t, "package p\n\n"+src); !strings.Contains(strings.Join(errs, "\n"), "write a plain space") {
				t.Errorf("%q %s: not refused: %v", sign, where, errs)
			}
		}
		if _, errs := translateSrc(t, "package p\n\n// a note"+sign+"\nfunc F() string { return \"a"+strings.Trim(sign, "\v\f")+"b\" }\n"); len(errs) > 0 {
			t.Errorf("%q in a string: %v", sign, errs)
		}
	}
}

// TestCrowdedLineRefused: a rule is about a line, so two statements under one
// rule, or two loops on one line, are refused.
func TestCrowdedLineRefused(t *testing.T) {
	for src, bad := range map[string]bool{
		"\t// @ invariant i >= 0\n\tn = 7; for i := 0; i < n; i++ {\n\t}":       true,
		"\t// @ assert n > 0\n\tn = 7; n = 8":                                   true,
		"\t// @ label L\n\tn = 7; n = 8":                                        true,
		"\t// @ decreases n - i\n\tfor i := 0; i < n; i++ { for n > 0 {\n\t} }": true,
		"\tfor i := 0; i < n; i++ { for n > 0 {\n\t} }":                         true,
		"\tn = 7; n = 8": false,
		"\t// @ invariant i >= 0\n\tfor i := 0; i < n; i++ {\n\t\tn = 7; n = 8\n\t}": false,
		"\t// @ assert n == n\n\tif n > 0 { n = 7 }":                                 true,
		"\t// @ assert n == n\n\tf := func() { for { n = 7 } }\n\tf()":               true,
		"\t// @ assert n == n\n\tf := func() { if n > 0 { n = 7 }; n = 8 }\n\tf()":   false,
	} {
		_, errs := translateSrc(t, "package p\n\nfunc F(n int) int {\n"+src+"\n\treturn n\n}\n")
		if got := strings.Contains(strings.Join(errs, "\n"), "two statements begin on this line"); got != bad {
			t.Errorf("refused %v, want %v: %v\n%s", got, bad, errs, src)
		}
	}
	if got := crowded("package p\n\n// @ requires n > 0\n// @ ensures result == n\nfunc F(n int) int { return n }\n"); len(got) > 0 {
		t.Errorf("a one-line function: %v", got)
	}
}

// TestBlanksInARulesString: the text of a string in a rule stays as written.
func TestBlanksInARulesString(t *testing.T) {
	for _, clause := range []string{`ensures result == (s == "a  b")`, `nopanic if s != "a  b"`, `requires s != "a  b"`} {
		vpr, errs := translateSrc(t, "package p\n\n// @ "+clause+"\nfunc F(s string) bool { return s == \"a  b\" }\n")
		if len(errs) > 0 || strings.Contains(vpr, "Seq(97, 32, 98)") || strings.Count(vpr, "Seq(97, 32, 32, 98)") < 2 {
			t.Errorf("%s: %v, two blanks %d times", clause, errs, strings.Count(vpr, "Seq(97, 32, 32, 98)"))
		}
	}
}

// TestCallbackPromiseAboutTheReceiver: no call checks what a receiver is.
func TestCallbackPromiseAboutTheReceiver(t *testing.T) {
	const top = "package p\n\n/*@\ncontract Pos() int\n  ensures result > 0\n@*/\n\ntype Q func() int\n\n"
	if _, errs := translateSrc(t, top+"// @ requires q is Pos\n// @ ensures result > 0\nfunc (q Q) get() int { return q() }\n"); !strings.Contains(strings.Join(errs, "\n"), "q is the receiver") {
		t.Errorf("not refused: %v", errs)
	}
	if _, errs := translateSrc(t, top+"// @ requires q is Pos\n// @ ensures result > 0\nfunc get(q func() int) int { return q() }\n"); len(errs) > 0 {
		t.Errorf("a parameter: %v", errs)
	}
	// the f of the literal is another f than the one the promise is about
	vpr, _ := translateSrc(t, top+"// @ requires f is Pos\n// @ ensures result > 0\nfunc use(f func() int) int {\n\tg := func(f func() int) int { return f() }\n\treturn g(neg)\n}\n\nfunc neg() int { return -1 }\n")
	if lit := methodText(vpr, "lit1"); lit == "" || strings.Contains(lit, "Pos_call") {
		t.Errorf("the literal's own f is called as a Pos:\n%s", lit)
	}
}
