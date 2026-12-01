// The memory of an AVL node and everything below it, as one recursive
// predicate, with the two accessors every contract on a node is written in.
//
// This is for proving p/nt/avl ITSELF: it names `Node`, so the package that
// uses it is the one declaring that type. A package that only stores values
// in a tree wants avl/ledger, which keeps the tree opaque.

method memToSkew(node: Ref)
  requires node != null && acc(Mem(node))
  ensures node != null && acc(MemS(node))
  ensures (node != null ==> HS(node) == old(H(node)) && SS(node) == old(S(node)))
  ensures (node != null ==> (HS(node) > 0 ==> BalS(node) == old(Bal(node))))
  ensures (node != null ==> sortedS(node) == old(sorted(node)))
  ensures (node != null ==> minKeyS(node) == old(minKey(node)) && maxKeyS(node) == old(maxKey(node)))
  ensures (node != null ==> noNilS(node) == old(noNil(node)))
  ensures (forall k: Seq[Int] :: {inTreeS(node, k)} inTreeS(node, k) == old(inTree(node, k)))
  ensures (forall k: Seq[Int] :: {valueAtS(node, k)} valueAtS(node, k) == old(valueAt(node, k)))
decreases
{
  unfold acc(Mem(node))
  fold acc(MemS(node))
}

method skewToMem(node: Ref)
  requires node != null && acc(MemS(node))
  requires (HS(node) > 0 ==> -(1) <= BalS(node) && BalS(node) <= 1)
  ensures node != null && acc(Mem(node))
  ensures (node != null ==> H(node) == old(HS(node)) && S(node) == old(SS(node)))
  ensures (node != null ==> sorted(node) == old(sortedS(node)))
  ensures (node != null ==> minKey(node) == old(minKeyS(node)) && maxKey(node) == old(maxKeyS(node)))
  ensures (node != null ==> noNil(node) == old(noNilS(node)))
  ensures (forall k: Seq[Int] :: {inTree(node, k)} inTree(node, k) == old(inTreeS(node, k)))
  ensures (forall k: Seq[Int] :: {valueAt(node, k)} valueAt(node, k) == old(valueAtS(node, k)))
decreases
{
  unfold acc(MemS(node))
  fold acc(Mem(node))
}

// A Mem tree of height h has at least 2^(h/2) leaves: the smaller child is
// at most one level below the taller, so two levels double the count. The
// height bound is derived, not required.
method heightFits(node: Ref)
  requires acc(Mem(node), 1/4)
  ensures acc(Mem(node), 1/4) && pow2(H(node)) <= S(node)
  ensures H(node) == old(H(node)) && S(node) == old(S(node))
  ensures sorted(node) == old(sorted(node))
  ensures minKey(node) == old(minKey(node)) && maxKey(node) == old(maxKey(node))
  ensures noNil(node) == old(noNil(node))
decreases H(node)
{
  unfold acc(Mem(node), 1/4)
  if (node.Node_height > 1) {
    assert H(node.Node_leftNode) < node.Node_height && H(node.Node_rightNode) < node.Node_height
    heightFits(node.Node_leftNode)
    heightFits(node.Node_rightNode)
    assert maxH(node.Node_leftNode, node.Node_rightNode) == node.Node_height - 1
    assert minH(node.Node_leftNode, node.Node_rightNode) >= node.Node_height - 2
    assert pow2Up(node.Node_height - 2)
    assert powStep(node.Node_height)
    assert pow2(node.Node_height) <= node.Node_size
  }
  fold acc(Mem(node), 1/4)
}

predicate Mem(n *Node) {
  acc(n.key) && acc(n.value) && acc(n.height) && acc(n.size) &&
  acc(n.leftNode) && acc(n.rightNode) &&
  0 <= n.height && 1 <= n.size && n.size <= MaxSize() &&
  (n.height == 0 ==> n.size == 1) &&
  (n.height > 0 ==> n.leftNode != nil && n.rightNode != nil &&
                    acc(Mem(n.leftNode)) && acc(Mem(n.rightNode)) &&
                    H(n.leftNode) < n.height && H(n.rightNode) < n.height &&
                    n.height == maxH(n.leftNode, n.rightNode) + 1 &&
                    -1 <= H(n.leftNode) - H(n.rightNode) &&
                    H(n.leftNode) - H(n.rightNode) <= 1 &&
                    n.size == S(n.leftNode) + S(n.rightNode))
}

