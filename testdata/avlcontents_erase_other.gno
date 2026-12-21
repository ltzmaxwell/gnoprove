package avlcontents

type Node struct {
	key       string // key is the unique identifier for the node.
	value     any    // value is the data stored in the node.
	height    int8   // height is the height of the node in the tree.
	size      int    // size is the number of leaf nodes (key-value pairs) in the subtree rooted at this node.
	leftNode  *Node  // leftNode is the left child of the node.
	rightNode *Node  // rightNode is the right child of the node.
}

// The zero struct can be used as an empty tree.
type Tree struct {
	node *Node
}

// @ use "avl/node"

// A leaf has height 0 and no children, so the walk stops there. An inner
// node has both children in its own footprint, which is what makes the
// recursive call legal and what makes it terminate: the height falls.
// @ requires node != nil ==> owns(Mem(node))
// @ requires node != nil ==> ordered(node, "", false, "", false)
// @ ensures  node != nil ==> owns(Mem(node))
// @ ensures  node != nil ==> ordered(node, "", false, "", false)
// @ ensures  node != nil ==> balanced(node) == old(balanced(node))
// @ ensures  node != nil ==> unchanged(H(node))
// @ ensures  node != nil ==> unchanged(S(node))
// @ ensures  node != nil ==> unchanged(NodeKey(node))
// @ ensures  node != nil ==> unchanged(NodeLeft(node))
// @ ensures  node != nil ==> unchanged(NodeRight(node))
// @ ensures  has == old(inTree(node, key))
// @ ensures  forall k string :: {inTree(node, k)} inTree(node, k) == old(inTree(node, k))
// @ ensures  forall k string :: {inTreeStep(node, k)} node != nil ==> inTreeStep(node, k) == old(inTreeStep(node, k))
// @ ensures  forall k string :: {valueAt(node, k)} same(valueAt(node, k), old(valueAt(node, k)))
// @ ensures  forall k string :: {valueAtStep(node, k)} node != nil ==> same(valueAtStep(node, k), old(valueAtStep(node, k)))
// @ ensures  forall lo string :: forall hl bool :: forall hi string :: forall hh bool :: {ordered(node, lo, hl, hi, hh)} node != nil ==> ordered(node, lo, hl, hi, hh) == old(ordered(node, lo, hl, hi, hh))
// @ ensures  forall lo string :: forall hl bool :: forall hi string :: forall hh bool :: {orderedStep(node, lo, hl, hi, hh)} node != nil ==> orderedStep(node, lo, hl, hi, hh) == old(orderedStep(node, lo, hl, hi, hh))
// @ decreases ite(node == nil, 0, H(node))
func (node *Node) Has(key string) (has bool) {
	if node == nil {
		return false
	}
	// @ unfold owns(Mem(node))
	if node.key == key {
		// @ fold owns(Mem(node))
		return true
	}
	if node.height == 0 {
		// @ fold owns(Mem(node))
		return false
	} else {
		if key < node.key {
			// @ assert inTreeBounds(node.rightNode, key, node.key, true, "", false)
			// @ assert orderedDrop(node.leftNode, "", false, node.key, true)
			// @ assert ordered(node.leftNode, "", false, node.key, true)
			// @ assert ordered(node.leftNode, "", false, "", false)
			// @ assert ordered(node.rightNode, node.key, true, "", false)
			// @ assert ordered(node.rightNode, "", false, "", false)
			// @ assert inTree(node.rightNode, node.key)
			// @ after assert ordered(node.leftNode, "", false, node.key, true)
			// @ after assert ordered(node.leftNode, "", false, "", false)
			// @ after assert ordered(node.rightNode, node.key, true, "", false)
			// @ after assert ordered(node.rightNode, "", false, "", false)
			// @ after assert inTree(node.rightNode, node.key)
			// @ after fold owns(Mem(node))
			// @ after assert ordered(node, "", false, "", false)
			return node.getLeftNode().Has(key)
		} else {
			// @ assert inTreeBounds(node.leftNode, key, "", false, node.key, true)
			// @ assert orderedDrop(node.rightNode, node.key, true, "", false)
			// @ assert ordered(node.leftNode, "", false, node.key, true)
			// @ assert ordered(node.leftNode, "", false, "", false)
			// @ assert ordered(node.rightNode, node.key, true, "", false)
			// @ assert ordered(node.rightNode, "", false, "", false)
			// @ assert inTree(node.rightNode, node.key)
			// @ after assert ordered(node.leftNode, "", false, node.key, true)
			// @ after assert ordered(node.leftNode, "", false, "", false)
			// @ after assert ordered(node.rightNode, node.key, true, "", false)
			// @ after assert ordered(node.rightNode, "", false, "", false)
			// @ after assert inTree(node.rightNode, node.key)
			// @ after fold owns(Mem(node))
			// @ after assert ordered(node, "", false, "", false)
			return node.getRightNode().Has(key)
		}
	}
}

// Called with Mem(node) already unfolded, so it asks for the field and
// not the predicate: a wildcard share reads it and leaves the predicate open.
// @ pure
// @ requires reads(node.leftNode, wildcard)
// @ ensures  result == node.leftNode
// @ decreases
func (node *Node) getLeftNode() *Node {
	return node.leftNode
}

