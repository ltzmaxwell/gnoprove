package inferheld

// A *T of a type a tree holds gets its fields from the tree: an entry's
// held-or-own split, or a contract naming the tree. This one does neither,
// and acc(p.n) would count the field twice, so it is refused by name.

import "gno.land/p/nt/avl/v0"

// @ use "avl/objects" T

var objs avl.Tree

type T struct {
	id string
	n  int
}

// @ ensures res0 == has(objs, k)
func Lookup(k string) bool {
	return objs.Has(k)
}

// @ ensures p.n == old(p.n) + 1
func inferHeld(p *T) { p.n++ }
