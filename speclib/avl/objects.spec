// An avl.Tree whose values are *T objects, selected by `use "avl/objects" T`
// with the value type named. The tree's own state stays opaque: has, obj,
// keyOf and size are definitional, pinned by the contracts below.
//
// T may be another package's type, `use "avl/objects" grc20.Token`. That
// package owns its fields, so Mem_T carries nothing for it: identity, keyOf
// and the walks are all this module says, and a method call through such a
// pointer is a fresh unknown every time.
//
// The objects' permission is not in this module. gnoprove gives every
// function that reaches a tree named in obj/has/keyOf the carried term:
// TreeOf_T(t), `has(t, k) ==> obj(t, k) != nil && keyOf(t, obj(t, k)) == k`,
// and Mem_T(obj(t, k)) for every held key, where Mem_T is T's fields (a
// pointer field into another package is ours; its target is not). The tree operations
// move no object permission, so the accounting is the method's own: an
// object stored under two keys, or stored without its fields, fails at
// the method's exit. The VM allows one pointer under two keys; it is the
// keyOf clause at that exit, not p/nt/avl, that excludes it.

// The tree's own state, never looked inside.
predicate TreeOf_T(t *avl.Tree)

// Whether the tree holds key, and the object under it (nil when it holds
// none). An object it returns is a *T, which is true on the VM because
// gnoprove refuses a Set on such a tree of anything not statically a *T.
pure func has(t *avl.Tree, key string) bool
  requires acc(TreeOf_T(t), wildcard)

pure func obj(t *avl.Tree, key string) *T
  requires acc(TreeOf_T(t), wildcard)
  ensures  !has(t, key) ==> result == nil
  ensures  result != nil ==> isT_T(result)

// The key a held object sits under: the inverse of obj over has, which the
// carried term keeps and Set re-establishes for the object it stores.
pure func keyOf(t *avl.Tree, o *T) string
  requires acc(TreeOf_T(t), wildcard)

pure func size(t *avl.Tree) int
  requires acc(TreeOf_T(t), wildcard)
  ensures  result >= 0

// The rank a key is visited at: 0 is the smallest held key. Definitional,
// like has and obj; the oracle runs it on the VM.
pure func treeRank(t *avl.Tree, key string) int
  requires acc(TreeOf_T(t), wildcard)
  ensures  result >= 0
  ensures  has(t, key) ==> result < size(t)

// What a walk hands its callback at each step: a key of the tree as it was
// when the call started (writes are refused, so it cannot change), in the
// walk's range, with the object it held. The context names (t, the bounds)
// are supplied by the call; the callback literal is lifted with them.
contract ObjectsIterCb(t *avl.Tree, start string, end string, key string, value any) bool
  requires acc(TreeOf_T(t), 1/2)
  requires has(t, key) && obj(t, key) == value && isT_T(value)
  requires (start == "" || start <= key) && (end == "" || key < end)
  ensures  acc(TreeOf_T(t), 1/2)
  ensures  has(t, key) && obj(t, key) == value

contract ObjectsIterCbOffset(t *avl.Tree, offset int, count int, key string, value any) bool
  requires acc(TreeOf_T(t), 1/2)
  requires has(t, key) && obj(t, key) == value && isT_T(value)
  requires ite(offset < 0, 0, offset) <= treeRank(t, key) && treeRank(t, key) < ite(offset < 0, 0, offset) + count
  ensures  acc(TreeOf_T(t), 1/2)
  ensures  has(t, key) && obj(t, key) == value

// p/nt/avl's descending walk keeps both bounds, so this one is inclusive.
contract ObjectsReverseIterCb(t *avl.Tree, start string, end string, key string, value any) bool
  requires acc(TreeOf_T(t), 1/2)
  requires has(t, key) && obj(t, key) == value && isT_T(value)
  requires (start == "" || start <= key) && (end == "" || key <= end)
  ensures  acc(TreeOf_T(t), 1/2)
  ensures  has(t, key) && obj(t, key) == value

contract ObjectsReverseIterCbOffset(t *avl.Tree, offset int, count int, key string, value any) bool
  requires acc(TreeOf_T(t), 1/2)
  requires has(t, key) && obj(t, key) == value && isT_T(value)
  requires ite(offset < 0, 0, offset) <= size(t) - 1 - treeRank(t, key) && size(t) - 1 - treeRank(t, key) < ite(offset < 0, 0, offset) + count
  ensures  acc(TreeOf_T(t), 1/2)
  ensures  has(t, key) && obj(t, key) == value

