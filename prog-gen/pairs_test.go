package main

import "testing"

// TestPairs: enough combinations are Go, and every type, place and use is in one.
func TestPairs(t *testing.T) {
	if testing.Short() {
		t.Skip("types every combination")
	}
	good, seen := 0, map[string]bool{}
	for id := range pairCount() {
		if wellTyped(pairProgram(0, id)) == nil {
			good++
			ty, src, use := pairName(id)
			seen[ty.typ], seen[src.name], seen[use] = true, true, true
		}
	}
	t.Logf("%d of %d are Go", good, pairCount())
	for _, x := range pairTypes {
		if !seen[x.typ] {
			t.Errorf("no program with the type %s", x.typ)
		}
	}
	for _, x := range pairSources {
		if !seen[x.name] {
			t.Errorf("no program with the place %q", x.name)
		}
	}
	for _, x := range pairUses {
		if !seen[x] {
			t.Errorf("no program with the use %q", x)
		}
	}
}
