package iterwrite

import "gno.land/p/nt/avl/v0"

// @ use "avl/objects" T

type T struct{ n int }

var ts avl.Tree

// @ requires forall k string :: {obj(ts, k)} has(ts, k) ==> obj(ts, k).n >= 0
func seed() {}

// A write to the tree, reached through a helper the callback calls: the walk
// holds the tree at a read share, so this is refused by name.
func write() { ts.Set("x", &T{}) }

func iterWriteWrong() {
	ts.Iterate("", "", func(k string, v any) bool {
		write()
		return false
	})
}
