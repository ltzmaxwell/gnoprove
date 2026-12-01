// A package-level tree under a realm invariant: the globals clause carries
// the tree's predicate, whole in Add (it calls Set) and a half in Balance,
// so the invariant can name sum(t) with no permission written by hand.
// @ invariant sum(t) == total
package treeinv

import "gno.land/p/nt/avl/v0"

// @ use "avl/ledger"

var (
	t     = avl.NewTree()
	total int64
)

// @ requires n >= 0 && total+n <= 9223372036854775807
// @ requires bal(t, key)+n <= 9223372036854775807
// @ ensures  bal(t, key) == old(bal(t, key))+n
func Add(key string, n int64) {
	cur := int64(0)
	if v := t.Get(key); v != nil {
		cur = v.(int64)
	}
	t.Set(key, cur+n)
	total += n
}

// @ ensures res0 == bal(t, key)
func Balance(key string) int64 {
	if v := t.Get(key); v != nil {
		return v.(int64)
	}
	return 0
}
