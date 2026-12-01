package book

import "gno.land/p/nt/avl/v0"

// A value receiver copies Book, and the copy shares its tree. That is sound
// only because Get takes a fractional share, so it cannot write the tree.
type Book struct {
	count int
	tree  avl.Tree
}

// @ use "avl/ledger"

// @ requires acc(Tree(b.tree), 1/2)
// @ ensures  acc(Tree(b.tree), 1/2)
// @ ensures  res0 == bal(b.tree, key)
func (b Book) lookup(key string) int64 {
	v := b.tree.Get(key)
	if v == nil {
		return 0
	}
	return v.(int64)
}

// @ requires acc(bp.count) && acc(bp.tree, 1/4) && acc(Tree(bp.tree), 1/2)
// @ ensures  acc(bp.count) && acc(bp.tree, 1/4) && acc(Tree(bp.tree), 1/2)
// @ ensures  res0 == bal(bp.tree, key)
func viaPointer(bp *Book, key string) int64 {
	return bp.lookup(key)
}
