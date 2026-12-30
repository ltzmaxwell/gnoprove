package main

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// owedWay is one block of testdata/owedways*.txt.
type owedWay struct{ name, sub, imp, decl, body string }

func owedWays(t *testing.T, file string) (out []owedWay) {
	t.Helper()
	src, err := os.ReadFile("testdata/" + file)
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range strings.Split("\n"+string(src), "\n== ")[1:] {
		head, rest, _ := strings.Cut(b, "\n")
		decl, body, ok := strings.Cut(rest, "-- F\n")
		if !ok {
			t.Fatalf("%s: block %q has no body", file, head)
		}
		f := append(strings.Fields(head), "")
		out = append(out, owedWay{f[0], f[1], f[2], decl, strings.TrimSpace(body)})
	}
	return out
}

var reNamesIt = regexp.MustCompile(`(?m)^[^/\n]*:= (E_Go|S_Less)\(`)

// TestOwedRunEveryWay: however a function that owes something is run, and
// however the debt is written, the call asks for it or the program is refused.
func TestOwedRunEveryWay(t *testing.T) {
	setGnoRoot(t)
	const pure = "// @ pure\nfunc nn(a int) bool { return a >= 0 }\n\n"
	const sorted = "type S struct{ n string }\n\nfunc (s S) Len() int { return len(s.n) }\n\nDEBT\nfunc (s S) Less(i, j int) bool {\n\tif j >= len(s.n) {\n\t\ttotal = -5\n\t}\n\treturn true\n}\n\nfunc (s S) Swap(i, j int) {}\n\n"
	const pred = "/*@\npredicate Nn(a int) { a >= 0 }\n@*/\n\n"
	for _, c := range []struct {
		file, pre string
		debts     [][2]string // the clause, over SUB, and what it needs
	}{
		{"owedways.txt", "", [][2]string{
			{"// @ requires SUB >= 0", ""}, {"// @ requires true &&\n// @   SUB >= 0", ""}, {"// @ preserves SUB >= 0", ""},
			{"// @ raw requires SUB >= 0", ""}, {"// @ requires nn(SUB)", pure}, {"// @ requires !(SUB < 0)", ""},
			{"// @ requires ite(true, SUB, 0) >= 0", ""}, {"/*@ requires SUB >= 0 @*/", ""}, {"// @ requires Nn(SUB)", pred},
		}},
		{"owedways_sort.txt", sorted, [][2]string{{"// @ requires j < len(s.n)", ""}, {"// @ requires 0 <= i\n// @ requires j < len(s.n)", ""}}},
	} {
		named := 0
		for _, w := range owedWays(t, c.file) {
			for _, d := range c.debts {
				src := "package p\n\n"
				if w.imp != "" {
					src += "import \"" + w.imp + "\"\n\n"
				}
				src += total20 + d[1] + strings.ReplaceAll(c.pre+w.decl, "DEBT", d[0]) + "\nfunc F() {\n" + w.body + "\n}\n"
				src = strings.ReplaceAll(src, "SUB", w.sub)
				vpr, tr := translateSrcWithTranslator(t, src)
				if len(tr.refusals()) > 0 {
					continue
				}
				if named++; !reNamesIt.MatchString(vpr) {
					t.Errorf("%s, %q: accepted, and nothing asks for it", w.name, d[0])
				}
			}
		}
		t.Logf("%s: %d accepted, each with a call that asks", c.file, named)
	}
}
