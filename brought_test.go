package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Every ticket an exported function asks an outsider for stands in a premise:
// with the premises taken away, the check on the finished file must say so.
func TestBroughtTicketsAreNamed(t *testing.T) {
	srcs := map[string]string{
		"two pointers": "type T struct{ N int }\n\n// @ requires p != nil && owns(p.N) && q != nil && owns(q.N)\n// @ ensures owns(p.N) && owns(q.N) && q.N == old(q.N)\nfunc F(p, q *T) {\n\tp.N = 1\n}\n",
		"two lists":    "// @ preserves ownsAll(p) && ownsAll(q)\nfunc F(p, q []int) {\n\tif len(p) > 0 {\n\t\tp[0] = 1\n\t}\n}\n",
		"two maps":     "// @ requires p != nil && owns(p) && owns(q)\n// @ ensures owns(p) && owns(q)\nfunc F(p, q map[string]int) {\n\tp[\"a\"] = 1\n}\n",
		"a part":       "type In struct{ N int }\n\ntype T struct{ In In }\n\nvar g T\n\n// @ requires p != nil && owns(p.N)\n// @ ensures owns(p.N)\nfunc F(p *In) {\n\tp.N = 1\n}\n",
		"no ticket":    "var g = []int{1}\n\nfunc F(p []int) int { return len(p) }\n",
		"never met":    "var g = []int{1}\n\n// @ preserves ownsAll(p)\nfunc F(p []int) {\n\tif len(p) > 0 {\n\t\tp[0] = 1\n\t}\n}\n",
		"two read":     "// @ requires reads(p) && reads(q)\nfunc F(p, q map[string]int) int { return p[\"a\"] + q[\"a\"] }\n",
		"none beside":  "// @ requires p != nil && owns(p)\n// @ ensures owns(p)\nfunc F(p map[string]int) {\n\tp[\"a\"] = 1\n}\n",
	}
	for name, src := range srcs {
		file := filepath.Join(t.TempDir(), "w.gno")
		if err := os.WriteFile(file, []byte("// PKGPATH: gno.land/r/demo/w\npackage w\n\n"+src), 0o644); err != nil {
			t.Fatal(err)
		}
		vpr, tr, err := translatePackage([]string{file}, false)
		if err != nil || len(tr.errs) > 0 {
			t.Fatalf("%s: %v %v", name, err, tr.errs)
		}
		if got := unnamedTickets(vpr, tr); len(got) > 0 {
			t.Errorf("%s: %s, though the premises are %q", name, got, tr.premises)
		}
		tr.premises = nil
		want := name != "no ticket" && name != "none beside" && name != "never met" && name != "two read"
		if got := unnamedTickets(vpr, tr); want != (len(got) > 0 && strings.Contains(got[0], "no premise names p")) {
			t.Errorf("%s: without its premises the check says %q", name, got)
		}
	}
}

func TestTicketsThroughAName(t *testing.T) {
	preds := map[string]bool{"acc": true, "Tree": true}
	for _, c := range []struct {
		requires, name string
		want           bool
	}{
		{"acc(Tree(t))", "t", true},
		{"t != null && Tree(t)\n  ensures Tree(u)", "t", true},
		{"t != null && Tree(t)\n  ensures Tree(u)", "u", false},
		{"acc(globals().glob_g)", "glob_g", false},
		{"acc(globals().glob_g) && acc(globals().glob_g.T_n)", "glob_g", true},
		{"forall i: Int :: acc(aloc(p.slice_arr, i).elem_Int)", "p", true},
	} {
		if _, got := ticketsThrough("method F()\n  requires "+c.requires, preds)[c.name]; got != c.want {
			t.Errorf("requires %s: asked through %s is %v, want %v", c.requires, c.name, got, c.want)
		}
	}
}
