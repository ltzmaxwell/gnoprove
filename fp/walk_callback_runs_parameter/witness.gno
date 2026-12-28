package wcr

import "gno.land/p/nt/bptree/v0"

// @ use "bptree/set"

var total int

func Bump() { total++ }

// @ ensures result == old(total)
func Run(out func()) int {
	t := bptree.NewBPTree32()
	t.Set("a", true)
	t.IterateByOffset(0, 10, func(k string, v any) bool {
		out()
		return false
	})
	return total
}