// Everything below is ASSUMED, not checked: it is what a proof using this
// module takes on trust about p/nt/avl. oracle/avl_objects runs each on the VM.
assume func (t *avl.Tree) Set(key string, value any) bool
  requires acc(TreeOf_T(t))
  requires value != nil
  ensures  acc(TreeOf_T(t))
  ensures  has(t, key) && obj(t, key) == value && keyOf(t, value) == key
  ensures  forall k string :: {obj(t, k)} k != key ==> has(t, k) == old(has(t, k)) && obj(t, k) == old(obj(t, k))
  ensures  forall k string :: {obj(t, k)} k != key && has(t, k) && obj(t, k) != value ==> keyOf(t, obj(t, k)) == old(keyOf(t, obj(t, k)))
  ensures  result == old(has(t, key))
  ensures  size(t) == old(size(t)) + ite(old(has(t, key)), 0, 1)

// Get moves no permission: the object it returns is already the caller's,
// through the carried term, and a write to it is checked at the exit.
assume func (t *avl.Tree) Get(key string) any
  requires acc(TreeOf_T(t), 1/4)
  ensures  acc(TreeOf_T(t), 1/4)
  ensures  result == obj(t, key)

assume func (t *avl.Tree) Remove(key string) (any, bool)
  requires acc(TreeOf_T(t))
  ensures  acc(TreeOf_T(t))
  ensures  !has(t, key)
  ensures  forall k string :: {obj(t, k)} k != key ==> has(t, k) == old(has(t, k)) && obj(t, k) == old(obj(t, k))
  ensures  forall k string :: {obj(t, k)} k != key && has(t, k) ==> keyOf(t, obj(t, k)) == old(keyOf(t, obj(t, k)))
  ensures  result1 == old(has(t, key)) && result0 == old(obj(t, key))
  ensures  size(t) == old(size(t)) - ite(old(has(t, key)), 1, 0)

assume func (t *avl.Tree) Has(key string) bool
  requires acc(TreeOf_T(t), 1/4)
  ensures  acc(TreeOf_T(t), 1/4)
  ensures  result == has(t, key)

assume func (t *avl.Tree) Size() int
  requires acc(TreeOf_T(t), 1/4)
  ensures  acc(TreeOf_T(t), 1/4)
  ensures  result == size(t)

// The walks. The tree is unchanged (the callback may not write it), and
// every key the callback is handed is held, in range, with its object.
assume func (t *avl.Tree) Iterate(start string, end string, cb avl.IterCbFn) bool
  requires acc(TreeOf_T(t), 1/2)
  requires cb is ObjectsIterCb(t, start, end)
  ensures  acc(TreeOf_T(t), 1/2)
  ensures  size(t) == old(size(t))
  ensures  forall k string :: {obj(t, k)} has(t, k) == old(has(t, k)) && obj(t, k) == old(obj(t, k))
  ensures  forall k string :: {obj(t, k)} has(t, k) ==> keyOf(t, obj(t, k)) == old(keyOf(t, obj(t, k)))

assume func (t *avl.Tree) ReverseIterate(start string, end string, cb avl.IterCbFn) bool
  requires acc(TreeOf_T(t), 1/2)
  requires cb is ObjectsReverseIterCb(t, start, end)
  ensures  acc(TreeOf_T(t), 1/2)
  ensures  size(t) == old(size(t))
  ensures  forall k string :: {obj(t, k)} has(t, k) == old(has(t, k)) && obj(t, k) == old(obj(t, k))
  ensures  forall k string :: {obj(t, k)} has(t, k) ==> keyOf(t, obj(t, k)) == old(keyOf(t, obj(t, k)))

assume func (t *avl.Tree) IterateByOffset(offset int, count int, cb avl.IterCbFn) bool
  requires acc(TreeOf_T(t), 1/2)
  requires cb is ObjectsIterCbOffset(t, offset, count)
  ensures  acc(TreeOf_T(t), 1/2)
  ensures  size(t) == old(size(t))
  ensures  forall k string :: {obj(t, k)} has(t, k) == old(has(t, k)) && obj(t, k) == old(obj(t, k))
  ensures  forall k string :: {obj(t, k)} has(t, k) ==> keyOf(t, obj(t, k)) == old(keyOf(t, obj(t, k)))

assume func (t *avl.Tree) ReverseIterateByOffset(offset int, count int, cb avl.IterCbFn) bool
  requires acc(TreeOf_T(t), 1/2)
  requires cb is ObjectsReverseIterCbOffset(t, offset, count)
  ensures  acc(TreeOf_T(t), 1/2)
  ensures  size(t) == old(size(t))
  ensures  forall k string :: {obj(t, k)} has(t, k) == old(has(t, k)) && obj(t, k) == old(obj(t, k))
  ensures  forall k string :: {obj(t, k)} has(t, k) ==> keyOf(t, obj(t, k)) == old(keyOf(t, obj(t, k)))
