// PKGPATH: gno.land/r/demo/requiresmetbynooneinasort
package requiresmetbynooneinasort

import "sort"

// @ invariant total >= 0
var total int

type S struct{ n int }

func (s S) Len() int { return s.n }

// @ requires 0 <= i && i < j
func (s S) Less(i, j int) bool {
	total = j - i
	return false
}

func (s S) Swap(i, j int) {}

// @ ensures result >= 0
func F(cur realm) int {
	sort.Sort(S{2})
	return total
}
