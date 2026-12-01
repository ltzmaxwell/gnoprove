package vf

import "gno.land/p/nt/avl/v0"

// @ use "avl/map" L
type L struct {
	owners avl.Tree
}

var tr avl.Tree

// The address of a value tree field or package variable is never nil.
// @ requires reads(l.owners) && reads(MapTree(l.owners))
// @ ensures  reads(l.owners) && reads(MapTree(l.owners))
// @ nopanic
func Owner(l *L, k string) bool {
	return l.owners.Get(k) != nil || l.owners.Has(k)
}

// @ requires reads(Tree(tr))
// @ ensures  reads(Tree(tr))
// @ nopanic
func G() bool { return tr.Has("k") }
