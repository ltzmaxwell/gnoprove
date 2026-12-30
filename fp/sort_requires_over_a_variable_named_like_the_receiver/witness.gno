package sortrequiresoveravariablenamedlikethereceiver

import "sort"

// @ invariant total >= 0
var total int

var ss = "abc"

type S struct{ n int }

func (s S) Len() int { return len(ss) }

// @ requires j < len(ss)
func (s S) Less(i, j int) bool {
	if j >= len(ss) {
		total = -5
	}
	return true
}

func (s S) Swap(i, j int) { ss = "" }

// @ ensures result >= 0
func F() int {
	sort.Sort(S{2})
	return total
}