// Mem with the balance gap opened to two: the shape a rotation leaves
// behind while its parent is one step from rebalancing. Children are
// full Mem, so only the top node is skewed.
predicate MemS(n *Node) {
  acc(n.key) && acc(n.value) && acc(n.height) && acc(n.size) &&
  acc(n.leftNode) && acc(n.rightNode) &&
  0 <= n.height && 1 <= n.size && n.size <= MaxSize() &&
  (n.height == 0 ==> n.size == 1) &&
  (n.height > 0 ==> n.leftNode != nil && n.rightNode != nil &&
                    acc(Mem(n.leftNode)) && acc(Mem(n.rightNode)) &&
                    H(n.leftNode) < n.height && H(n.rightNode) < n.height &&
                    n.height == maxH(n.leftNode, n.rightNode) + 1 &&
                    -2 <= H(n.leftNode) - H(n.rightNode) &&
                    H(n.leftNode) - H(n.rightNode) <= 2 &&
                    n.size == S(n.leftNode) + S(n.rightNode))
}

// The largest size a node may store: two child sizes sum below this
// without wrapping Gno's int.
pure func MaxSize() int
  ensures result == 4611686018427387903
  decreases
{ 4611686018427387903 }

// The tallest a node may be and still have room for one more level in an
// int8 height without wrapping.
pure func HCap() int
  ensures result == 124
  decreases
{ 124 }

pure func S(n *Node) int
  requires acc(Mem(n), wildcard)
  ensures result >= 1
  ensures result <= MaxSize()
  ensures result == (unfolding acc(Mem(n), wildcard) in n.size)
  decreases
{ unfolding acc(Mem(n), wildcard) in n.size }

pure func maxH(a *Node, b *Node) int
  requires acc(Mem(a), wildcard) && acc(Mem(b), wildcard)
  ensures result >= 0
  ensures result >= H(a) && result >= H(b)
  ensures result == H(a) || result == H(b)
  decreases
{ ite(H(a) > H(b), H(a), H(b)) }

pure func minH(a *Node, b *Node) int
  requires acc(Mem(a), wildcard) && acc(Mem(b), wildcard)
  ensures result >= 0
  ensures result <= H(a) && result <= H(b)
  ensures result == H(a) || result == H(b)
  decreases
{ ite(H(a) > H(b), H(b), H(a)) }

pure func H(n *Node) int
  requires acc(Mem(n), wildcard)
  ensures result >= 0
  ensures result == (unfolding acc(Mem(n), wildcard) in n.height)
  decreases
{ unfolding acc(Mem(n), wildcard) in n.height }

pure func HS(n *Node) int
  requires acc(MemS(n), wildcard)
  ensures result >= 0
  decreases
{ unfolding acc(MemS(n), wildcard) in n.height }

pure func SS(n *Node) int
  requires acc(MemS(n), wildcard)
  ensures result >= 1
  ensures result <= MaxSize()
  decreases
{ unfolding acc(MemS(n), wildcard) in n.size }

pure func BalS(n *Node) int
  requires acc(MemS(n), wildcard) && HS(n) > 0
  ensures result == (unfolding acc(MemS(n), wildcard) in H(n.leftNode)) - (unfolding acc(MemS(n), wildcard) in H(n.rightNode))
  ensures -2 <= result && result <= 2
  decreases HS(n)
{ (unfolding acc(MemS(n), wildcard) in H(n.leftNode)) - (unfolding acc(MemS(n), wildcard) in H(n.rightNode)) }

pure func Bal(n *Node) int
  requires acc(Mem(n), wildcard) && H(n) > 0
  ensures result == (unfolding acc(Mem(n), wildcard) in H(n.leftNode)) - (unfolding acc(Mem(n), wildcard) in H(n.rightNode))
  ensures -1 <= result && result <= 1
  decreases H(n)
{ (unfolding acc(Mem(n), wildcard) in H(n.leftNode)) - (unfolding acc(Mem(n), wildcard) in H(n.rightNode)) }

// A tree is a node or nothing. The zero Tree is an empty tree, which is
// why the nil case is part of the predicate rather than excluded by it.
predicate TreeMem(t *Tree) {
  acc(t.node) && (t.node != nil ==> acc(Mem(t.node)))
}

// Field accessors for frames: a contract can say unchanged(NodeKey(n)) where a raw
// field read would need a permission the contract has not opened.
pure func NodeKey(n *Node) string
  requires acc(Mem(n), wildcard)
  decreases
{ unfolding acc(Mem(n), wildcard) in n.key }

pure func NodeLeft(n *Node) *Node
  requires acc(Mem(n), wildcard)
  decreases
{ unfolding acc(Mem(n), wildcard) in n.leftNode }

pure func NodeRight(n *Node) *Node
  requires acc(Mem(n), wildcard)
  decreases
{ unfolding acc(Mem(n), wildcard) in n.rightNode }

pure func NodeKeyS(n *Node) string
  requires acc(MemS(n), wildcard)
  decreases
{ unfolding acc(MemS(n), wildcard) in n.key }

pure func NodeLeftS(n *Node) *Node
  requires acc(MemS(n), wildcard)
  decreases
{ unfolding acc(MemS(n), wildcard) in n.leftNode }

