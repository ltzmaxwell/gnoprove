// A tree of *T objects: an exported entry receiving a *T is proved for
// both cases -- the tree holds it, or it is the caller's own -- so storing
// one's own fresh object verifies, and an invariant's bound k is renamed
// beside an entry's parameter k.
package objects

import "gno.land/p/nt/avl/v0"

// @ use "avl/objects" T

// @ invariant forall k string :: {obj(objs, k)} has(objs, k) ==> obj(objs, k).id == k

var objs avl.Tree

type T struct {
	id string
	n  int
}

func Register(r *T) {
	objs.Set(r.id, r)
}

func (r *T) Bump() {
	if r.n < 1000 {
		r.n = r.n + 1
	}
}

func Lookup(k string) bool {
	return objs.Has(k)
}

func New(id string) *T {
	o := &T{id: id}
	Register(o)
	o.Bump()
	return o
}
