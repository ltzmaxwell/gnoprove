// An avl.Tree used as a map: each key holds one value of any type, and
// countOf is how many keys hold a value equal (Go ==) to v. `use "avl/map" S`
// makes every avl.Tree field of the package's struct S such a map; every
// other tree keeps its own model (avl/ledger, avl/objects). Opaque state.
// Value fields only: a *avl.Tree field is refused, as two pointer fields
// may hold one tree and a bodiless MapTree would not tell them apart.

use "std/address"

// The tree's own state, never looked inside.
predicate MapTree(t *avl.Tree)

// The value under a key, nil for a key the tree does not hold.
// Definitional: no body, pinned by the contracts below.
pure func stored(t *avl.Tree, key string) any
  requires acc(MapTree(t), wildcard)

// The number of keys whose value == v (v nil counts nothing).
// Definitional, like stored; the oracle (oracle/avl_map) runs both on the VM.
pure func countOf(t *avl.Tree, v any) int
  requires acc(MapTree(t), wildcard)
  ensures  result >= 0

// Everything below is ASSUMED, not checked: it is what a proof using this
// module takes on trust about p/nt/avl. oracle/avl_map runs each on the VM.
// Set takes no nil: a nil stored would be held (Has) yet read back as absent.
// No avl.NewTree: avl/ledger declares it, and a map starts as a field.
assume func (t *avl.Tree) Get(key string) any
  nopanic if t != nil
  requires acc(MapTree(t), 1/4)
  ensures  acc(MapTree(t), 1/4)
  ensures  same(result, stored(t, key))

assume func (t *avl.Tree) Set(key string, value any) bool
  nopanic if t != nil
  requires acc(MapTree(t))
  requires value != nil
  ensures  acc(MapTree(t))
  ensures  same(stored(t, key), old(value))
  ensures  forall k string :: {stored(t, k)} k != key ==> same(stored(t, k), old(stored(t, k)))
  ensures  forall v any :: {countOf(t, v)} v != nil ==> countOf(t, v) == old(countOf(t, v)) - ite(same(old(stored(t, key)), v), 1, 0) + ite(same(old(value), v), 1, 0)
  ensures  result == (old(stored(t, key)) != nil)

assume func (t *avl.Tree) Remove(key string) (any, bool)
  nopanic if t != nil
  requires acc(MapTree(t))
  ensures  acc(MapTree(t))
  ensures  stored(t, key) == nil
  ensures  forall k string :: {stored(t, k)} k != key ==> same(stored(t, k), old(stored(t, k)))
  ensures  forall v any :: {countOf(t, v)} v != nil ==> countOf(t, v) == old(countOf(t, v)) - ite(same(old(stored(t, key)), v), 1, 0)
  ensures  same(result0, old(stored(t, key))) && result1 == (old(stored(t, key)) != nil)

assume func (t *avl.Tree) Has(key string) bool
  nopanic if t != nil
  requires acc(MapTree(t), 1/4)
  ensures  acc(MapTree(t), 1/4)
  ensures  result == (stored(t, key) != nil)

// Size promises nothing about its result: the module counts values, not keys.
assume func (t *avl.Tree) Size() int
  nopanic if t != nil
  requires acc(MapTree(t), 1/4)
  ensures  acc(MapTree(t), 1/4)
