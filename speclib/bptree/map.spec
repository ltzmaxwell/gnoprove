// A p/nt/bptree tree held by a package-level pointer, used as a map: each key
// holds one value of any type. bstored is the value under a key (nil when
// absent); bkeyOf is the key a value was last stored under, which a realm uses
// to say its records are distinct (one key each). Opaque state, like avl/map;
// oracle/bptree_map runs every assumed clause below on the VM.

// The tree's own state, never looked inside.
predicate BTree(t *bptree.BPTree)

// The value under a key, nil for a key the tree does not hold.
pure func bstored(t *bptree.BPTree, key string) any
  requires acc(BTree(t), wildcard)

// The key v was last stored under. Definitional: Set pins it for the value it
// stores and keeps it for every other value; Remove keeps it for all.
pure func bkeyOf(t *bptree.BPTree, v any) string
  requires acc(BTree(t), wildcard)

// Everything below is ASSUMED, not checked: it is what a proof using this
// module takes on trust about p/nt/bptree. Set takes no nil: a nil stored
// would be held (Has) yet read back as absent (Get).
// A new tree is a fresh object: its fanout field, 32 and never written again
// (Set writes it only when 0), is the caller's alone, which tells it apart.
assume func bptree.NewBPTree32() *bptree.BPTree
  ensures  acc(BTree(result)) && acc(result.fanout) && result.fanout == 32
  ensures  forall k string :: {bstored(result, k)} bstored(result, k) == nil

assume pure func (t *bptree.BPTree) Get(key string) any
  requires acc(BTree(t), wildcard)
  ensures  same(result, bstored(t, key))

assume func (t *bptree.BPTree) Set(key string, value any) bool
  requires acc(BTree(t))
  requires value != nil
  ensures  acc(BTree(t))
  ensures  same(bstored(t, key), value) && bkeyOf(t, value) == key
  ensures  forall k string :: {bstored(t, k)} k != key ==> same(bstored(t, k), old(bstored(t, k)))
  ensures  forall v any :: {bkeyOf(t, v)} !same(v, value) ==> bkeyOf(t, v) == old(bkeyOf(t, v))
  ensures  result == (old(bstored(t, key)) != nil)

assume func (t *bptree.BPTree) Remove(key string) (any, bool)
  requires acc(BTree(t))
  ensures  acc(BTree(t))
  ensures  bstored(t, key) == nil
  ensures  forall k string :: {bstored(t, k)} k != key ==> same(bstored(t, k), old(bstored(t, k)))
  ensures  forall v any :: {bkeyOf(t, v)} bkeyOf(t, v) == old(bkeyOf(t, v))
  ensures  same(result0, old(bstored(t, key))) && result1 == (old(bstored(t, key)) != nil)

assume pure func (t *bptree.BPTree) Has(key string) bool
  requires acc(BTree(t), wildcard)
  ensures  result == (bstored(t, key) != nil)

// Size promises nothing about its result: the module names values, not a count.
assume pure func (t *bptree.BPTree) Size() int
  requires acc(BTree(t), wildcard)
