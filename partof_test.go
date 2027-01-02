package main

import (
	"regexp"
	"strings"
	"testing"
)

// What outside code can build a parameter from, out of what the package keeps:
// a pointer to an int or a T, or a list of ints, arrays or T. On the VM a caller
// built 100 of these 106 pairs and the write showed through p; it cannot make a
// list of type L (5), nor a []T of one object (1), where the tool is careful.
func TestPartOfAKeptValue(t *testing.T) {
	setGnoRoot(t)
	const decls = `// PKGPATH: gno.land/r/demo/al
package al

type T struct{ N int }
type TA struct{ A [2]int }
type L []int
type HL struct{ L []int }
type HP struct{ P *int }
type HT struct{ O *T }

`
	params := map[string][4]string{ // the parameter, its tickets, what is read, what it can be built from
		"pointer":            {"p *int", "p != nil && reads(*p)", "*p", "*int"},
		"list":               {"p []int", "readsAll(p) && len(p) == 1", "p[0]", "[]int"},
		"last, any number":   {"p ...int", "readsAll(p) && len(p) == 1", "p[0]", "[]int"},
		"list type":          {"p L", "readsAll(p) && len(p) == 1", "p[0]", "[]int"},
		"lists":              {"p [][]int", "readsAll(p) && len(p) == 1 && readsAll(p[0]) && len(p[0]) == 1", "p[0][0]", "[]int"},
		"map of lists":       {"p map[string][]int", `p != nil && reads(p) && readsAll(p["a"]) && len(p["a"]) == 1`, `p["a"][0]`, "[]int"},
		"pointer to a list":  {"p *[]int", "p != nil && reads(*p) && readsAll(*p) && len(*p) == 1", "(*p)[0]", "[]int"},
		"struct with a list": {"p HL", "readsAll(p.L) && len(p.L) == 1", "p.L[0]", "[]int"},
		"pointers":           {"p []*int", "readsAll(p) && len(p) == 1 && p[0] != nil && reads(*p[0])", "*p[0]", "*int"},
		"map of pointers":    {"p map[string]*int", `p != nil && reads(p) && p["a"] != nil && reads(*p["a"])`, `*p["a"]`, "*int"},
		"struct, pointer":    {"p HP", "p.P != nil && reads(*p.P)", "*p.P", "*int"},
		"array of pointers":  {"p [1]*int", "p[0] != nil && reads(*p[0])", "*p[0]", "*int"},
		"object":             {"p *T", "p != nil && reads(p.N)", "p.N", "*T"},
		"objects":            {"p []*T", "readsAll(p) && len(p) == 1 && p[0] != nil && reads(p[0].N)", "p[0].N", "*T"},
		"map of objects":     {"p map[string]*T", `p != nil && reads(p) && p["a"] != nil && reads(p["a"].N)`, `p["a"].N`, "*T"},
		"struct, object":     {"p HT", "p.O != nil && reads(p.O.N)", "p.O.N", "*T"},
		"arrays":             {"p [][2]int", "readsAll(p) && len(p) == 1", "p[0][0]", "[][2]int"},
		"structs":            {"p []T", "readsAll(p) && len(p) == 1", "p[0].N", "[]T"},
	}
	kept := map[string][4]string{ // the variable, its tickets, the write, what can be built from it
		"int":               {"var N int", "", "N = 7", "*int"},
		"array":             {"var A [2]int", "", "A[0] = 7", "*int []int"},
		"array of arrays":   {"var A [2][2]int", "", "A[1][0] = 7", "*int []int [][2]int"},
		"struct":            {"var X T", "", "X.N = 7", "*int *T"},
		"array in a struct": {"var X TA", "", "X.A[0] = 7", "*int []int"},
		"array of structs":  {"var A [2]T", "", "A[0].N = 7", "*int *T []T"},
		"list of structs":   {"var G = []T{{}}", "len(G) == 1 && ownsAll(G)", "G[0].N = 7", "*int *T []T"},
		"list of arrays":    {"var G = [][2]int{{}}", "len(G) == 1 && ownsAll(G)", "G[0][0] = 7", "*int []int [][2]int"},
		"object":            {"var G = &T{}", "G != nil && owns(G.N)", "G.N = 7", "*int *T []T"},
		"array behind one":  {"var G = &TA{}", "G != nil && owns(G.A)", "G.A[0] = 7", "*int []int"},
	}
	pairs, silent := 0, 0
	for pn, p := range params {
		for kn, k := range kept {
			// Without a rule the tool gives some parameters a ticket by itself.
			for _, body := range []string{k[2] + "\n\treturn " + p[2], "\n\tx := " + p[2] + "\n\t" + p[2] + " = 7\n\treturn x"} {
				src := decls + k[0] + "\n\nfunc F(cur realm, " + p[0] + ") int {\n\t" + body + "\n}\n"
				got, tr := translateSrcWithTranslator(t, src)
				_, head, _ := strings.Cut(got, "\nmethod F(")
				head, _, _ = strings.Cut(head, "\n{")
				held := reHeldP.MatchString(notCode.ReplaceAllString(head, ""))
				if held {
					silent++
				}
				if part := strings.Contains(" "+k[3]+" ", " "+p[3]+" "); held && part && len(tr.refusals()) == 0 && !strings.Contains(strings.Join(tr.premises, "\n"), "p assumed disjoint from package state") {
					t.Errorf("%s / %s: a ticket of the tool's own, and nothing said\n%s\n%s", pn, kn, src, head)
				}
			}
			src := decls + k[0] + "\n\n// @ requires " + p[1] + "\n"
			if k[1] != "" {
				src += "// @ requires " + k[1] + "\n"
			}
			src += "// @ ensures result == old(" + p[2] + ")\nfunc F(cur realm, " + p[0] + ") int {\n\t" + k[2] + "\n\treturn " + p[2] + "\n}\n"
			_, tr := translateSrcWithTranslator(t, src)
			refused, said := len(tr.refusals()) > 0, strings.Contains(strings.Join(tr.premises, "\n"), "separation: p assumed disjoint from package state")
			switch part := strings.Contains(" "+k[3]+" ", " "+p[3]+" "); {
			case part && !refused && !said:
				t.Errorf("%s / %s: nothing said\n%s", pn, kn, src)
			case !part && said && !strings.HasPrefix(p[0], "p *"):
				t.Errorf("%s / %s: a premise that no caller can break", pn, kn)
			case part:
				pairs++
			}
		}
	}
	t.Logf("%d pairs, %d with a ticket of the tool's own", pairs, silent)
	if silent == 0 {
		t.Error("the tool gave no ticket by itself: the test looks for the wrong text")
	}
}

