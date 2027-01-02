package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A rule in the body is a promise too: what a ticket says of its place, which
// the rule is proved from, is printed unless the run stops before the rule.
func TestRuleInTheBodyPrintsWhatATicketSays(t *testing.T) {
	const loop = "\tn := 0\n\t// @ invariant n == 0\n\tfor range []int{1, 2} {\n\t\tif p == nil {\n\t\t\tn = -7\n\t\t}\n\t}\n\treturn n\n}\n"
	const plain = "\tn := 0\n\tfor range []int{1, 2} {\n\t\tif p == nil {\n\t\t\tn = -7\n\t\t}\n\t}\n\treturn n\n}\n"
	const typ = "package p\n\ntype T struct{ x int }\n\n"
	for _, c := range []struct {
		src  string
		want bool
	}{
		{typ + "// @ requires owns(p)\nfunc F(p map[string]int) int {\n" + loop, true},
		{typ + "// @ requires acc(p.x)\nfunc F(p *T) int {\n" + loop, true},
		{typ + "// @ requires owns(*p)\nfunc F(p *int) int {\n" + loop, true},
		{typ + "// @ requires acc(p.x)\nfunc F(p *T) int {\n\tp.x = 0\n" + loop, false}, // stops first
		{typ + "// @ requires acc(p.x)\nfunc F(p *T) int {\n\tn := help(p)\n\tp.x = 0\n\treturn n\n}\n\n// @ requires acc(p.x)\nfunc help(p *T) int {\n" + loop, true},
		{typ + "// @ requires acc(p.x)\nfunc F(p *T) int {\n\tn := 0\n\tif p == nil {\n\t\tn = -7\n\t\t// @ assert n == 0\n\t}\n\treturn n\n}\n", true},
		{typ + "// @ requires acc(p.x)\nfunc F(p *T) int {\n" + plain, false}, // nothing is claimed
		{typ + "// @ requires owns(p)\nfunc F(p map[string]int) int {\n" + plain, false},
	} {
		p := filepath.Join(t.TempDir(), "p.gno")
		if err := os.WriteFile(p, []byte(c.src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{p}, false)
		if err != nil {
			t.Fatal(err)
		}
		line := requiresLine(tr.entryRequires([]string{p}, vpr))
		if got := strings.Contains(line, "F: p != nil"); got != c.want {
			t.Errorf("printed %v, want %v: %s\n%s", got, c.want, line, c.src)
		}
	}
}

// A start value may call what is proved from a rule of the package only where
// nothing is claimed: a rule in the body, or a helper's requires, is a claim.
func TestStartValueOfAClaimInTheBody(t *testing.T) {
	const head = "package p\n\n// @ invariant T(t): t.x >= 0\ntype T struct{ x int }\n\nvar v = T{-7}.F()\n\nfunc Show() int { return v }\n\n"
	for src, fine := range map[string]bool{
		"func (t T) F() int {\n\ts := 0\n\tfor i := 0; i < 3; i++ {\n\t\ts = t.x\n\t}\n\treturn s\n}\n":                                       true,
		"func (t T) F() int {\n\ts := 0\n\t// @ invariant s >= 0\n\tfor i := 0; i < 3; i++ {\n\t\ts = t.x\n\t}\n\treturn s\n}\n":              false,
		"func (t T) F() int {\n\ts := t.x\n\t// @ assert s >= 0\n\treturn s\n}\n":                                                             false,
		"func (t T) F() int { return g(t.x) }\n\nfunc g(x int) int { return x }\n":                                                            true,
		"func (t T) F() int { return g(t.x) }\n\n// @ requires x >= 0\nfunc g(x int) int { return x }\n":                                      false,
		"func (t T) F() int { return h(t.x) }\n\nfunc h(x int) int { return g(x) }\n\n// @ requires x >= 0\nfunc g(x int) int { return x }\n": false,
		"func (t T) F() int { return g(t) }\n\nfunc g(t T) int {\n\ts := t.x\n\t// @ assert s >= 0\n\treturn s\n}\n":                          false,
	} {
		_, tr := translateIn(t, map[string]string{"p.gno": head + src}, "p.gno")
		refused := strings.Contains(strings.Join(tr.refusals(), "\n"), "a package variable's first value calls")
		if refused == fine {
			t.Errorf("refused %v:\n%s\n%v", refused, src, tr.refusals())
		}
	}
}
