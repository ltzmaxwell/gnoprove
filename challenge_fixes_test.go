package main

import (
	"strings"
	"testing"
)

// TestStructPointerCompared: `*p == old(*p)` on a struct pointer compares the
// fields, not p with itself, and a struct it cannot compare is refused.
func TestStructPointerCompared(t *testing.T) {
	const acct = "package p\n\ntype Acct struct {\n\tBal int\n\tName string\n}\n\n"
	const body = "func Star(p *Acct) {\n\tp.Bal = p.Bal + 1\n}\n"
	for _, clause := range []string{"unchanged(*p)", "*p == old(*p)", "(*p) == old(*p)"} {
		got, refused := translateSrc(t, acct+"// @ requires p != nil && owns(*p)\n// @ ensures owns(*p) && "+clause+"\n"+body)
		if len(refused) > 0 {
			t.Fatalf("%s refused: %v", clause, refused)
		}
		if strings.Contains(got, "p == old(p)") || !strings.Contains(got, "old(Acct_v_mk(p.Acct_Bal, p.Acct_Name))") {
			t.Errorf("%s does not compare the fields:\n%s", clause, got)
		}
		if !strings.Contains(got, "requires p != null && acc(p.Acct_Bal)") {
			t.Errorf("owns(*p) no longer names p's fields:\n%s", got)
		}
	}
	got, refused := translateSrc(t, acct+"// @ requires p != nil && owns(p.Bal)\n// @ ensures owns(p.Bal) && (*p).Bal == old(p.Bal) + 1\n"+body)
	if len(refused) > 0 || !strings.Contains(got, "p.Acct_Bal == old(p.Acct_Bal) + 1") {
		t.Errorf("(*p).Bal is not p.Bal: %v\n%s", refused, got)
	}
	_, refused = translateSrc(t, "package p\n\ntype L struct{ xs []int }\n\n// @ requires p != nil && owns(p.xs)\n// @ ensures owns(p.xs) && unchanged(*p)\nfunc F(p *L) {}\n")
	if !strings.Contains(strings.Join(refused, "\n"), "a slice or map in it is compared by which one it is") {
		t.Errorf("a struct holding a slice was compared as a value: %v", refused)
	}
}

// TestContractAcrossComment: a doc comment or directive between a contract and
// its function does not drop the contract.
func TestContractAcrossComment(t *testing.T) {
	for _, between := range []string{
		"//\n// AddFee returns the amount plus the fee.\n",
		"//go:noinline\n",
		"// one\n//\n// two\n",
		"// one\n// @ requires b >= 0\n",
	} {
		got, refused := translateSrc(t, "package p\n\n// @ requires a >= 0\n// @ ensures result == a + b\n"+between+"func AddFee(a, b int) int { return 666 }\n")
		if len(refused) > 0 || !strings.Contains(got, "ensures res0 == a + b") || !strings.Contains(got, "requires a >= 0") {
			t.Errorf("contract lost across %q: %v", between, refused)
		}
	}
	got, refused := translateSrc(t, "package p\n\nfunc F(n int) int {\n\tx := n\n\t// @ assert x == n\n\t// a note\n\tx++\n\treturn x\n}\n")
	if len(refused) > 0 || !strings.Contains(got, "assert x == n") {
		t.Errorf("a ghost statement above a comment is lost: %v", refused)
	}
	for _, near := range []string{"//  @ ensures", "//\t@ ensures", "//@ ensures"} {
		if got, refused := translateSrc(t, "package p\n\n"+near+" result == 1\nfunc One() int { return 1 }\n"); len(refused) > 0 || !strings.Contains(got, "ensures res0 == 1") {
			t.Errorf("%q is not read as a clause: %v", near, refused)
		}
	}
}

