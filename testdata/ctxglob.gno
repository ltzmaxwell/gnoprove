package ctxglob

import "gno.land/p/nt/avl/v0"

// A package global sharing its name with the walk's start bound: the context
// names are model-only, so the callback body must see the global tree.
type T struct{ n int }

var start avl.Tree

// @ use "avl/objects" T
// @ invariant forall k string :: {obj(start, k)} has(start, k) ==> obj(start, k).n >= 0

// @ ensures true
func Walk() {
	start.Set("a", &T{})
	start.Iterate("a", "b", func(k string, v any) bool {
		// @ assert has(start, k)
		// @ assert 0 <= treeRank(start, k) && treeRank(start, k) < size(start)
		return false
	})
}
