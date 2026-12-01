// An avl.Tree used as a balance sheet: each key holds a non-negative
// amount, and `sum` is the total over every key. The tree's own state stays
// opaque, so this proves the CLIENT of p/nt/avl and takes the tree itself
// on trust. avl/node is the other half, and closes that gap.

use "std/address"

// The tree's own state. A proof written against this module never looks
// inside it: what it needs is that a balance can be read and that the total
// moves with each write.
predicate Tree(t *avl.Tree)

// The balance under a key, with 0 for a key the tree does not hold, and the
// total of every balance. Definitional: no body, pinned by the contracts.
// bal <= sum and, for two different keys, bal + bal <= sum are ASSUMED (every
// balance is non-negative); oracle/avl checks both on the VM. The pair fact is
// on sum: Viper refuses bal naming itself in its own ensures.
pure func bal(t *avl.Tree, key string) int
  requires acc(Tree(t), wildcard)
  ensures  result >= 0
  ensures  result <= sum(t)

pure func sum(t *avl.Tree) int
  requires acc(Tree(t), wildcard)
  ensures  result >= 0
  ensures  forall a string :: forall b string :: {bal(t, a), bal(t, b)} a != b ==> bal(t, a) + bal(t, b) <= result

// The number of keys and a key's rank (0 is the smallest). Definitional,
// pinned by the contracts; the oracle runs them on the VM.
pure func keyCount(t *avl.Tree) int
  requires acc(Tree(t), wildcard)
  ensures  result >= 0

pure func keyRank(t *avl.Tree, key string) int
  requires acc(Tree(t), wildcard)
  ensures  result >= 0

// What a walk hands its callback at each step: a key of the tree as it was
// when the call started, in the walk's range, with the balance it held. The
// context names (t, the bounds) are supplied by the call.
contract LedgerIterCb(t *avl.Tree, start string, end string, key string, value any) bool
  requires acc(Tree(t), wildcard)
  requires bal(t, key) == value.(int64)
  requires (start == "" || start <= key) && (end == "" || key < end)
  ensures  acc(Tree(t), wildcard)
  ensures  bal(t, key) == value.(int64)

contract LedgerIterCbOffset(t *avl.Tree, offset int, count int, key string, value any) bool
  requires acc(Tree(t), wildcard)
  requires bal(t, key) == value.(int64)
  requires ite(offset < 0, 0, offset) <= keyRank(t, key) && keyRank(t, key) < ite(offset < 0, 0, offset) + count
  ensures  acc(Tree(t), wildcard)
  ensures  bal(t, key) == value.(int64)

// p/nt/avl's descending walk keeps both bounds, so this one is inclusive.
contract LedgerReverseIterCb(t *avl.Tree, start string, end string, key string, value any) bool
  requires acc(Tree(t), wildcard)
  requires bal(t, key) == value.(int64)
  requires (start == "" || start <= key) && (end == "" || key <= end)
  ensures  acc(Tree(t), wildcard)
  ensures  bal(t, key) == value.(int64)

contract LedgerReverseIterCbOffset(t *avl.Tree, offset int, count int, key string, value any) bool
  requires acc(Tree(t), wildcard)
  requires bal(t, key) == value.(int64)
  requires ite(offset < 0, 0, offset) <= keyCount(t) - 1 - keyRank(t, key) && keyCount(t) - 1 - keyRank(t, key) < ite(offset < 0, 0, offset) + count
  ensures  acc(Tree(t), wildcard)
  ensures  bal(t, key) == value.(int64)

// Everything below is ASSUMED, not checked: it is what a proof using this
// module takes on trust about p/nt/avl. A zero may be stored (Set allows
// it, and grc20 does it), so Get of a zero balance can return int64(0).
// A new tree is the caller's and empty.
assume func avl.NewTree() *avl.Tree
  nopanic
  ensures  result != nil
  ensures  acc(Tree(result))
  ensures  sum(result) == 0 && keyCount(result) == 0
  ensures  forall k string :: {bal(result, k)} bal(result, k) == 0

assume func (t *avl.Tree) Get(key string) any
  nopanic if t != nil
  requires acc(Tree(t), 1/4)
  ensures  acc(Tree(t), 1/4)
  ensures  result == nil ==> bal(t, key) == 0
  ensures  result != nil ==> result == any(int64(bal(t, key)))

assume func (t *avl.Tree) Set(key string, value any) bool
  nopanic if t != nil
  requires acc(Tree(t))
  requires value.(int64) >= 0
  ensures  acc(Tree(t))
  ensures  bal(t, key) == old(value.(int64))
  ensures  forall k string :: {bal(t, k)} k != key ==> bal(t, k) == old(bal(t, k))
  ensures  sum(t) == old(sum(t)) - old(bal(t, key)) + old(value.(int64))

assume func (t *avl.Tree) Remove(key string) (any, bool)
  nopanic if t != nil
  requires acc(Tree(t))
  ensures  acc(Tree(t))
  ensures  bal(t, key) == 0
  ensures  forall k string :: {bal(t, k)} k != key ==> bal(t, k) == old(bal(t, k))
  ensures  sum(t) == old(sum(t)) - old(bal(t, key))

// The read methods take a read share and give it back; they promise nothing
// about their result (Has of a stored zero is true, so bal cannot pin it).
assume func (t *avl.Tree) Has(key string) bool
  nopanic if t != nil
  requires acc(Tree(t), 1/4)
  ensures  acc(Tree(t), 1/4)

assume func (t *avl.Tree) Size() int
  nopanic if t != nil
  requires acc(Tree(t), 1/4)
  ensures  acc(Tree(t), 1/4)

assume func (t *avl.Tree) GetByIndex(index int) (string, any)
  requires acc(Tree(t), 1/4)
  ensures  acc(Tree(t), 1/4)

// The walks. The tree is unchanged (the callback may not write it).
assume func (t *avl.Tree) Iterate(start string, end string, cb avl.IterCbFn) bool
  requires acc(Tree(t), 1/2)
  requires cb is LedgerIterCb(t, start, end)
  ensures  acc(Tree(t), 1/2)
  ensures  keyCount(t) == old(keyCount(t))
  ensures  forall k string :: {bal(t, k)} bal(t, k) == old(bal(t, k))

assume func (t *avl.Tree) ReverseIterate(start string, end string, cb avl.IterCbFn) bool
  requires acc(Tree(t), 1/2)
  requires cb is LedgerReverseIterCb(t, start, end)
  ensures  acc(Tree(t), 1/2)
  ensures  keyCount(t) == old(keyCount(t))
  ensures  forall k string :: {bal(t, k)} bal(t, k) == old(bal(t, k))

assume func (t *avl.Tree) IterateByOffset(offset int, count int, cb avl.IterCbFn) bool
  requires acc(Tree(t), 1/2)
  requires cb is LedgerIterCbOffset(t, offset, count)
  ensures  acc(Tree(t), 1/2)
  ensures  keyCount(t) == old(keyCount(t))
  ensures  forall k string :: {bal(t, k)} bal(t, k) == old(bal(t, k))

assume func (t *avl.Tree) ReverseIterateByOffset(offset int, count int, cb avl.IterCbFn) bool
  requires acc(Tree(t), 1/2)
  requires cb is LedgerReverseIterCbOffset(t, offset, count)
  ensures  acc(Tree(t), 1/2)
  ensures  keyCount(t) == old(keyCount(t))
  ensures  forall k string :: {bal(t, k)} bal(t, k) == old(bal(t, k))
