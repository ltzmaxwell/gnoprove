// A nil receiver reaches the panic through `r == nil ||`: the held-param nil
// cut must sit under the guard, or it would hide that path (T293 C2).
package nilrecv

import "gno.land/p/nt/avl/v0"

// @ use "avl/objects" T

// @ invariant forall k string :: {obj(objs, k)} has(objs, k) ==> obj(objs, k).id == k

var (
	objs  avl.Tree
	count int
)

type T struct {
	id string
	n  int
}

// @ nopanic if true
func (r *T) Check() int {
	count++
	if r == nil || r.n == 0 {
		panic("bad")
	}
	return r.n
}