pure func NodeRightS(n *Node) *Node
  requires acc(MemS(n), wildcard)
  decreases
{ unfolding acc(MemS(n), wildcard) in n.rightNode }

// The contents of a node's subtree by key. Values live in leaves (height 0);
// an inner node's key is the least key of its right subtree.
pure func inTree(n *Node, k string) bool
  requires n != nil ==> acc(Mem(n), wildcard)
  decreases ite(n == nil, 0, H(n))
{ ite(n == nil, false, inTreeStep(n, k)) }

pure func inTreeStep(n *Node, k string) bool
  requires acc(Mem(n), wildcard)
  decreases H(n)
{ unfolding acc(Mem(n), wildcard) in ite(n.height == 0, n.key == k, inTreeStep(n.leftNode, k) || inTreeStep(n.rightNode, k)) }

// The value stored under k, read the way Get reads it.
pure func valueAt(n *Node, k string) any
  requires n != nil ==> acc(Mem(n), wildcard)
  ensures !inTree(n, k) ==> result == nil
  decreases ite(n == nil, 0, H(n))
{ ite(n == nil, nil, valueAtStep(n, k)) }

pure func valueAtStep(n *Node, k string) any
  requires acc(Mem(n), wildcard)
  ensures !inTreeStep(n, k) ==> result == nil
  decreases H(n)
{ unfolding acc(Mem(n), wildcard) in ite(n.height == 0, ite(n.key == k, n.value, nil), ite(inTree(n.leftNode, k), valueAtStep(n.leftNode, k), valueAtStep(n.rightNode, k))) }

pure func inTreeS(n *Node, k string) bool
  requires n != nil ==> acc(MemS(n), wildcard)
  decreases ite(n == nil, 0, HS(n))
{ ite(n == nil, false, inTreeSStep(n, k)) }

pure func inTreeSStep(n *Node, k string) bool
  requires acc(MemS(n), wildcard)
  decreases HS(n)
{ unfolding acc(MemS(n), wildcard) in ite(n.height == 0, n.key == k, inTree(n.leftNode, k) || inTree(n.rightNode, k)) }

pure func valueAtS(n *Node, k string) any
  requires n != nil ==> acc(MemS(n), wildcard)
  ensures !inTreeS(n, k) ==> result == nil
  decreases ite(n == nil, 0, HS(n))
{ ite(n == nil, nil, valueAtSStep(n, k)) }

pure func valueAtSStep(n *Node, k string) any
  requires acc(MemS(n), wildcard)
  ensures !inTreeSStep(n, k) ==> result == nil
  decreases HS(n)
{ unfolding acc(MemS(n), wildcard) in ite(n.height == 0, ite(n.key == k, n.value, nil), ite(inTree(n.leftNode, k), valueAt(n.leftNode, k), valueAt(n.rightNode, k))) }

// The value a tree stores under k (nil when absent), for Tree-level contracts.
pure func treeValueAt(t *Tree, k string) any
  requires acc(TreeMem(t), wildcard)
  decreases
{ unfolding acc(TreeMem(t), wildcard) in valueAt(t.node, k) }

// The size and height a tree stores, 0 on an empty tree.
pure func treeSize(t *Tree) int
  requires acc(TreeMem(t), wildcard)
  decreases
{ unfolding acc(TreeMem(t), wildcard) in ite(t.node == nil, 0, S(t.node)) }

pure func treeHeight(t *Tree) int
  requires acc(TreeMem(t), wildcard)
  decreases
{ unfolding acc(TreeMem(t), wildcard) in ite(t.node == nil, 0, H(t.node)) }

// A search tree: every key below n lies in its bounds. Each subtree also
// repeats the parent's own bounds, so a descent lemma needs no transitivity.
pure func ordered(n *Node, lo string, hasLo bool, hi string, hasHi bool) bool
  requires n != nil ==> acc(Mem(n), wildcard)
  decreases ite(n == nil, 0, H(n))
{ ite(n == nil, true, orderedStep(n, lo, hasLo, hi, hasHi)) }

pure func orderedStep(n *Node, lo string, hasLo bool, hi string, hasHi bool) bool
  requires acc(Mem(n), wildcard)
  decreases H(n)
{ unfolding acc(Mem(n), wildcard) in ite(n.height == 0, (!hasLo || !(n.key < lo)) && (!hasHi || n.key < hi), orderedStep(n.leftNode, lo, hasLo, n.key, true) && orderedStep(n.leftNode, lo, hasLo, hi, hasHi) && orderedStep(n.rightNode, n.key, true, hi, hasHi) && orderedStep(n.rightNode, lo, hasLo, hi, hasHi) && inTree(n.rightNode, n.key)) }

