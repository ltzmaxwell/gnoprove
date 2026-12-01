// A *T an exported entry receives may be nil: it owns nothing then, and a
// field access through it panics, so the path ends there. A nil check is
// real: IsNil is proved to say exactly whether its receiver is nil.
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

// The write to count happens; on a nil r the access after it panics.
// @ nopanic
func (r *T) Inc() {
	count++
	r.n++
}

func Touch(p *T) {
	if p != nil {
		p.n++
	}
}

// @ ensures res0 == (r == nil)
func (r *T) IsNil() bool {
	return r == nil
}
