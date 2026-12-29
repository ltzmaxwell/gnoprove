package main

import (
	"go/ast"
	"strings"
	"testing"
)

// What a check does not know counts as danger; these pin that default.

// A pointer read once is not known to be there after a call that may reset it.
func TestMayStopAfterACall(t *testing.T) {
	const head = "package p\n\ntype R interface{ Run() }\n\ntype P struct{ a int }\n\n// @ invariant n == 0\nvar n int\n\nvar p = &P{}\n\nfunc reset() { p = nil }\n\nfunc Do(r R) { r.Run() }\n\n"
	const says = "it may run Set, stop its panic at line"
	for body, stops := range map[string]bool{
		"_ = p.a\n\treset()\n\tn = 5\n\t_ = p.a\n\tn = 0": true,
		"_ = p.a\n\tn = 5\n\t_ = p.a\n\tn = 0":            false,
		"reset()\n\t_ = p.a\n\tn = 5\n\t_ = p.a\n\tn = 0": false,
	} {
		_, errs := translateSrc(t, head+"func Set() {\n\t"+body+"\n}\n")
		if got := strings.Contains(strings.Join(errs, "\n"), says); got != stops {
			t.Errorf("%q: may stop halfway = %v, want %v\n%s", body, got, stops, strings.Join(errs, "\n"))
		}
	}
}

// Nothing exported leads to p, and the unknown call may still write *p.
func TestForgetsWithoutAReason(t *testing.T) {
	vpr, tr := translateSrcWithTranslator(t, "package p\n\ntype R interface{ Run() }\n\n// @ requires p != nil && owns(*p)\n// @ ensures owns(*p)\nfunc keep(r R, p *int) int {\n\t*p = 1\n\tr.Run()\n\treturn *p\n}\n")
	state, _ := tr.reentrantState(vpr)
	if got := state["keep"]; len(got) != 1 {
		t.Errorf("forgets %q after r.Run(), want the ticket for *p", got)
	}
}

func TestUnknownPlaceKeepsAValue(t *testing.T) {
	if knownPlace(&ast.SendStmt{}) || !knownPlace(&ast.ReturnStmt{}) {
		t.Error("a statement boxedTypes does not read must count as one that keeps the value")
	}
}
