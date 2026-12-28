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
		"func F(n int) int {\n\tk := n\n\tk++\n\t// @ assert k == old(k)\n\treturn k\n}":                        true,
		"// @ ensures n == old(n)\nfunc F(n int) int { return n }":                                              false,
		"// @ requires owns(p.X)\n// @ ensures owns(p.X) && p.X == old(p.X)\nfunc F(p *T) {}":                   false,
		"// @ ensures owns(r.X) && r != nil\nfunc F() (r *T) { return &T{} }":                                   false,
		"// @ requires owns(p.X)\n// @ ensures owns(p.X) && r == old(p.X)\nfunc F(p *T) (r int) { return p.X }": false,
	} {
		_, errs := translateSrc(t, "package p\n\ntype T struct{ X int }\n\n"+src+"\n")
		if got := strings.Contains(strings.Join(errs, "\n"), want); got != bad {
			t.Errorf("refused %v, want %v: %v\n%s", got, bad, errs, src)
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

// TestLookalikeContractRefused: a comment the reader takes for a contract line
// is one, or stops the run.
func TestLookalikeContractRefused(t *testing.T) {
	for line, bad := range map[string]bool{
		"//\u00a0@ ensures result == 5":        true,
		"/// @ ensures result == 5":            true,
		"// \uff20 ensures result == 5":        true,
		"//\u200b @ ensures result == 5":       true,
		"// @\u00a0ensures result == n":        false, // read as the contract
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
