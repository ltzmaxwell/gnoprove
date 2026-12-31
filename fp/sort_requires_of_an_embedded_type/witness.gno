package sortrequiresofanembeddedtype

import "sort"

// @ invariant total >= 0
var total int

type R struct{ n string }

func (r R) Len() int { return len(r.n) }

// @ requires j < len(r.n)
func (r R) Less(i, j int) bool {
	if j >= len(r.n) {
		total = -5
	}
	return true
}

func (r R) Swap(i, j int) {}

type W struct{ R }

func (w W) Len() int { return 3 }

// @ ensures result >= 0
func F() int {
	sort.Sort(W{R{"a"}})
	return total
}
