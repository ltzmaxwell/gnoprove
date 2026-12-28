package wcw

import "gno.land/p/nt/avl/v0"

var total int

// @ ensures result == old(total)
func Run() int {
	t := avl.NewTree()
	t.Set("a", int64(1))
	t.Iterate("", "", func(k string, v any) bool {
		total++
		return false
	})
	return total
}
