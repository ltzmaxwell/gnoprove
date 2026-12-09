// Membership-set model for *bptree.BPTree storing sentinel/nil values used by
// B+ tree address sets (p/nt/addrset/v0, etc.). Opt-in: `use "bptree/set"`.
// oracle/bptree_set runs every assumed clause below on the VM.

// The tree's own state, never looked inside.
predicate BSetTree(t *bptree.BPTree)

// Whether key is currently present in the tree, and how many keys it holds.
pure func inBSet(t *bptree.BPTree, key string) bool
  requires acc(BSetTree(t), wildcard)

pure func bsetSize(t *bptree.BPTree) int
  requires acc(BSetTree(t), wildcard)
  ensures  result >= 0

assume func bptree.NewBPTree32() *bptree.BPTree
  ensures result != nil && acc(BSetTree(result)) && bsetSize(result) == 0
  ensures forall k string :: {inBSet(result, k)} !inBSet(result, k)

assume func (t *bptree.BPTree) Set(key string, value any) bool
  requires t != nil && acc(BSetTree(t))
  ensures  acc(BSetTree(t))
  ensures  inBSet(t, key) && result == old(inBSet(t, key))
  ensures  forall k string :: {inBSet(t, k)} k != key ==> inBSet(t, k) == old(inBSet(t, k))
  ensures  bsetSize(t) == old(bsetSize(t)) + ite(result, 0, 1)

assume func (t *bptree.BPTree) Remove(key string) (any, bool)
  requires t != nil && acc(BSetTree(t))
  ensures  acc(BSetTree(t))
  ensures  !inBSet(t, key) && result1 == old(inBSet(t, key))
  ensures  forall k string :: {inBSet(t, k)} k != key ==> inBSet(t, k) == old(inBSet(t, k))
  ensures  bsetSize(t) == old(bsetSize(t)) - ite(result1, 1, 0)

assume func (t *bptree.BPTree) Has(key string) bool
  requires t != nil && acc(BSetTree(t), 1/4)
  ensures  acc(BSetTree(t), 1/4)
  ensures  result == inBSet(t, key)

assume func (t *bptree.BPTree) Size() int
  requires t != nil && acc(BSetTree(t), 1/4)
  ensures  acc(BSetTree(t), 1/4)
  ensures  result == bsetSize(t)

contract BSetIterCbOffset(t *bptree.BPTree, offset int, count int, key string, value any) bool
  requires true
  ensures  true

contract BSetReverseIterCbOffset(t *bptree.BPTree, offset int, count int, key string, value any) bool
  requires true
  ensures  true

assume func (t *bptree.BPTree) IterateByOffset(offset int, count int, cb bptree.IterCbFn) bool
  requires t != nil && acc(BSetTree(t), 1/2)
  requires cb is BSetIterCbOffset(t, offset, count)
  ensures  acc(BSetTree(t), 1/2)
  ensures  bsetSize(t) == old(bsetSize(t))
  ensures  forall k string :: {inBSet(t, k)} inBSet(t, k) == old(inBSet(t, k))

assume func (t *bptree.BPTree) ReverseIterateByOffset(offset int, count int, cb bptree.IterCbFn) bool
  requires t != nil && acc(BSetTree(t), 1/2)
  requires cb is BSetReverseIterCbOffset(t, offset, count)
  ensures  acc(BSetTree(t), 1/2)
  ensures  bsetSize(t) == old(bsetSize(t))
  ensures  forall k string :: {inBSet(t, k)} inBSet(t, k) == old(inBSet(t, k))
