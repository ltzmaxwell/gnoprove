# avlsorted_weak.gno: a selection of corpus avl_read.gno plus its twin edit.
package: avlsorted_weak
decls: Node Tree use

=== append
// The twin: this copy of `sorted` drops the left-key conjunct, so its
// sortedOrd cannot reach `ordered`.
/*@
pure func weakSorted(n *Node) bool
  requires n != nil ==> acc(Mem(n), wildcard)
  decreases ite(n == nil, 0, H(n))
{ ite(n == nil, true, weakSortedStep(n)) }

pure func weakSortedStep(n *Node) bool
  requires acc(Mem(n), wildcard)
  decreases H(n)
{ unfolding acc(Mem(n), wildcard) in ite(n.height == 0, true, n.leftNode != nil && n.rightNode != nil && weakSortedStep(n.leftNode) && weakSortedStep(n.rightNode) && minKey(n.rightNode) == n.key) }

pure func weakSortedOrd(n *Node, lo string, hasLo bool, hi string, hasHi bool) bool
  requires n != nil ==> acc(Mem(n), wildcard)
  ensures result
  ensures n != nil && weakSorted(n) && (!hasLo || !strLt(minKey(n), lo)) && (!hasHi || strLt(maxKey(n), hi)) ==> ordered(n, lo, hasLo, hi, hasHi)
  decreases ite(n == nil, 0, H(n))
{ ite(n == nil, true, weakSortedOrdStep(n, lo, hasLo, hi, hasHi)) }

pure func weakSortedOrdStep(n *Node, lo string, hasLo bool, hi string, hasHi bool) bool
  requires acc(Mem(n), wildcard)
  ensures result
  ensures n != nil && weakSorted(n) && (!hasLo || !strLt(minKey(n), lo)) && (!hasHi || strLt(maxKey(n), hi)) ==> ordered(n, lo, hasLo, hi, hasHi)
  decreases H(n)
{ unfolding acc(Mem(n), wildcard) in ite(n.height == 0, true, strLtIrreflF(n.key) && strLtLeLtIf(minKey(n.leftNode), maxKey(n.leftNode), n.key) && strLtLtNotLtIf(minKey(n.leftNode), n.key, lo) && strLtLtLeIf(maxKey(n.leftNode), minKey(n.rightNode), maxKey(n.rightNode)) && strLtTransIf(maxKey(n.leftNode), maxKey(n.rightNode), hi) && weakSortedOrdStep(n.leftNode, lo, hasLo, n.key, true) && weakSortedOrdStep(n.leftNode, lo, hasLo, hi, hasHi) && weakSortedOrdStep(n.rightNode, n.key, true, hi, hasHi) && weakSortedOrdStep(n.rightNode, lo, hasLo, hi, hasHi)) }
@*/

func ok() bool {
	return true
}
