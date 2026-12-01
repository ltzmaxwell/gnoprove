package x

// A struct field, and a package-level variable, holding an avl.Tree by
// value. The tree has pointer methods, so each is its own object here, and
// a value copy of what holds it is refused rather than aliased.

import "gno.land/p/nt/avl/v0"

// @ use "avl/ledger"

type Board struct {
	id      int
	threads avl.Tree
}

var registry avl.Tree

// @ ensures acc(res0.id) && acc(res0.threads)
// @ ensures res0.id == id
func newBoard(id int) *Board {
	return &Board{id: id, threads: avl.Tree{}}
}

// The zero value of the field is a tree of its own, not nil.
// @ ensures acc(res0.id) && acc(res0.threads) && res0.threads != nil
func emptyBoard() *Board {
	return &Board{}
}

// @ requires acc(b.threads, 1/2) && acc(Tree(b.threads)) && v >= 0
// @ ensures  acc(b.threads, 1/2) && acc(Tree(b.threads))
// @ ensures  bal(b.threads, k) == v
func (b *Board) add(k string, v int64) {
	b.threads.Set(k, v)
}

// @ requires acc(b.threads, 1/2) && acc(Tree(b.threads), 1/2)
// @ ensures  acc(b.threads, 1/2) && acc(Tree(b.threads), 1/2)
// @ ensures  res0 == bal(b.threads, k)
func (b *Board) get(k string) int64 {
	v := b.threads.Get(k)
	if v == nil {
		return 0
	}
	return v.(int64)
}

// Holding the field whole keeps it fixed across the two calls.
// @ requires acc(b.threads) && acc(Tree(b.threads)) && v >= 0
// @ ensures  acc(b.threads) && acc(Tree(b.threads))
// @ ensures  res0 == v
func (b *Board) put(k string, v int64) int64 {
	b.add(k, v)
	return b.get(k)
}

// Reads need a share of the tree since Has and Size take one.
// @ requires acc(b.threads, 1/2) && acc(Tree(b.threads), 1/4)
// @ ensures  acc(b.threads, 1/2) && acc(Tree(b.threads), 1/4)
func (b *Board) count(k string) int {
	if !b.threads.Has(k) {
		return 0
	}
	return b.threads.Size()
}

// @ requires acc(Tree(registry))
// @ ensures  acc(Tree(registry))
// @ ensures  bal(registry, k) == 1
func Register(k string) {
	if registry.Has(k) {
		registry.Set(k, int64(1))
		return
	}
	registry.Set(k, int64(1))
}
