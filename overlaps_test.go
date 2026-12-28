package main

import (
	"strings"
	"testing"
)

// checkBodies translates head with each body put in place of BODY, one
// statement per "; ", and looks for want among the refusals.
func checkBodies(t *testing.T, head, want string, bad, good []string) {
	t.Helper()
	run := func(body string) string {
		_, errs := translateSrc(t, strings.Replace(head, "BODY", strings.ReplaceAll(body, "; ", "\n"), 1))
		return strings.Join(errs, "\n")
	}
	for _, b := range bad {
		if why := run(b); !strings.Contains(why, want) {
			t.Errorf("not refused: %s\n%s", b, why)
		}
	}
	for _, b := range good {
		if why := run(b); strings.Contains(why, want) {
			t.Errorf("refused: %s\n%s", b, why)
		}
	}
}

// TestOverlappingAssignmentRefused: a, a[0] = b, 3 stores in the array a held
// before the list, and p.X, q = 9, *p copies *p only after the first store.
func TestOverlappingAssignmentRefused(t *testing.T) {
	const head = `package p
type In struct{ X, Y int }
type H struct { A [2]int; I In; N int }
type T struct { V H; next *T; k int }
var G H
// @ ensures result2 == 3
func two() (H, int) { return H{}, 3 }
// @ ensures result == 3
func one() (int, In) { return 3, In{} }
// @ requires acc(p.N, 1/2) && acc(p.A, 1/2) && acc(p.I, 1/2)
// @ ensures acc(p.N, 1/2) && acc(p.A, 1/2) && acc(p.I, 1/2)
func leak(p *H) (int, H) { return 3, *p }

func F() {
BODY
}
`
	bad := []string{
		`h := H{}; h, h.N = H{}, 3`,
		`h := H{}; h, h.N = two()`,
		`h := H{}; h, h.I.X = H{}, 3`,
		`h := H{}; h.I, h.I.X = In{}, 3`,
		`h := H{}; h, h.A[0] = H{}, 3`,
		`p := &H{}; *p, p.I.X = H{}, 3`,
		`p := &H{}; *p, p.A[0] = H{}, 3`,
		`s := []H{{}}; s[0], s[0].N = H{}, 3`,
		`a := [2]In{}; a, a[0].X = [2]In{}, 3`,
		`a := [2]In{}; i := 0; a[i], a[0].X = In{}, 3`,
		`p := &H{N:1}; q := H{}; p.N, q = 9, *p; _ = q`,
		`h := H{}; q := H{}; h.N, q = 9, h; _ = q`,
		`h := H{}; q := H{}; h.I, q = In{}, h; _ = q`,
		`h := H{}; q := H{}; ip := &h.I; ip.X, q = 9, h; _ = q`,
		`a := [2]int{}; b := [2]int{}; s := a[:]; s[0], b = 9, a; _ = b`,
		`h := H{}; var q any; h.N, q = 9, h; _ = q`,
		`k := In{1,1}; m := map[In]int{}; k.X, m[k] = 9, 5`,
		`p := &H{}; q := H{}; p.N, q = leak(p); _ = q`,
		`a := [2]int{}; b := [2]int{}; a, b, a[0] = b, a, 7; _ = b`,
		`q := H{}; G.N, q = 9, G; _ = q`,
	}
	good := []string{
		`p := &H{}; *p, p.N = H{}, 3`,
		`a := [2]int{}; b := [2]int{}; a, b = b, a; _ = b`,
		`a := [2]int{}; a[0], a[1] = a[1], a[0]`,
		`h := H{}; g := H{}; h.N, g = 9, H{}; _ = g`,
		`h := H{}; g := H{}; g2 := H{}; h.N, g = 9, g2; _ = g`,
		`h := H{}; h.N, h.I = 9, In{}`,
		`h := H{}; h.N, h.I = one()`,
		`h := H{}; h.A[0], h.A[1] = 1, 2`,
		`h := H{}; g := H{}; g, h.N = H{}, 3; _ = g`,
		`x, h := 1, H{}; _, _ = x, h`,
		`t := &T{}; t.k, t.next = 1, nil`,
		`a := [2]In{}; a[0], a[1].X = In{}, 3`,
		`var i int; var in In; i, in = one(); _, _ = i, in`,
	}
	checkBodies(t, head, "in one assignment is unsupported", bad, good)
}
