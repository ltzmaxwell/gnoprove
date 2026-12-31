package requiresofamethodkeptasavalue

import "sort"

// @ invariant total >= 0
var total int

type S struct{ n string }

func (s S) Len() int { return len(s.n) }

// @ requires j < len(s.n)
func (s S) Less(i, j int) bool {
	if j >= len(s.n) {
		total = -5
	}
	return true
}

func (s S) Swap(i, j int) {}

// @ ensures result >= 0
func F() int {
	s := S{"abc"}
	sort.Sort(s)
	f := s.Less
	f(0, 5)
	return total
}
