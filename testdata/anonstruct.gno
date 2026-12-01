package anonstruct

// An anonymous struct is a value keyed by its fields: a slice of them is
// ranged, its fields read, and a literal of the same type built.

var seed = []struct {
	Name  string
	Owner address
}{
	{"a", "g1a"},
	{"b", "g1b"},
}

// @ requires reads(seed) && ownsAll(seed)
// @ ensures  reads(seed) && ownsAll(seed)
// @ ensures  result >= 0 && result <= len(seed)
func countOwned(by address) int {
	n := 0
	// @ invariant reads(seed) && ownsAll(seed) && 0 <= n && n <= i && i <= len(seed)
	for i, e := range seed {
		if e.Owner == by {
			n++
		}
	}
	return n
}

// @ ensures result.Name == name && result.Owner == owner
func pair(name string, owner address) struct {
	Name  string
	Owner address
} {
	return struct {
		Name  string
		Owner address
	}{name, owner}
}