var reHeldP = regexp.MustCompile(`requires [^\n]*\b(acc|own\w*|reads\w*|slice\w*)\([^\n]*\bp\b`)

// What an outsider left in a variable, or gives beside a value, is asked too.
func TestPartOfAnotherValue(t *testing.T) {
	setGnoRoot(t)
	const head = "// PKGPATH: gno.land/r/demo/al\npackage al\n\ntype T struct{ N int }\ntype TA struct{ A [2]int }\ntype L []int\ntype H struct{ l []int }\n\nvar A [2]int\nvar N int\n"
	const read = "// @ requires readsAll(l) && len(l) == 1\n// @ ensures result == old(l[0])\nfunc F(cur realm) int {\n\tA[0] = 7\n\treturn l[0]\n}\n"
	for name, c := range map[string][2]string{
		"kept list":    {"var l []int\n\nfunc Keep(cur realm, p []int) { l = p }\n\n" + read, "left in l assumed"},
		"fresh list":   {"var l []int\n\nfunc Keep(cur realm, k int) { l = []int{k} }\n\n" + read, ""},
		"kept pointer": {"var l *int\n\nfunc Keep(cur realm, p *int) { l = p }\n\n// @ requires l != nil && reads(*l)\n// @ ensures result == old(*l)\nfunc F(cur realm) int {\n\tN = 7\n\treturn *l\n}\n", "left in l assumed"},
		"kept inside":  {"var h H\n\nfunc Keep(cur realm, p []int) { h.l = p }\n\n" + strings.ReplaceAll(strings.ReplaceAll(read, "(l", "(h.l"), " l[", " h.l["), "left in h assumed"},
		"receiver":     {"// @ requires readsAll(p) && len(p) == 1\n// @ ensures result == old(p[0])\nfunc (p L) F(cur realm) int {\n\tA[0] = 7\n\treturn p[0]\n}\n", "p assumed disjoint"},
		"a callback's": {"/*@\ncontract Give() []int\n  ensures readsAll(result) && len(result) == 1\n@*/\n\n// @ requires f is Give\nfunc F(cur realm, f func() []int) int {\n\tl := f()\n\tA[0] = 7\n\treturn l[0]\n}\n", "f assumed disjoint"},
		"two values": {"// @ requires q != nil && owns(q.A) && owned(q) && readsAll(p) && len(p) == 1\n// @ ensures result == old(p[0])\nfunc F(cur realm, q *TA, p []int) int {\n\tq.A[0] = 7\n\treturn p[0]\n}\n",
			"q, p assumed disjoint"},
		"no rule at all": {"func F(cur realm, p *int, q *int) int {\n\tx := *q\n\t*p = 7\n\treturn *q - x\n}\n", "assumed disjoint"},
		"two lists": {"// @ requires ownsAll(q) && owned(q) && len(q) == 1 && readsAll(p) && len(p) == 1 && p[0] != nil && reads(*p[0])\n// @ ensures result == old(*p[0])\nfunc F(cur realm, q []T, p []*int) int {\n\tq[0].N = 7\n\treturn *p[0]\n}\n",
			"q, p assumed disjoint"},
	} {
		_, tr := translateSrcWithTranslator(t, head+c[0])
		got := strings.Join(tr.premises, "\n")
		if r := tr.refusals(); len(r) > 0 || !strings.Contains(got, c[1]) || c[1] == "" && got != "" {
			t.Errorf("%s: premises %q, refusals %q", name, got, r)
		}
	}
}

