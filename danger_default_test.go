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
	if knownPlace(&ast.LabeledStmt{}) || !knownPlace(&ast.ReturnStmt{}) {
		t.Error("a statement boxedTypes does not read must count as one that keeps the value")
	}
}

// A held predicate and what a closure holds hide their tickets from the
// forget that goes place by place: each must be opened to it (FP-196).
func TestEveryForgetOpensWhatIsHeld(t *testing.T) {
	vpr, errs := translateSrc(t, "package p\n\n/*@\ncontract Q()\n  ensures true\n\npredicate P(x *T) { owns(x.N) }\n@*/\n\ntype T struct{ N int }\n\n// @ requires f is Q\n// @ requires acc(P(x))\n// @ ensures acc(P(x))\nfunc F(f func(), x *T) {\n\tf()\n}\n")
	_, after, found := strings.Cut(vpr, "\n  Q_call(f)")
	if !found {
		t.Fatalf("no call of f: %q", errs)
	}
	for _, want := range []string{"perm(P(opq_q0))", "perm(ClosureEnv(opq_q0))"} {
		if !strings.Contains(after, want) {
			t.Errorf("after the call of f, no forget of %s", want)
		}
	}
}
