package vptr

import "gno.land/p/nt/avl/v0"

// @ use "avl/map" L
type L struct {
	owners *avl.Tree
}

// A *avl.Tree field holds MapTree yet may be nil (L{}): the condition fails.
// @ requires reads(l.owners) && reads(MapTree(l.owners))
// @ ensures  reads(l.owners) && reads(MapTree(l.owners))
// @ nopanic
func Owner(l *L, k string) bool {
	return l.owners.Has(k)
}
