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

// TestPairShares: a small share holds every use, and the shares are disjoint.
func TestPairShares(t *testing.T) {
	uses, seen := map[string]bool{}, map[int]bool{}
	for seed := range int64(3) {
		for _, id := range pairIDs(seed, 2000) {
			if seen[id] {
				t.Fatalf("combination %d is in two shares", id)
			}
			seen[id] = true
			if seed == 0 {
				_, _, use := pairName(id)
				uses[use] = true
			}
		}
	}
	if len(uses) != len(pairUses) {
		t.Errorf("2000 programs hold %d of %d uses", len(uses), len(pairUses))
	}
}
