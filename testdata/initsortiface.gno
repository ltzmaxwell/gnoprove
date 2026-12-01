// sort.IsSorted calls byX's Len through the sort.Interface it is handed:
// zap runs before init, while x is 0, assuming x >= 1.
// @ invariant x >= 1
package initsortiface

import "sort"

var x int = 0

type byX []int

func (b byX) Len() int {
	if x < 1000 {
		x = 100*x - 99
	}
	return 0
}

func (b byX) Less(i, j int) bool { return false }

func (b byX) Swap(i, j int) {}

var _ = sort.IsSorted(byX{})

func init() {
	x = x + 5
}

// @ ensures result >= 1
func Get() int {
	return x
}