// A key found in an ordered tree lies in that tree's bounds.
pure func inTreeBounds(n *Node, k string, lo string, hasLo bool, hi string, hasHi bool) bool
  requires n != nil ==> acc(Mem(n), wildcard)
  ensures result
  ensures inTree(n, k) && ordered(n, lo, hasLo, hi, hasHi) ==> ((!hasLo || !(k < lo)) && (!hasHi || k < hi))
  decreases ite(n == nil, 0, H(n))
{ ite(n == nil, true, inTreeBoundsStep(n, k, lo, hasLo, hi, hasHi)) }

pure func inTreeBoundsStep(n *Node, k string, lo string, hasLo bool, hi string, hasHi bool) bool
  requires acc(Mem(n), wildcard)
  ensures result
  ensures inTree(n, k) && ordered(n, lo, hasLo, hi, hasHi) ==> ((!hasLo || !(k < lo)) && (!hasHi || k < hi))
  decreases H(n)
{ unfolding acc(Mem(n), wildcard) in ite(n.height == 0, true, ite(inTree(n.leftNode, k), inTreeBoundsStep(n.leftNode, k, lo, hasLo, hi, hasHi), ite(inTree(n.rightNode, k), inTreeBoundsStep(n.rightNode, k, lo, hasLo, hi, hasHi), true))) }

// Dropping the lower bound keeps the upper one; dropping the upper keeps
// the lower. orderedDrop composes both back to n.key's local bounds.
pure func orderedDropLo(n *Node, lo string, hasLo bool, hi string, hasHi bool) bool
  requires n != nil ==> acc(Mem(n), wildcard)
  ensures result
  ensures ordered(n, lo, hasLo, hi, hasHi) ==> ordered(n, "", false, hi, hasHi)
  decreases ite(n == nil, 0, H(n))
{ ite(n == nil, true, orderedDropLoStep(n, lo, hasLo, hi, hasHi)) }

pure func orderedDropLoStep(n *Node, lo string, hasLo bool, hi string, hasHi bool) bool
  requires acc(Mem(n), wildcard)
  ensures result
  ensures ordered(n, lo, hasLo, hi, hasHi) ==> ordered(n, "", false, hi, hasHi)
  decreases H(n)
{ unfolding acc(Mem(n), wildcard) in ite(n.height == 0, true, orderedDropLoStep(n.leftNode, lo, hasLo, n.key, true) && orderedDropLoStep(n.leftNode, lo, hasLo, hi, hasHi) && orderedDropLoStep(n.rightNode, lo, hasLo, hi, hasHi)) }

pure func orderedDropHi(n *Node, lo string, hasLo bool, hi string, hasHi bool) bool
  requires n != nil ==> acc(Mem(n), wildcard)
  ensures result
  ensures ordered(n, lo, hasLo, hi, hasHi) ==> ordered(n, lo, hasLo, "", false)
  decreases ite(n == nil, 0, H(n))
{ ite(n == nil, true, orderedDropHiStep(n, lo, hasLo, hi, hasHi)) }

pure func orderedDropHiStep(n *Node, lo string, hasLo bool, hi string, hasHi bool) bool
  requires acc(Mem(n), wildcard)
  ensures result
  ensures ordered(n, lo, hasLo, hi, hasHi) ==> ordered(n, lo, hasLo, "", false)
  decreases H(n)
{ unfolding acc(Mem(n), wildcard) in ite(n.height == 0, true, orderedDropHiStep(n.leftNode, lo, hasLo, hi, hasHi) && orderedDropHiStep(n.rightNode, n.key, true, hi, hasHi) && orderedDropHiStep(n.rightNode, lo, hasLo, hi, hasHi)) }

// Any bound pair can be dropped: the empty bounds are the whole tree's.
pure func orderedDrop(n *Node, lo string, hasLo bool, hi string, hasHi bool) bool
  requires n != nil ==> acc(Mem(n), wildcard)
  ensures result
  ensures ordered(n, lo, hasLo, hi, hasHi) ==> ordered(n, "", false, "", false)
  decreases ite(n == nil, 0, H(n))
{ ite(n == nil, true, orderedDropStep(n, lo, hasLo, hi, hasHi)) }

pure func orderedDropStep(n *Node, lo string, hasLo bool, hi string, hasHi bool) bool
  requires acc(Mem(n), wildcard)
  ensures result
  ensures ordered(n, lo, hasLo, hi, hasHi) ==> ordered(n, "", false, "", false)
  decreases H(n)
{ unfolding acc(Mem(n), wildcard) in ite(n.height == 0, true, orderedDropStep(n.leftNode, lo, hasLo, hi, hasHi) && orderedDropStep(n.rightNode, lo, hasLo, hi, hasHi) && orderedDropLoStep(n.leftNode, lo, hasLo, n.key, true) && orderedDropHiStep(n.rightNode, n.key, true, hi, hasHi)) }

