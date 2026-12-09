// Membership-set model for *avl.Tree storing sentinel values (such as
// struct{}{}) used by whitelists and address sets (p/demo/gnorkle/agent/v0,
// etc.). Opt-in: `use "avl/set"` replaces the implied integer-ledger model
// (avl/ledger) for this file. oracle/avl_set runs every clause below on the VM.

// The tree's own state, never looked inside.
predicate SetTree(t *avl.Tree)

// Whether key is currently present in the tree, and how many keys it holds.
pure func inSet(t *avl.Tree, key string) bool
  requires acc(SetTree(t), wildcard)

pure func setSize(t *avl.Tree) int
  requires acc(SetTree(t), wildcard)
  ensures  result >= 0

assume func avl.NewTree() *avl.Tree
  ensures result != nil && acc(SetTree(result)) && setSize(result) == 0
  ensures forall k string :: {inSet(result, k)} !inSet(result, k)

assume func (t *avl.Tree) Set(key string, value any) bool
  requires t != nil && acc(SetTree(t))
  ensures  acc(SetTree(t))
  ensures  inSet(t, key) && result == old(inSet(t, key))
  ensures  forall k string :: {inSet(t, k)} k != key ==> inSet(t, k) == old(inSet(t, k))
  ensures  setSize(t) == old(setSize(t)) + ite(result, 0, 1)

assume func (t *avl.Tree) Remove(key string) (any, bool)
  requires t != nil && acc(SetTree(t))
  ensures  acc(SetTree(t))
  ensures  !inSet(t, key) && result1 == old(inSet(t, key))
  ensures  forall k string :: {inSet(t, k)} k != key ==> inSet(t, k) == old(inSet(t, k))
  ensures  setSize(t) == old(setSize(t)) - ite(result1, 1, 0)

assume func (t *avl.Tree) Has(key string) bool
  requires t != nil && acc(SetTree(t), 1/4)
  ensures  acc(SetTree(t), 1/4)
  ensures  result == inSet(t, key)

assume func (t *avl.Tree) Size() int
  requires t != nil && acc(SetTree(t), 1/4)
  ensures  acc(SetTree(t), 1/4)
  ensures  result == setSize(t)

contract SetIterCbOffset(t *avl.Tree, offset int, count int, key string, value any) bool
  requires true
  ensures  true

contract SetReverseIterCbOffset(t *avl.Tree, offset int, count int, key string, value any) bool
  requires true
  ensures  true

assume func (t *avl.Tree) IterateByOffset(offset int, count int, cb avl.IterCbFn) bool
  requires t != nil && acc(SetTree(t), 1/2)
  requires cb is SetIterCbOffset(t, offset, count)
  ensures  acc(SetTree(t), 1/2)
  ensures  setSize(t) == old(setSize(t))
  ensures  forall k string :: {inSet(t, k)} inSet(t, k) == old(inSet(t, k))

assume func (t *avl.Tree) ReverseIterateByOffset(offset int, count int, cb avl.IterCbFn) bool
  requires t != nil && acc(SetTree(t), 1/2)
  requires cb is SetReverseIterCbOffset(t, offset, count)
  ensures  acc(SetTree(t), 1/2)
  ensures  setSize(t) == old(setSize(t))
  ensures  forall k string :: {inSet(t, k)} inSet(t, k) == old(inSet(t, k))
