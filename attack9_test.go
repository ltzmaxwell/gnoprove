package main

import (
	"strings"
	"testing"
)

// TestRuleReads: how a rule spells a field, whole values, embedded fields and
// ghost functions included, does not decide whether its address or an exported
// part of it is seen.
func TestRuleReads(t *testing.T) {
	const src = `package a

type base struct{ N, k int }

type in struct{ N int }

type T struct {
	m, n int
	EXTRA
}

/*@
pure func zero(t *T) bool
  requires reads(t.n)
{ t.n == 0 }

pure func low(t *T) bool
  requires reads(t.base)
{ t.base.N == 0 }
@*/

func (t *T) P() *int { return &t.n }

// @ invariant T(t): RULE
`
	for _, c := range []struct{ extra, rule, want string }{
		{"", "t.n == 0", "takes the address"},
		{"", "(t).n == 0", "takes the address"},
		{"", "(*t).n == 0", "takes the address"},
		{"", "t.m == 0 && *t == T{}", "takes the address"},
		{"", "t.m == 0 && zero(t)", "takes the address"},
		{"", "t.m == 0", ""},
		{"", "t != nil && t.m == 0", ""},
		{"base", "t.m == 0", ""},
		{"base", "t.base == base{}", "exported field N"},
		{"base", "t.m == 0 && t.N == 0", "exported field N"},
		{"base", "t.m == 0 && low(t)", "exported field N"},
		{"b in", "t.b == in{}", ""},
		{"X int", "t.m == 0 && *t == T{}", "exported field X"},
	} {
		s := strings.Replace(strings.Replace(src, "EXTRA", c.extra, 1), "RULE", c.rule, 1)
		if !strings.Contains(c.extra, "base") {
			i, j := strings.Index(s, "pure func low"), strings.Index(s, "@*/")
			s = s[:i] + s[j:]
		}
		if strings.HasPrefix(c.want, "exported") {
			s = strings.Replace(s, "return &t.n", "return nil", 1)
		}
		_, all := translateSrc(t, s)
		refs := strings.Join(all, "\n")
		if c.want == "" && refs != "" || !strings.Contains(refs, c.want) {
			t.Errorf("{%s} %s: want %q, got %q", c.extra, c.rule, c.want, refs)
		}
	}
}

// TestPromotedCallKeepsAddress: a method of an embedded field, called on the
// T, hands out the address of what the rule reads.
func TestPromotedCallKeepsAddress(t *testing.T) {
	const src = "package a\n\ntype base struct{ n int }\n\nfunc (b *base) p() *int { return &b.n }\n\ntype T struct{ base }\n\n// @ invariant T(t): t.base == base{}\n\nfunc (t *T) Q() *int { return t.p() }\n"
	_, all := translateSrc(t, src)
	if refs := strings.Join(all, "\n"); !strings.Contains(refs, "takes the address") {
		t.Errorf("got %q", refs)
	}
}

func TestWithoutAcc(t *testing.T) {
	for in, want := range map[string]string{
		"acc(g.f) && g.f == 0":           "true && g.f == 0",
		"(acc(g.f) && g.f == 0) && true": "(true && g.f == 0) && true",
		"(acc(P(g.f), 1/2))":             "(true)",
		"acc(g.f":                        "acc(g.f",
	} {
		if got := withoutAcc(in); got != want {
			t.Errorf("%s: got %q, want %q", in, got, want)
		}
	}
}

// TestSpacingHidesNothing: Viper written by hand may put blanks and notes
// where the translation puts none.
func TestSpacingHidesNothing(t *testing.T) {
	const zero = "function zero(t: Ref): Bool\n  requires acc (t.T_K, wildcard)\n{ t.T_K == 0 }\n"
	for body, want := range map[string]bool{
		"acc(t.T_K)":                             false,
		"acc (t . T_K)":                          false,
		"acc(t.T_K) && t. T_K == 0":              true,
		"acc(t.T_K) && t /* a */ .T_K == 0":      true,
		"acc(t.T_K) && zero (t)":                 true,
		"acc(t.T_K) && (true ==> t\n  .T_K > 0)": true,
	} {
		text := plainSpacing(zero + "predicate Q(t: Ref) { " + body + " }\n")
		if got := predClaims(text, nil)["Q"]; got != want {
			t.Errorf("%s: claims %v, want %v", body, got, want)
		}
		if !heapFuncs(text, nil)["zero"] {
			t.Errorf("%s: zero asks for no ticket", body)
		}
	}
	if !heapFuncs("define Z(t) (t.T_K == 0)\n", nil)["Z"] {
		t.Error("a macro counts as harmless")
	}
}

// TestFixedFieldOfAHeldType: whoever may have a variable of a type may
// overwrite it whole, so its hidden fields are not fixed.
func TestFixedFieldOfAHeldType(t *testing.T) {
	const src = "// PKGPATH: gno.land/r/x/a\npackage a\n\ntype tt struct{ n int }\n\ntype I interface{ Go() }\n\n/*@\npredicate Good(t *tt) { acc(t.n) && t.n == 0 }\n@*/\n\n// @ requires acc(Good(t))\n// @ ensures true\nfunc run(i I, t *tt) { i.Go() }\n\n"
	for more, want := range map[string]bool{
		"":                                true,
		"func New() *tt { return &tt{} }": false,
		"type W struct{ t tt }":           false,
		"type W struct{ t *tt }":          true,
	} {
		vpr, _ := translateOneBlind(t, src+more+"\n")
		if got := strings.Contains(vpr, "} acc(Good(opq_q0), old["); got != want {
			t.Errorf("%q: given back=%v, want %v", more, got, want)
		}
	}
}
