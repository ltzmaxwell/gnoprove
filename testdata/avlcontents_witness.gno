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
// @ requires node != nil ==> acc(Mem(node), 1/2)
// @ requires node != nil ==> ordered(node, "", false, "", false)
// @ ensures  node != nil ==> acc(Mem(node), 1/2)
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
	// @ unfold acc(Mem(node), 1/2)
	if node.key == key {
		// @ fold acc(Mem(node), 1/2)
		return true
	}
	if node.height == 0 {
		// @ fold acc(Mem(node), 1/2)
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
			// @ after fold acc(Mem(node), 1/2)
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
			// @ after fold acc(Mem(node), 1/2)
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
// @ requires node != nil ==> acc(Mem(node), 1/2)
// @ requires node != nil ==> ordered(node, "", false, "", false)
// @ ensures  node != nil ==> acc(Mem(node), 1/2)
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

	// @ unfold acc(Mem(node), 1/2)
	if node.height == 0 {
		if node.key == key {
			// @ after fold acc(Mem(node), 1/2)
			return 0, node.value, true
		} else if node.key < key {
			// @ fold acc(Mem(node), 1/2)
			return 1, nil, false
		} else {
			// @ fold acc(Mem(node), 1/2)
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
			// @ after fold acc(Mem(node), 1/2)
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
			// @ unfold acc(Mem(rightNode), 1/2)
			index += node.size - rightNode.size
			// @ fold acc(Mem(rightNode), 1/2)
			// @ fold acc(Mem(node), 1/2)
			// @ assert ordered(node, "", false, "", false)
			// @ assert noNil(node) == old(noNil(node))
			return index, value, exists
		}
	}
}

// A concrete three-leaf tree: ordered holds, "b" is in it, and Get returns
// the value stored under "b". Everything above is checked against it.
func witness() (any, bool) {
	a := &Node{key: "a", value: any("va"), height: 0, size: 1}
	b := &Node{key: "b", value: any("vb"), height: 0, size: 1}
	c := &Node{key: "c", value: any("vc"), height: 0, size: 1}
	right := &Node{key: "c", value: any("vr"), height: 1, size: 2, leftNode: b, rightNode: c}
	root := &Node{key: "b", value: any("vroot"), height: 2, size: 3, leftNode: a, rightNode: right}
	// @ fold acc(Mem(a))
	// @ fold acc(Mem(b))
	// @ fold acc(Mem(c))
	// @ fold acc(Mem(right))
	// @ fold acc(Mem(root))
	// @ assert !strLt("", "")
	// @ assert strLt("c", "c") == strLt("", "")
	// @ assert sorted(root)
	// @ assert noNil(root)
	// @ assert sortedOrd(root, "", false, "", false)
	// @ assert ordered(root, "", false, "", false)
	// @ assert inTree(root, "b")
	_, value, exists := root.Get("b")
	// @ assert exists
	// @ assert same(value, any("vb"))
	gotC := root.Has("c")
	// @ assert gotC
	_, value2, exists2 := root.Get("bb")
	// @ assert !exists2
	// @ assert value2 == nil
	return value, exists
}