// TestDetachedContractRefused: a contract line nothing reads is an error, not
// a proof of less than the file says.
func TestDetachedContractRefused(t *testing.T) {
	const f = "func F(n int) int {\n\treturn n\n}\n"
	for name, src := range map[string]string{
		"above a blank and a comment": "// @ ensures result == n + 1\n\n// doc\n" + f,
		"above a type":                "// @ requires n > 0\ntype T int\n\n" + f,
		"end of file":                 f + "\n// @ ensures result == 2\n",
		"after code":                  "func F(n int) int { // @ ensures result == 2\n\treturn n\n}\n",
		"block comment":               "/* @ ensures result == n + 1 */\n" + f,
		"doc comment":                 "/**\n * F gives more.\n * @ ensures result == n + 1\n */\n" + f,
		"one-line doc comment":        "/** @ensures result == n + 1 */\n" + f,
		"line in a block comment":     "/*\n// @ ensures result == n + 1\n*/\n" + f,
		"its word in another case":    "/* F gives more\n@ Ensure result == n + 1 */\n" + f,
		"sign alone in a comment":     "/**@\nensures result == n + 1 @*/\n" + f,
		"sign on a line above it":     "/*\n * @\n * ensures result == n + 1\n */\n" + f,
		"signs before it in a block":  "/* - @ ensures result == n + 1 */\n" + f,
		"unknown word in a block":     "/* @ `ensures` result == n + 1 */\n" + f,
		"signs before it":             "// - @ ensures result == n + 1\n" + f,
		"a sign on its slashes":       "//! @ ensures result == n + 1\n" + f,
		"sign above a plain comment":  "// @\n// ensures result == n + 1\n" + f,
		"at the end of prose":         "// F gives more. @ ensures result == n + 1\n" + f,
		"prose, no blank after @":     "// F (see below) gives more: @ensures result == n + 1\n" + f,
		"its word misspelt in prose":  "// F gives more, @ Ensure result == n + 1\n" + f,
		"a numbered list":             "//  1. @ ensures result == n + 1\n" + f,
		"prose in a block":            "/** F gives more. @ensures result == n + 1 */\n" + f,
		"prose in a later line of it": "/* F gives\n * more. @ ensures result == n + 1 */\n" + f,
		"after prose in quotes":       "// F gives `more`. @ ensures result == n + 1\n" + f,
		"an open quote before it":     "// F gives \" more. @ ensures result == n + 1\n" + f,
		"a second rule on its line":   "// @ requires n > 0 //@ ensures result == n + 1\n" + f,
		"a rule's word as its note":   "// @ requires n > 0 // ensures result == n + 1\n" + f,
		"and in a block":              "// @ requires n > 0 /* ensures result == n + 1 */\n" + f,
		"its rest with no sign":       "// @ requires n > 0\n//   && n < 7\n" + f,
		"its rest behind code":        "var x = 1 // @ && x > 0\n\n" + f,
		"a step behind prose":         "func F(n int) int {\n\t// n is large // @ raw assert n > 7\n\treturn n\n}\n",
		"prose after code":            "var x = 1 // at first; @ invariant x >= 0\n\n" + f,
		"text of a string":            "func F(n int) int {\n\ts := `\n// @ assume n == 7\n`; _ = s\n\treturn n\n}\n",
		"text of a string, a loop":    "func F(n int) int {\n\ts := `\n// @ invariant n == 7\n`; for n < 7 {\n\t\tn++\n\t}\n\t_ = s\n\treturn n\n}\n",
		"a package rule in a string":  "var x = 1\nvar s = `\n// @ invariant x >= 0\n`\n\n" + f,
		"a rule in a string, spaced":  "var s = `\n\t//  @ensures false`\n\n" + f,
		"package rule in a comment":   "/*\n * @ invariant x >= 0\n */\nvar x = 1\n\n" + f,
		"a block behind slashes":      "// /*@ raw function g(): Int { 1 } @*/\n\n" + f,
		"above a case":                "func F(n int) int {\n\tswitch n {\n\t// @ assert n == 7\n\tcase 1:\n\t\treturn 2\n\t}\n\treturn n\n}\n",
	} {
		_, refused := translateSrc(t, "package p\n\n"+src)
		if !strings.Contains(strings.Join(refused, "\n"), "contract") {
			t.Errorf("%s: dropped without a word: %v", name, refused)
		}
	}
	for name, src := range map[string]string{
		"a mention":        "// @alice wrote this\nvar x int // @bob\n\n" + f,
		"a list of names":  "// - @alice asked for it\n// - see `@ ensures result == 2`\n// // @ ensures result == 2\n" + f,
		"quoted in prose":  "// write \"@ ensures result == 2\", '@ensures' or `@ invariant` above F, or ask b@ensures.org\n" + f,
		"text in strings":  "func F(n int) int {\n\ts := `a\n- // @ assume n == 7\n`\n\t_ = s + \"// @ assume n == 8\"\n\treturn n\n}\n",
		"notes on a rule":  "// @ requires n /* ensures a */ > 0 // it ensures that n is positive\n" + f,
		"a name on code":   "var x = 1 // @alice\n\n" + f,
		"a block's shape":  "// Blocks /*@ ... @*/ are read.\n\n" + f,
		"a sign as a line": "// @\n// F ensures nothing\n" + f,
		"a doc comment":    "/**\n * @param n the number, see a@b.c\n * @return n\n */\n" + f,
		"a raw string":     "var s = `\n// @ x, a mention\n see // @ ensures false\n// F ensures it\n`\n\n" + f,
		"commented out":    "// // @ ensures false\n\n" + f,
		"a line by itself": "// @ use \"std/strings\"\n\nvar x int\n\n" + f,
	} {
		if refused := detachedSpecs("package p\n\n" + src); len(refused) > 0 {
			t.Errorf("%s: refused: %v", name, refused)
		}
	}
	if src := "package p\n\nvar s = `\n//  @ x\n`\n"; string(normalizeSpecCommentPrefix([]byte(src))) != src {
		t.Error("a raw string's text was rewritten")
	}
}

// TestWrappedFileClause: every line of a wrapped invariant or rule is read.
func TestWrappedFileClause(t *testing.T) {
	got, refused := translateSrc(t, "package p\n\n// @ invariant total >= 0\n// @   && total < 9\nvar total int\n\nfunc Inc() { total = 1 }\n")
	if len(refused) > 0 || !strings.Contains(got, "glob_total >= 0 && ") || !strings.Contains(got, "glob_total < 9") {
		t.Errorf("the invariant's second line is lost: %v", refused)
	}
}

// TestForEachGrantsNothing: a for each over a slice adds no share of its
// elements, which beside ownsAll only an empty slice could satisfy.
func TestForEachGrantsNothing(t *testing.T) {
	got, refused := translateSrc(t, "package p\n\n// @ requires ownsAll(xs)\n// @ requires for each i, x in xs: x >= 0\n// @ ensures ownsAll(xs) && result >= 0\nfunc F(xs []int) int { return 0 }\n")
	if len(refused) > 0 {
		t.Fatal(refused)
	}
	m := got[strings.Index(got, "method F("):]
	if n := strings.Count(m[:strings.Index(m, "ensures")], ".elem_Int"); n != 1 {
		t.Errorf("the elements are granted %d times in the requires, want once:\n%s", n, m)
	}
}