// The least and the greatest key of n's subtree: a leaf's own key, or the
// left's / right's for an inner node. Both are "" on nil, so a caller with
// no node still has a term.
pure func minKey(n *Node) string
  requires n != nil ==> acc(Mem(n), wildcard)
  decreases ite(n == nil, 0, H(n))
{ ite(n == nil, "", minKeyStep(n)) }

pure func minKeyStep(n *Node) string
  requires acc(Mem(n), wildcard)
  decreases H(n)
{ unfolding acc(Mem(n), wildcard) in ite(n.height == 0, n.key, minKeyStep(n.leftNode)) }

pure func minKeyS(n *Node) string
  requires n != nil ==> acc(MemS(n), wildcard)
  decreases ite(n == nil, 0, HS(n))
{ ite(n == nil, "", minKeySStep(n)) }

pure func minKeySStep(n *Node) string
  requires acc(MemS(n), wildcard)
  decreases HS(n)
{ unfolding acc(MemS(n), wildcard) in ite(n.height == 0, n.key, minKey(n.leftNode)) }

pure func maxKey(n *Node) string
  requires n != nil ==> acc(Mem(n), wildcard)
  decreases ite(n == nil, 0, H(n))
{ ite(n == nil, "", maxKeyStep(n)) }

pure func maxKeyStep(n *Node) string
  requires acc(Mem(n), wildcard)
  decreases H(n)
{ unfolding acc(Mem(n), wildcard) in ite(n.height == 0, n.key, maxKeyStep(n.rightNode)) }

pure func maxKeyS(n *Node) string
  requires n != nil ==> acc(MemS(n), wildcard)
  decreases ite(n == nil, 0, HS(n))
{ ite(n == nil, "", maxKeySStep(n)) }

pure func maxKeySStep(n *Node) string
  requires acc(MemS(n), wildcard)
  decreases HS(n)
{ unfolding acc(MemS(n), wildcard) in ite(n.height == 0, n.key, maxKey(n.rightNode)) }

// An inner node's ends are its two children's: a rotation can bridge
// maxKey(L) with maxKey(L.rightNode), and minKey mirror.
pure func minKeyInner(n *Node) bool
  requires acc(Mem(n), wildcard)
  ensures result
  ensures H(n) > 0 ==> minKey(n) == (unfolding acc(Mem(n), wildcard) in minKey(n.leftNode))
  decreases H(n)
{ unfolding acc(Mem(n), wildcard) in ite(H(n) == 0, true, true) }

pure func maxKeyInner(n *Node) bool
  requires acc(Mem(n), wildcard)
  ensures result
  ensures H(n) > 0 ==> maxKey(n) == (unfolding acc(Mem(n), wildcard) in maxKey(n.rightNode))
  decreases H(n)
{ unfolding acc(Mem(n), wildcard) in ite(H(n) == 0, true, true) }

// A search tree stated without bounds, so a Set with no ghost parameters can
// establish it: each subtree knows its least and greatest key, and an inner
// node's left greatest key is below its key, which is its right's least.
pure func sorted(n *Node) bool
  requires n != nil ==> acc(Mem(n), wildcard)
  decreases ite(n == nil, 0, H(n))
{ ite(n == nil, true, sortedStep(n)) }

pure func sortedStep(n *Node) bool
  requires acc(Mem(n), wildcard)
  decreases H(n)
{ unfolding acc(Mem(n), wildcard) in ite(n.height == 0, true, n.leftNode != nil && n.rightNode != nil && sortedStep(n.leftNode) && sortedStep(n.rightNode) && strLt(maxKey(n.leftNode), n.key) && minKey(n.rightNode) == n.key) }

pure func sortedS(n *Node) bool
  requires n != nil ==> acc(MemS(n), wildcard)
  decreases ite(n == nil, 0, HS(n))
{ ite(n == nil, true, sortedSStep(n)) }

pure func sortedSStep(n *Node) bool
  requires acc(MemS(n), wildcard)
  decreases HS(n)
{ unfolding acc(MemS(n), wildcard) in ite(n.height == 0, true, n.leftNode != nil && n.rightNode != nil && sorted(n.leftNode) && sorted(n.rightNode) && strLt(maxKey(n.leftNode), n.key) && minKey(n.rightNode) == n.key) }

// Every leaf carries a value.
pure func noNil(n *Node) bool
  requires n != nil ==> acc(Mem(n), wildcard)
  decreases ite(n == nil, 0, H(n))
{ ite(n == nil, true, noNilStep(n)) }

pure func noNilStep(n *Node) bool
  requires acc(Mem(n), wildcard)
  decreases H(n)
{ unfolding acc(Mem(n), wildcard) in ite(n.height == 0, n.value != nil, noNilStep(n.leftNode) && noNilStep(n.rightNode)) }