// @ pure
// @ requires reads(node.rightNode, wildcard)
// @ ensures  result == node.rightNode
// @ decreases
func (node *Node) getRightNode() *Node {
	return node.rightNode
}

// Get is Has with an index carried out of the recursion. The right branch
// is the interesting one: after the recursive call it reads `node.size`
// and `rightNode.size`, so both predicates have to be open at once, and
// both folded before the return.
// @ requires node != nil ==> owns(Mem(node))
// @ requires node != nil ==> ordered(node, "", false, "", false)
// @ ensures  node != nil ==> owns(Mem(node))
// @ ensures  node != nil ==> ordered(node, "", false, "", false)
// @ ensures  node != nil ==> balanced(node) == old(balanced(node))
// @ ensures  node != nil ==> noNil(node) == old(noNil(node))
// @ ensures  node != nil ==> unchanged(H(node))
// @ ensures  node != nil ==> unchanged(S(node))
// @ ensures  node != nil ==> unchanged(NodeKey(node))
// @ ensures  node != nil ==> unchanged(NodeLeft(node))
// @ ensures  node != nil ==> unchanged(NodeRight(node))
// @ ensures  exists == old(inTree(node, key))
// @ ensures  exists ==> same(value, old(valueAt(node, key)))
// @ ensures  !exists ==> value == nil
// @ ensures  forall k string :: {inTree(node, k)} inTree(node, k) == old(inTree(node, k))
// @ ensures  forall k string :: {inTreeStep(node, k)} node != nil ==> inTreeStep(node, k) == old(inTreeStep(node, k))
// @ ensures  forall k string :: {valueAt(node, k)} same(valueAt(node, k), old(valueAt(node, k)))
// @ ensures  forall k string :: {valueAtStep(node, k)} node != nil ==> same(valueAtStep(node, k), old(valueAtStep(node, k)))
// @ ensures  forall lo string :: forall hl bool :: forall hi string :: forall hh bool :: {ordered(node, lo, hl, hi, hh)} node != nil ==> ordered(node, lo, hl, hi, hh) == old(ordered(node, lo, hl, hi, hh))
// @ ensures  forall lo string :: forall hl bool :: forall hi string :: forall hh bool :: {orderedStep(node, lo, hl, hi, hh)} node != nil ==> orderedStep(node, lo, hl, hi, hh) == old(orderedStep(node, lo, hl, hi, hh))
// @ decreases ite(node == nil, 0, H(node))
func (node *Node) Get(key string) (index int, value any, exists bool) {
	if node == nil {
		return 0, nil, false
	}

	// @ unfold owns(Mem(node))
	if node.height == 0 {
		if node.key == key {
			// @ after fold owns(Mem(node))
			return 0, node.value, true
		} else if node.key < key {
			node.value = nil
			// @ fold owns(Mem(node))
			return 1, nil, false
		} else {
			node.value = nil
			// @ fold owns(Mem(node))
			return 0, nil, false
		}
	} else {
		if key < node.key {
			// @ assert inTreeBounds(node.rightNode, key, node.key, true, "", false)
			// @ assert orderedDrop(node.leftNode, "", false, node.key, true)
			// @ assert ordered(node.leftNode, "", false, node.key, true)
			// @ assert ordered(node.leftNode, "", false, "", false)
			// @ assert ordered(node.rightNode, node.key, true, "", false)
			// @ assert ordered(node.rightNode, "", false, "", false)
			// @ assert inTree(node.rightNode, node.key)
			// @ after assert ordered(node.leftNode, "", false, node.key, true)
			// @ after assert ordered(node.leftNode, "", false, "", false)
			// @ after assert ordered(node.rightNode, node.key, true, "", false)
			// @ after assert ordered(node.rightNode, "", false, "", false)
			// @ after assert inTree(node.rightNode, node.key)
			// @ after fold owns(Mem(node))
			// @ after assert ordered(node, "", false, "", false)
			// @ after assert noNil(node) == old(noNil(node))
			return node.getLeftNode().Get(key)
		} else {
			rightNode := node.getRightNode()
			// @ assert inTreeBounds(node.leftNode, key, "", false, node.key, true)
			// @ assert orderedDrop(rightNode, node.key, true, "", false)
			// @ assert ordered(node.leftNode, "", false, node.key, true)
			// @ assert ordered(node.leftNode, "", false, "", false)
			// @ assert ordered(node.rightNode, node.key, true, "", false)
			// @ assert ordered(node.rightNode, "", false, "", false)
			// @ assert inTree(node.rightNode, node.key)
			index, value, exists = rightNode.Get(key)
			// @ assert ordered(node.leftNode, "", false, node.key, true)
			// @ assert ordered(node.leftNode, "", false, "", false)
			// @ assert ordered(node.rightNode, node.key, true, "", false)
			// @ assert ordered(node.rightNode, "", false, "", false)
			// @ assert inTree(node.rightNode, node.key)
			// @ unfold owns(Mem(rightNode))
			index += node.size - rightNode.size
			// @ fold owns(Mem(rightNode))
			// @ fold owns(Mem(node))
			// @ assert ordered(node, "", false, "", false)
			// @ assert noNil(node) == old(noNil(node))
			return index, value, exists
		}
	}
}