// The tickets a type's rule brings count as the author's do.
func TestPartOfByATypeRule(t *testing.T) {
	setGnoRoot(t)
	const head = "// PKGPATH: gno.land/p/demo/al\npackage al\n\ntype T struct {\n\tk int\n\tN int\n}\n\n// @ invariant T(t): t.k == 0\n\nfunc New() *T { return &T{} }\n\n"
	for src, want := range map[string]string{
		"func (t *T) F(p *int) int {\n\tx := t.N\n\t*p = x + 1\n\treturn t.N - x\n}\n":     "t, p assumed disjoint",
		"func (t *T) F(p *int) T {\n\tx := t.N\n\t*p = x + 1\n\treturn T{k: t.N - x}\n}\n": "t, p assumed disjoint",
		"func F(t *T, p *int) int {\n\tx := t.N\n\t*p = x + 1\n\treturn t.N - x\n}\n":      "t, p assumed disjoint",
		"func F(t, u *T) int {\n\tx := t.N\n\tu.N = x + 1\n\treturn t.N - x\n}\n":          "t != u assumed",
		"func F(t *T, s string) int {\n\tx := t.N\n\tt.N = len(s)\n\treturn t.N - x\n}\n":  "",
	} {
		_, tr := translateSrcWithTranslator(t, head+src)
		got := strings.Join(tr.premises, "\n")
		if r := tr.refusals(); len(r) > 0 || !strings.Contains(got, want) || want == "" && strings.Contains(got, "s assumed") {
			t.Errorf("%s: premises %q, refusals %q", src, got, r)
		}
	}
}