pure func noNilS(n *Node) bool
  requires n != nil ==> acc(MemS(n), wildcard)
  decreases ite(n == nil, 0, HS(n))
{ ite(n == nil, true, noNilSStep(n)) }

pure func noNilSStep(n *Node) bool
  requires acc(MemS(n), wildcard)
  decreases HS(n)
{ unfolding acc(MemS(n), wildcard) in ite(n.height == 0, n.value != nil, noNil(n.leftNode) && noNil(n.rightNode)) }

// The AVL balance invariant: every inner node's children differ in height by
// at most one, and every subtree is balanced too.
pure func balanced(n *Node) bool
  requires n != nil ==> acc(Mem(n), wildcard)
  decreases ite(n == nil, 0, H(n))
{ ite(n == nil, true, (unfolding acc(Mem(n), wildcard) in ite(n.height == 0, true,
    H(n.leftNode) - H(n.rightNode) <= 1 && H(n.rightNode) - H(n.leftNode) <= 1 &&
    balanced(n.leftNode) && balanced(n.rightNode)))) }

// Tree-level mirror of balanced: the zero Tree is balanced.
pure func treeBalanced(t *Tree) bool
  requires acc(TreeMem(t), wildcard)
  decreases
{ unfolding acc(TreeMem(t), wildcard) in (t.node != nil ==> balanced(t.node)) }

// Order facts the bound lemmas need, as conditional words: no precondition,
// the antecedent is in the ensures, so a body can cite them anywhere.
pure func strLtTransIf(a string, b string, c string) bool
  ensures result
  ensures strLt(a, b) && strLt(b, c) ==> strLt(a, c)
  decreases
{ ite(strLt(a, b) && strLt(b, c), strLtTransF(a, b, c), true) }

pure func strLtAsymIf(a string, b string) bool
  ensures result
  ensures strLt(a, b) ==> !strLt(b, a)
  decreases
{ strLtIrreflF(b) && ite(strLt(a, b) && strLt(b, a), strLtTransF(b, a, b), true) }

pure func strLtLeLtIf(a string, b string, c string) bool
  ensures result
  ensures !strLt(b, a) && strLt(b, c) ==> strLt(a, c)
  decreases
{ strLtTotalF(a, b) && ite(strLt(a, b) && strLt(b, c), strLtTransF(a, b, c), true) }

pure func strLtLtLeIf(a string, b string, c string) bool
  ensures result
  ensures strLt(a, b) && !strLt(c, b) ==> strLt(a, c)
  decreases
{ strLtTotalF(b, c) && ite(strLt(a, b) && strLt(b, c), strLtTransF(a, b, c), true) }

pure func strLtLtNotLtIf(a string, b string, c string) bool
  ensures result
  ensures strLt(a, b) && !strLt(a, c) ==> !strLt(b, c)
  decreases
{ ite(strLt(a, b) && strLt(b, c), strLtTransF(a, b, c), true) }

// In a sorted tree the least key is not above the greatest: the children's
// keys form the chain minKey(L) <= maxKey(L) < minKey(R) <= maxKey(R).
// The height cases are stated separately: a leaf's proof is irreflexivity,
// an inner node's is the children chain, and the combined claim follows from
// the two (the solver needs no split on H(n) in the body).
pure func minLeMax(n *Node) bool
  requires n != nil ==> acc(Mem(n), wildcard)
  ensures result
  ensures n != nil && sorted(n) && H(n) == 0 ==> !strLt(maxKey(n), minKey(n))
  ensures n != nil && sorted(n) && H(n) > 0 ==> !strLt(maxKey(n), minKey(n))
  ensures n != nil && sorted(n) ==> !strLt(maxKey(n), minKey(n))
  decreases ite(n == nil, 0, H(n))
{ ite(n == nil, true, minLeMaxStep(n)) }

pure func minLeMaxStep(n *Node) bool
  requires acc(Mem(n), wildcard)
  ensures result
  ensures n != nil && sorted(n) && H(n) == 0 ==> !strLt(maxKey(n), minKey(n))
  ensures n != nil && sorted(n) && H(n) > 0 ==> !strLt(maxKey(n), minKey(n))
  ensures n != nil && sorted(n) ==> !strLt(maxKey(n), minKey(n))
  decreases H(n)
{ unfolding acc(Mem(n), wildcard) in ite(H(n) == 0, strLtIrreflF(n.key), minLeMaxStep(n.leftNode) && minLeMaxStep(n.rightNode) && strLtLeLtIf(minKey(n.leftNode), maxKey(n.leftNode), minKey(n.rightNode)) && strLtLtLeIf(minKey(n.leftNode), minKey(n.rightNode), maxKey(n.rightNode)) && strLtAsymIf(minKey(n.leftNode), maxKey(n.rightNode))) }

