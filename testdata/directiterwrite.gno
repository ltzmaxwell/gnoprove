package directiterwrite

import "gno.land/p/nt/avl/v0"

// @ use "avl/objects" T

type T struct{ n int }

var ts avl.Tree

// @ invariant forall k string :: {obj(ts, k)} has(ts, k) ==> obj(ts, k).n >= 0

// The callback removes directly, not through a helper: the walk holds the
// tree at a read share, so this is refused by name.
// @ ensures true
func DirectWriteWrong() {
	ts.Iterate("", "", func(k string, v any) bool {
		ts.Remove(k)
		return false
	})
}
