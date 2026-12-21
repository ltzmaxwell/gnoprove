// A package-level avl.Tree used as a map from a key to any non-nil value.
// `use "avl/pkgmap"` selects it in place of avl/ledger's balance sheet: a
// package variable holding strings, bools or ints has no int64 balance,
// which is what avl/ledger's Set requires. Opaque state, like avl/map.
// avl/map is the same model for a struct's *avl.Tree field; this one names
// a package variable, so it is chosen per package rather than per field.

use "std/address"

// The tree's own state, never looked inside.
predicate Tree(t *avl.Tree)

// The value under a key, nil for a key the tree does not hold. Contracts
// name it through `t.Get(key)`; the translator emits this function for that
// call, because a Viper method is not a term in a specification.
pure func treeStored(t *avl.Tree, key string) any
  requires acc(Tree(t), wildcard)

// Everything below is ASSUMED, not checked: what a proof using this module
// takes on trust about p/nt/avl. oracle/avl_pkgmap runs NewTree, Get, Set,
// Remove and Has on a package-level tree on the VM. treeStored is a model
// function, so no oracle can test it.
assume func avl.NewTree() *avl.Tree
  ensures  acc(Tree(result))
  ensures  forall k string :: {treeStored(result, k)} treeStored(result, k) == nil

assume func (t *avl.Tree) Get(key string) any
  requires acc(Tree(t), 1/4)
  ensures  acc(Tree(t), 1/4)
  ensures  same(result, treeStored(t, key))

// Set takes no nil: a nil stored would be held (Has) yet read back as absent.
assume func (t *avl.Tree) Set(key string, value any) bool
  requires acc(Tree(t))
  requires value != nil
  ensures  acc(Tree(t))
  ensures  same(treeStored(t, key), old(value))
  ensures  forall k string :: {treeStored(t, k)} k != key ==> same(treeStored(t, k), old(treeStored(t, k)))
  ensures  result == (old(treeStored(t, key)) != nil)

assume func (t *avl.Tree) Remove(key string) (any, bool)
  requires acc(Tree(t))
  ensures  acc(Tree(t))
  ensures  treeStored(t, key) == nil
  ensures  forall k string :: {treeStored(t, k)} k != key ==> same(treeStored(t, k), old(treeStored(t, k)))
  ensures  same(result0, old(treeStored(t, key))) && result1 == (old(treeStored(t, key)) != nil)

assume func (t *avl.Tree) Has(key string) bool
  requires acc(Tree(t), 1/4)
  ensures  acc(Tree(t), 1/4)
  ensures  result == (treeStored(t, key) != nil)

assume func (t *avl.Tree) Size() int
  requires acc(Tree(t), 1/4)
  ensures  acc(Tree(t), 1/4)