// The least key of a non-empty sorted tree is in it.
pure func inTreeMin(n *Node) bool
  requires n != nil ==> acc(Mem(n), wildcard)
  ensures result
  ensures n != nil && sorted(n) ==> inTree(n, minKey(n))
  decreases ite(n == nil, 0, H(n))
{ ite(n == nil, true, inTreeMinStep(n)) }

pure func inTreeMinStep(n *Node) bool
  requires acc(Mem(n), wildcard)
  ensures result
  ensures sorted(n) ==> inTree(n, minKey(n))
  decreases H(n)
{ unfolding acc(Mem(n), wildcard) in ite(n.height == 0, true, inTreeMinStep(n.leftNode)) }

// The lemma back from unbounded order to `ordered`: a sorted tree whose least
// key clears lo and greatest key stays below hi is a search tree in those
// bounds. Without bounds it is false, so Get/Has keep `requires ordered(...)`.
pure func sortedOrd(n *Node, lo string, hasLo bool, hi string, hasHi bool) bool
  requires n != nil ==> acc(Mem(n), wildcard)
  ensures result
  ensures n != nil && sorted(n) && (!hasLo || !strLt(minKey(n), lo)) && (!hasHi || strLt(maxKey(n), hi)) ==> ordered(n, lo, hasLo, hi, hasHi)
  decreases ite(n == nil, 0, H(n))
{ ite(n == nil, true, sortedOrdStep(n, lo, hasLo, hi, hasHi)) }

pure func sortedOrdStep(n *Node, lo string, hasLo bool, hi string, hasHi bool) bool
  requires acc(Mem(n), wildcard)
  ensures result
  ensures n != nil && sorted(n) && (!hasLo || !strLt(minKey(n), lo)) && (!hasHi || strLt(maxKey(n), hi)) ==> ordered(n, lo, hasLo, hi, hasHi)
  decreases H(n)
{ unfolding acc(Mem(n), wildcard) in ite(n.height == 0, true, strLtIrreflF(n.key) && minLeMaxStep(n.leftNode) && minLeMaxStep(n.rightNode) && inTreeMinStep(n.rightNode) && strLtIrreflF(n.key) && strLtLeLtIf(minKey(n.leftNode), maxKey(n.leftNode), n.key) && strLtLtNotLtIf(minKey(n.leftNode), n.key, lo) && strLtLtLeIf(maxKey(n.leftNode), minKey(n.rightNode), maxKey(n.rightNode)) && strLtTransIf(maxKey(n.leftNode), maxKey(n.rightNode), hi) && sortedOrdStep(n.leftNode, lo, hasLo, n.key, true) && sortedOrdStep(n.leftNode, lo, hasLo, hi, hasHi) && sortedOrdStep(n.rightNode, n.key, true, hi, hasHi) && sortedOrdStep(n.rightNode, lo, hasLo, hi, hasHi)) }

// Tree-level mirrors of sorted, inTree and noNil, so a caller of Set/Get
// holds one term instead of unfolding TreeMem itself. Outside TreeMem,
// because a predicate may not name a function that unfolds it.
pure func treeSorted(t *Tree) bool
  requires acc(TreeMem(t), wildcard)
  decreases
{ unfolding acc(TreeMem(t), wildcard) in (t.node != nil ==> sorted(t.node)) }

pure func treeInTree(t *Tree, k string) bool
  requires acc(TreeMem(t), wildcard)
  decreases
{ unfolding acc(TreeMem(t), wildcard) in ite(t.node == nil, false, inTree(t.node, k)) }

pure func treeNoNil(t *Tree) bool
  requires acc(TreeMem(t), wildcard)
  decreases
{ unfolding acc(TreeMem(t), wildcard) in ite(t.node == nil, true, noNil(t.node)) }

// The greatest key of a non-empty sorted tree is in it -- maxKey mirror of
// inTreeMin, so an inner node's maxKey bound reaches the sorted definition.
pure func inTreeMax(n *Node) bool
  requires n != nil ==> acc(Mem(n), wildcard)
  ensures result
  ensures n != nil && sorted(n) ==> inTree(n, maxKey(n))
  decreases ite(n == nil, 0, H(n))
{ ite(n == nil, true, inTreeMaxStep(n)) }

pure func inTreeMaxStep(n *Node) bool
  requires acc(Mem(n), wildcard)
  ensures result
  ensures sorted(n) ==> inTree(n, maxKey(n))
  decreases H(n)
{ unfolding acc(Mem(n), wildcard) in ite(n.height == 0, true, inTreeMaxStep(n.rightNode)) }

