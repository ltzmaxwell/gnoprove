package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Every ticket an exported function asks an outsider for stands in a premise:
// with the premises taken away, the check on the finished file must say so.
func TestBroughtTicketsAreNamed(t *testing.T) {
	srcs := map[string]string{
		"two pointers":   "type T struct{ N int }\n\n// @ requires p != nil && owns(p.N) && q != nil && owns(q.N)\n// @ ensures owns(p.N) && owns(q.N) && q.N == old(q.N)\nfunc F(p, q *T) {\n\tp.N = 1\n}\n",
		"two lists":      "// @ preserves ownsAll(p) && ownsAll(q)\nfunc F(p, q []int) {\n\tif len(p) > 0 {\n\t\tp[0] = 1\n\t}\n}\n",
		"two maps":       "// @ requires p != nil && owns(p) && owns(q)\n// @ ensures owns(p) && owns(q)\nfunc F(p, q map[string]int) {\n\tp[\"a\"] = 1\n}\n",
		"a part":         "type In struct{ N int }\n\ntype T struct{ In In }\n\nvar g T\n\n// @ requires p != nil && owns(p.N)\n// @ ensures owns(p.N)\nfunc F(p *In) {\n\tp.N = 1\n}\n",
		"no ticket":      "var g = []int{1}\n\nfunc F(p []int) int { return len(p) }\n",
		"never met":      "var g = []int{1}\n\n// @ preserves ownsAll(p)\nfunc F(p []int) {\n\tif len(p) > 0 {\n\t\tp[0] = 1\n\t}\n}\n",
		"two read":       "// @ requires reads(p) && reads(q)\nfunc F(p, q map[string]int) int { return p[\"a\"] + q[\"a\"] }\n",
		"shares fit":     "var g = []string{\"a\"}\n\n// @ requires readsAll(p, 1/2) && readsAll(g, 1/4)\nfunc F(p []string) int { return len(p) }\n",
		"one is whole":   "var g = []string{\"a\"}\n\n// @ requires ownsAll(q) && readsAll(p, 1/2) && readsAll(g, 1/4)\nfunc F(q, p []string) int { return len(p) }\n",
		"a key":          "type T struct{ N int }\n\nvar g any\n\n// @ requires reads(m, 1/2) && has(m, p) && m[p] != nil && owns(m[p].N)\nfunc F(m map[string]*T, p string) int { return m[p].N }\n",
		"a list of ours": "var g = []string{\"a\"}\n\n// @ requires ownsAll(p) && readsAll(g, 1/4)\nfunc F(p []string) int { return len(p) }\n",
		"none beside":    "// @ requires p != nil && owns(p)\n// @ ensures owns(p)\nfunc F(p map[string]int) {\n\tp[\"a\"] = 1\n}\n",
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
		want := !slices.Contains([]string{"no ticket", "none beside", "never met", "two read", "shares fit", "a key", "a list of ours"}, name)
		if got := unnamedTickets(vpr, tr); want != (slices.ContainsFunc(got, func(l string) bool { return strings.Contains(l, "no premise names p") })) {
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
	got := ticketsThrough("method F()\n  requires acc(aloc(p.slice_arr, i).elem_Int) && acc(aloc(q.slice_arr, j).elem_Int, 1/2) && acc(q.slice_len, 1/4) && acc(r.T_n, wildcard)", preds)
	for name, want := range map[string]string{"p": "1", "q": "1/2", "r": "0"} {
		if share := got[name].share.RatString(); share != want {
			t.Errorf("%s: the largest share is %s, want %s", name, share, want)
		}
	}
}
