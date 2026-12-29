package capturedwalk

import "gno.land/p/nt/bptree/v0"

// @ use "bptree/set"

// @ ensures result == 0
func F() int {
	tr := bptree.NewBPTree32()
	tr.Set("a", 1)
	x := 0
	f := func() { x = 5 }
	tr.IterateByOffset(0, 10, func(k string, v any) bool {
		f()
		return true
	})
	return x
}
