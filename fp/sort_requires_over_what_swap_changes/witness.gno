package sortrequiresoverwhatswapchanges

import "sort"

// @ invariant total >= 0
var total int

type T struct{ n string }
type S struct{ p *T }

// @ requires reads(s.p.n)
// @ ensures reads(s.p.n)
func (s S) Len() int { return len(s.p.n) }

// @ requires owns(s.p.n)
// @ requires j < len(s.p.n)
// @ ensures owns(s.p.n)
func (s S) Less(i, j int) bool {
	if j >= len(s.p.n) {
		total = -5
	}
	return true
}

// @ requires owns(s.p.n)
// @ ensures owns(s.p.n)
func (s S) Swap(i, j int) { s.p.n = "" }

// @ ensures result >= 0
func F() int {
	sort.Sort(S{&T{"abc"}})
	return total
}
