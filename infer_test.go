package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestInferTwins: infer.gno is infer_old.gno with every acc line dropped,
// so the permissions inferred must emit the same Viper, byte for byte.
func TestInferTwins(t *testing.T) {
	old, trOld, err := translatePackage([]string{"testdata/infer_old.gno"}, false)
	if err != nil {
		t.Fatal(err)
	}
	got, tr, err := translatePackage([]string{"testdata/infer.gno"}, false)
	if err != nil {
		t.Fatal(err)
	}
	if r := append(trOld.refusals(), tr.refusals()...); len(r) > 0 {
		t.Fatalf("refused: %v", r)
	}
	if want := strings.ReplaceAll(old, "infer_old", "infer"); got != want {
		t.Errorf("the twins differ:\n%s", firstDiff(want, got))
	}
	premises := strings.Join(tr.premises, "\n")
	for _, want := range []string{
		"inferred ownership: acc(o.owner) for (*Ownable).TransferOwnership",
		"inferred ownership: acc(i) for (*ID).TryNext",
		"inferred ownership: acc(node.height, 1/2) for (*Node).IsLeaf",
		"inferred ownership: acc(Tree(led.balances), 1/2) for (PrivateLedger).balanceOf",
		"separation: a != b assumed by SwapCounts (acc(a.n) && acc(b.n))",
		"separation: o assumed disjoint from package state and from the other permissions of (*Ownable).TransferOwnership",
	} {
		if !strings.Contains(premises, want) {
			t.Errorf("premises lack %q:\n%s", want, premises)
		}
	}
	if strings.Contains(strings.Join(trOld.premises, "\n"), "inferred ownership") {
		t.Errorf("an author's acc inferred something: %v", trOld.premises)
	}
}

// TestInferRows: one function apiece for the shapes the twins do not cover.
func TestInferRows(t *testing.T) {
	sugarRoot(t)
	head := "package p\n\nimport \"gno.land/p/nt/avl/v0\"\n\n// @ use \"avl/ledger\"\n\ntype T struct {\n\tn, m int\n\tt    avl.Tree\n}\n\n"
	rows := []struct{ src, want, refused string }{
		// read and write of two fields: declaration order, full and half
		{"// @ ensures true\nfunc f(p *T) { p.m = p.n }\n", "requires acc(p.n, 1/2) && acc(p.m)", ""},
		// a callee's inferred need travels up, full where it writes
		{"// @ ensures true\nfunc g(q *T) { q.n = 1 }\n\n// @ ensures true\nfunc f(p *T) { g(p) }\n", "requires acc(p.n)", ""},
		// a tree write through a pointer: the field at half, the tree full
		{"// @ ensures true\nfunc f(p *T) { p.t.Set(\"a\", int64(1)) }\n", "requires acc(p.t, 1/2) && acc(Tree(p.t))", ""},
		// an author's acc on p turns inference off for p
		{"// @ requires acc(p.n)\n// @ ensures acc(p.n)\nfunc f(p *T) { p.n = 1 }\n", "", ""},
		// a pointer and a result of one type: refused
		{"// @ ensures true\nfunc f(p *T) *T { p.n = 1; return p }\n", "", "two *T pointers (p, res0)"},
		// no contract at all: left as today
		{"func f(p *T) { p.n = 1 }\n", "", ""},
	}
	for _, r := range rows {
		vpr, tr := emitSrc(t, head+r.src)
		refusals := strings.Join(tr.refusals(), "\n")
		if r.refused != "" {
			if !strings.Contains(refusals, r.refused) {
				t.Errorf("%s: want a refusal naming %q, got %q", r.src, r.refused, refusals)
			}
			continue
		}
		if refusals != "" {
			t.Errorf("%s: refused: %s", r.src, refusals)
		}
		inferred := strings.Contains(strings.Join(tr.premises, "\n"), "inferred ownership")
		if r.want == "" && inferred {
			t.Errorf("%s: inferred %v", r.src, tr.premises)
		}
		if r.want != "" && !strings.Contains(strings.Join(tr.premises, "\n"), strings.TrimPrefix(r.want, "requires ")) {
			t.Errorf("%s: want %q in premises, got %v\n%s", r.src, r.want, tr.premises, vpr)
		}
	}
}

func emitSrc(t *testing.T, src string) (string, *translator) {
	t.Helper()
	f := filepath.Join(t.TempDir(), "p.gno")
	if err := os.WriteFile(f, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	got, tr, err := translatePackage([]string{f}, false)
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	return got, tr
}
