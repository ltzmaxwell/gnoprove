package ctxshadow

import "gno.land/p/nt/avl/v0"

// A global named like the walk's start bound must not turn the callback's
// branch on it into a dead one: the VM runs it with the global.
type T struct{ n int }

var ts avl.Tree
var start = "zzz"

// @ use "avl/objects" T
// @ invariant forall k string :: {obj(ts, k)} has(ts, k) ==> obj(ts, k).n >= 0

// @ ensures true
func Panic() {
	ts.Set("a", &T{})
	s := "ab"
	ts.Iterate("a", "b", func(k string, v any) bool {
		if start == "zzz" {
			c := s[100]
			_ = c
		}
		return false
	})
}