// In a sorted tree no key is below the least key. The cross case is the
// chain the sorted children give: minKey(L) <= maxKey(L) < n.key <= k.
pure func sortedMinLeast(n *Node, k string) bool
  requires n != nil ==> acc(Mem(n), wildcard)
  ensures result
  ensures n != nil && sorted(n) && inTree(n, k) ==> !strLt(k, minKey(n))
  decreases ite(n == nil, 0, H(n))
{ ite(n == nil, true, sortedMinLeastStep(n, k)) }

pure func sortedMinLeastStep(n *Node, k string) bool
  requires acc(Mem(n), wildcard)
  ensures result
  ensures sorted(n) && inTree(n, k) ==> !strLt(k, minKey(n))
  decreases H(n)
{ unfolding acc(Mem(n), wildcard) in ite(n.height == 0, strLtIrreflF(k),
    ite(inTree(n.leftNode, k), sortedMinLeastStep(n.leftNode, k),
      ite(inTree(n.rightNode, k),
        sortedMinLeastStep(n.rightNode, k) && minLeMaxStep(n.leftNode) && strLtLtLeIf(k, minKey(n.leftNode), maxKey(n.leftNode)) && strLtTransIf(k, maxKey(n.leftNode), n.key) && strLtAsymIf(k, minKey(n.rightNode)) && strLtAsymIf(minKey(n.leftNode), k),
        true))) }

// Unbounded order is sortedness: an inner node's key is in its right subtree
// and every right key clears it, so that key is the right subtree's least.
pure func orderedSorted(n *Node) bool
  requires n != nil ==> acc(Mem(n), wildcard)
  ensures result
  ensures n != nil && ordered(n, "", false, "", false) ==> sorted(n)
  decreases ite(n == nil, 0, H(n))
{ ite(n == nil, true, orderedSortedStep(n)) }

pure func orderedSortedStep(n *Node) bool
  requires acc(Mem(n), wildcard)
  ensures result
  ensures ordered(n, "", false, "", false) ==> sorted(n)
  decreases H(n)
{ unfolding acc(Mem(n), wildcard) in ite(n.height == 0, true,
    orderedSortedStep(n.leftNode) && orderedSortedStep(n.rightNode) &&
    inTreeMaxStep(n.leftNode) && inTreeBounds(n.leftNode, maxKey(n.leftNode), "", false, n.key, true) &&
    inTreeMinStep(n.rightNode) && inTreeBounds(n.rightNode, minKey(n.rightNode), n.key, true, "", false) &&
    sortedMinLeastStep(n.rightNode, n.key) && strLtAsymIf(n.key, minKey(n.rightNode)) && strLtTotalF(minKey(n.rightNode), n.key) &&
    minKeyInner(n) && maxKeyInner(n)) }

// 2^(h/2), the leaf count a balanced node of height h must at least have.
// Stepping by two avoids division, which the prover will not reason about.
pure func pow2(h int) int
  ensures result >= 1
  ensures h <= 1 ==> result == 1
  ensures h >= 2 ==> result == 2 * pow2(h - 2)
  decreases h
{ ite(h <= 1, 1, 2 * pow2(h - 2)) }

// Two levels at least double the smaller child's leaves, so the height's
// 2^(h/2) leaves fit inside the size its children already bound.
pure func powStep(h int) bool
  ensures result
  ensures h >= 2 ==> pow2(h) <= pow2(h - 1) + pow2(h - 2)
  decreases h + 2
{ ite(h >= 2, pow2Up(h - 2) && (pow2(h) <= pow2(h - 1) + pow2(h - 2)), true) }

// Above 124 the power of two leaves MaxSize behind; the base is the literal
// 2^62, the steps double a value that already overflows.
pure func pow2Big(k int) bool
  ensures result
  ensures k >= 124 ==> pow2(k) > MaxSize()
  decreases k + 2
{ ite(k >= 124, ite(k <= 125, pow2(124) > MaxSize(), pow2Big(k - 2)), true) }

// The height of a child, so a rotation precondition can compare grandchildren
// without opening the child's Mem in the clause itself.
pure func leftH(n *Node) int
  requires acc(Mem(n), wildcard) && H(n) > 0
  ensures result == (unfolding acc(Mem(n), wildcard) in H(n.leftNode))
  decreases H(n)
{ (unfolding acc(Mem(n), wildcard) in H(n.leftNode)) }

pure func rightH(n *Node) int
  requires acc(Mem(n), wildcard) && H(n) > 0
  ensures result == (unfolding acc(Mem(n), wildcard) in H(n.rightNode))
  decreases H(n)
{ (unfolding acc(Mem(n), wildcard) in H(n.rightNode)) }

// One step of monotonicity is all the height bound needs: a child is at most
// one level below the taller of the two, so pow2 never has to climb a gap.
pure func pow2Up(h int) bool
  ensures result
  ensures pow2(h) <= pow2(h + 1)
  decreases h
{ ite(h <= 1, true, pow2Up(h - 2)) }
