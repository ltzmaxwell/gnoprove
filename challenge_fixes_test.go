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
	if !strings.Contains(strings.Join(refused, "\n"), "name its fields") {
		t.Errorf("a struct holding a slice was compared as a value: %v", refused)
	}
}
