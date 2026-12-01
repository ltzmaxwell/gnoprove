package iter

import "gno.land/p/nt/avl/v0"

// A tree of objects, walked in every shape: the callback's contract is what
// each assertion below rests on. The model states the range and the value
// fact for each key, not how many times the callback runs.
type T struct{ n int }

var t avl.Tree

// @ use "avl/objects" T
// @ invariant forall k string :: {obj(t, k)} has(t, k) ==> obj(t, k).n >= 0

// @ ensures true
func Full() {
	t.Iterate("", "", func(k string, v any) bool {
		// @ assert has(t, k)
		// @ assert 0 <= treeRank(t, k) && treeRank(t, k) < size(t)
		return false
	})
}

// @ ensures true
func Bounded() {
	t.Iterate("aa", "zz", func(k string, v any) bool {
		// @ assert "aa" <= k
		// @ assert k < "zz"
		return false
	})
}

// @ ensures true
func Reverse() {
	t.ReverseIterate("aa", "zz", func(k string, v any) bool {
		// @ assert "aa" <= k
		// @ assert k <= "zz"
		// @ assert 0 <= treeRank(t, k) && treeRank(t, k) < size(t)
		return false
	})
}

// @ ensures true
func Offset() {
	t.IterateByOffset(0, 5, func(k string, v any) bool {
		// @ assert 0 <= treeRank(t, k) && treeRank(t, k) < 0 + 5
		return false
	})
}

// @ ensures true
func ReverseOffset() {
	t.ReverseIterateByOffset(0, 5, func(k string, v any) bool {
		// @ assert 0 <= size(t) - 1 - treeRank(t, k) && size(t) - 1 - treeRank(t, k) < 0 + 5
		return false
	})
}

// p/nt/avl clamps a negative offset to 0, so the walk opens at rank 0.
// @ ensures true
func NegativeOffset() {
	t.IterateByOffset(-100, 2, func(k string, v any) bool {
		// @ assert 0 <= treeRank(t, k) && treeRank(t, k) < 2
		return false
	})
	t.ReverseIterateByOffset(-100, 2, func(k string, v any) bool {
		// @ assert 0 <= size(t) - 1 - treeRank(t, k) && size(t) - 1 - treeRank(t, k) < 2
		return false
	})
}
