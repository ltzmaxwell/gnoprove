package avlwrite

type Node struct {
	key       string // key is the unique identifier for the node.
	value     any    // value is the data stored in the node.
	height    int8   // height is the height of the node in the tree.
	size      int    // size is the number of leaf nodes (key-value pairs) in the subtree rooted at this node.
	leftNode  *Node  // leftNode is the left child of the node.
	rightNode *Node  // rightNode is the right child of the node.
}

// @ use "avl/node"

// The zero struct can be used as an empty tree.
type Tree struct {
	node *Node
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

// _copy reads the fields and a fresh node keeps the same child pointers.
// It asks for no child predicate: Set calls it with the children behind
// Mem, a rotation with one child open as MemS, and the frame carries both.
// @ requires reads(node.height) && node.height > 0
// @ requires reads(node.key) && reads(node.size)
// @ requires reads(node.leftNode) && reads(node.rightNode)
// @ ensures  owns(result.key) && owns(result.value) && owns(result.height) && owns(result.size)
// @ ensures  owns(result.leftNode) && owns(result.rightNode)
// @ ensures  reads(node.height) && reads(node.key) && reads(node.size)
// @ ensures  reads(node.leftNode) && reads(node.rightNode)
// @ ensures  result.height == node.height && result.size == node.size
// @ ensures  result.key == node.key
// @ ensures  result.leftNode == node.leftNode && result.rightNode == node.rightNode
// @ ensures  unchanged(node.leftNode, node.rightNode)
// @ ensures  unchanged(node.height, node.size)
// @ ensures  unchanged(node.key)
// @ decreases
func (node *Node) _copy() *Node {
	if node.height == 0 {
		panic("Why are you copying a value node?")
	}
	return &Node{
		key:       node.key,
		height:    node.height,
		size:      node.size,
		leftNode:  node.leftNode,
		rightNode: node.rightNode,
	}
}

// @ ensures result >= a && result >= b
// @ ensures result == a || result == b
// @ decreases
func maxInt8(a, b int8) int8 {
	if a > b {
		return a
	}
	return b
}

// The node's own height and size are written, so they are held whole; the
// children stay behind their predicates and are opened only to be read.
// @ requires owns(node.height) && owns(node.size)
// @ requires reads(node.leftNode) && reads(node.rightNode)
// @ requires node.leftNode != nil && node.rightNode != nil
// @ requires owns(Mem(node.leftNode)) && owns(Mem(node.rightNode))
// @ ensures  owns(node.height) && owns(node.size)
// @ ensures  reads(node.leftNode) && reads(node.rightNode)
// @ ensures  owns(Mem(node.leftNode)) && owns(Mem(node.rightNode))
// @ ensures  node.size <= MaxSize()
// @ ensures  node.size == S(node.leftNode) + S(node.rightNode)
// @ ensures  node.height == maxH(node.leftNode, node.rightNode) + 1
// @ ensures  H(node.leftNode) == old(H(node.leftNode))
// @ ensures  H(node.rightNode) == old(H(node.rightNode))
// @ ensures  S(node.leftNode) == old(S(node.leftNode))
// @ ensures  S(node.rightNode) == old(S(node.rightNode))
// @ ensures  forall k string :: {inTree(node.leftNode, k)} inTree(node.leftNode, k) == old(inTree(node.leftNode, k))
// @ ensures  forall k string :: {inTree(node.rightNode, k)} inTree(node.rightNode, k) == old(inTree(node.rightNode, k))
// @ ensures  forall k string :: {valueAt(node.leftNode, k)} same(valueAt(node.leftNode, k), old(valueAt(node.leftNode, k)))
// @ ensures  forall k string :: {valueAt(node.rightNode, k)} same(valueAt(node.rightNode, k), old(valueAt(node.rightNode, k)))
// @ ensures  forall k string :: {inTreeStep(node.leftNode, k)} inTreeStep(node.leftNode, k) == old(inTreeStep(node.leftNode, k))
// @ ensures  forall k string :: {inTreeStep(node.rightNode, k)} inTreeStep(node.rightNode, k) == old(inTreeStep(node.rightNode, k))
// @ ensures  forall k string :: {valueAtStep(node.leftNode, k)} same(valueAtStep(node.leftNode, k), old(valueAtStep(node.leftNode, k)))
// @ ensures  forall k string :: {valueAtStep(node.rightNode, k)} same(valueAtStep(node.rightNode, k), old(valueAtStep(node.rightNode, k)))
// @ ensures  sorted(node.leftNode) == old(sorted(node.leftNode)) && sorted(node.rightNode) == old(sorted(node.rightNode))
// @ ensures  minKey(node.leftNode) == old(minKey(node.leftNode)) && minKey(node.rightNode) == old(minKey(node.rightNode))
// @ ensures  maxKey(node.leftNode) == old(maxKey(node.leftNode)) && maxKey(node.rightNode) == old(maxKey(node.rightNode))
// @ ensures  noNil(node.leftNode) == old(noNil(node.leftNode)) && noNil(node.rightNode) == old(noNil(node.rightNode))
// @ decreases
// @ requires S(node.leftNode) + S(node.rightNode) <= MaxSize()
// @ requires maxH(node.leftNode, node.rightNode) + 1 <= 127
func (node *Node) calcHeightAndSize() {
	// @ unfold owns(Mem(node.leftNode))
	// @ unfold owns(Mem(node.rightNode))
	node.height = maxInt8(node.getLeftNode().height, node.getRightNode().height) + 1
	node.size = node.getLeftNode().size + node.getRightNode().size
	// @ fold owns(Mem(node.leftNode))
	// @ fold owns(Mem(node.rightNode))
	// @ assert forall k string :: {inTree(node.leftNode, k)} inTree(node.leftNode, k) == old(inTree(node.leftNode, k))
	// @ assert forall k string :: {inTree(node.rightNode, k)} inTree(node.rightNode, k) == old(inTree(node.rightNode, k))
	// @ assert forall k string :: {valueAt(node.leftNode, k)} same(valueAt(node.leftNode, k), old(valueAt(node.leftNode, k)))
	// @ assert forall k string :: {valueAt(node.rightNode, k)} same(valueAt(node.rightNode, k), old(valueAt(node.rightNode, k)))
	// @ assert forall k string :: {inTreeStep(node.leftNode, k)} inTreeStep(node.leftNode, k) == old(inTreeStep(node.leftNode, k))
	// @ assert forall k string :: {inTreeStep(node.rightNode, k)} inTreeStep(node.rightNode, k) == old(inTreeStep(node.rightNode, k))
	// @ assert forall k string :: {valueAtStep(node.leftNode, k)} same(valueAtStep(node.leftNode, k), old(valueAtStep(node.leftNode, k)))
	// @ assert forall k string :: {valueAtStep(node.rightNode, k)} same(valueAtStep(node.rightNode, k), old(valueAtStep(node.rightNode, k)))
}

// The first function that restructures. The caller hands node open and its
// skewed left child as a predicate (gap up to two); the result is a MemS
// root, because the parent may still be one step from balanced.
// @ requires reads(node.key) && reads(node.height) && reads(node.size)
// @ requires reads(node.leftNode) && reads(node.rightNode)
// @ requires node.leftNode != nil && node.rightNode != nil
// @ requires owns(MemS(node.leftNode)) && owns(Mem(node.rightNode))
// @ requires HS(node.leftNode) > 0
// @ requires HS(node.leftNode) >= H(node.rightNode) + 1
// @ requires HS(node.leftNode) <= H(node.rightNode) + 2
// @ requires HS(node.leftNode) == H(node.rightNode) + 2 ==> BalS(node.leftNode) >= 0
// @ requires HS(node.leftNode) == H(node.rightNode) + 1 ==> (-1 <= BalS(node.leftNode) && BalS(node.leftNode) <= 1)
// @ requires node.height == HS(node.leftNode) + 1
// @ requires node.height <= HCap() + 1
// @ requires node.size == SS(node.leftNode) + S(node.rightNode)
// @ requires node.size <= MaxSize()
// @ requires SS(node.leftNode) + S(node.rightNode) <= MaxSize()
// @ requires sortedS(node.leftNode) && sorted(node.rightNode)
// @ requires strLt(maxKeyS(node.leftNode), node.key) && minKey(node.rightNode) == node.key
// @ ensures  result != nil && owns(MemS(result)) && HS(result) > 0
// @ ensures  SS(result) == old(SS(node.leftNode)) + old(S(node.rightNode))
// @ ensures  SS(result) <= MaxSize()
// @ ensures  HS(result) >= old(HS(node.leftNode))
// @ ensures  HS(result) <= old(HS(node.leftNode)) + 1
// @ ensures  old(HS(node.leftNode) == H(node.rightNode) + 1) ==> HS(result) == old(HS(node.leftNode)) + 1
// @ ensures  old(HS(node.leftNode) == H(node.rightNode) + 1) ==> BalS(result) <= 0
// @ ensures  old(HS(node.leftNode) == H(node.rightNode) + 2) ==> (HS(result) == old(H(node.rightNode)) + 2 || HS(result) == old(H(node.rightNode)) + 3)
// @ ensures  old(HS(node.leftNode) == H(node.rightNode) + 2) ==> (-1 <= BalS(result) && BalS(result) <= 1)
// @ ensures  old(HS(node.leftNode) == H(node.rightNode) + 1 && BalS(node.leftNode) >= 0) ==> (-1 <= BalS(result) && BalS(result) <= 1)
// @ ensures  sortedS(result)
// @ ensures  forall k string :: {inTreeS(result, k)} inTreeS(result, k) == old(inTreeS(node.leftNode, k) || inTree(node.rightNode, k))
// @ ensures  forall k string :: {valueAtS(result, k)} same(valueAtS(result, k), old(ite(inTreeS(node.leftNode, k), valueAtS(node.leftNode, k), valueAt(node.rightNode, k))))
// @ ensures  minKeyS(result) == old(minKeyS(node.leftNode))
// @ ensures  maxKeyS(result) == old(maxKey(node.rightNode))
// @ ensures  old(noNilS(node.leftNode) && noNil(node.rightNode)) ==> noNilS(result)
// @ decreases
func (node *Node) rotateRight() *Node {
	// @ label pre
	node = node._copy()
	l := node.getLeftNode()
	// @ assert forall k string :: {inTreeS(l, k)} old(inTreeS(l, k)) == (unfolding acc(MemS(l), wildcard) in (inTree(l.leftNode, k) || inTree(l.rightNode, k)))
	// @ unfold owns(MemS(l))
	// @ assert l.height == H(node.rightNode) + 2 ==> H(l.leftNode) >= H(l.rightNode)
	// @ assert l.height == H(node.rightNode) + 1 ==> (H(l.leftNode) <= H(node.rightNode) && H(l.rightNode) <= H(node.rightNode))
	// @ assert l.height == H(node.rightNode) + 2 ==> (H(l.leftNode) == H(node.rightNode) + 1 && H(l.rightNode) <= H(node.rightNode) + 1)
	// @ assert H(l.rightNode) >= H(l.leftNode) - 2
	// @ assert strLt(maxKey(l.rightNode), node.key)
	_l := l._copy()
	_l.key = "zz"

	_lrCached := _l.rightNode
	_l.rightNode = node
	node.leftNode = _lrCached

	// @ assert node.leftNode == l.rightNode
	// @ assert strLt(maxKey(node.leftNode), node.key)
	node.calcHeightAndSize()
	// @ assert node.size == S(l.rightNode) + S(node.rightNode)
	// @ assert node.size <= MaxSize()
	// @ assert H(l.rightNode) >= H(l.leftNode) - 2
	// @ assert H(l.leftNode) <= H(node.rightNode) + 1
	// @ assert -1 <= H(node.leftNode) - H(node.rightNode) && H(node.leftNode) - H(node.rightNode) <= 1
	// @ assert (l.height == H(node.rightNode) + 2 || (l.height == H(node.rightNode) + 1 && H(l.leftNode) >= H(l.rightNode))) ==> (-1 <= H(l.leftNode) - node.height && H(l.leftNode) - node.height <= 1)
	// @ fold owns(Mem(node))
	// @ assert S(_l.leftNode) == S(l.leftNode)
	_l.calcHeightAndSize()
	// @ fold owns(MemS(_l))

	return _l
}

// The mirror of rotateRight: the caller hands the skewed right child as a
// predicate (gap up to two); the result is a MemS root.
// @ requires reads(node.key) && reads(node.height) && reads(node.size)
// @ requires reads(node.leftNode) && reads(node.rightNode)
// @ requires node.leftNode != nil && node.rightNode != nil
// @ requires owns(Mem(node.leftNode)) && owns(MemS(node.rightNode))
// @ requires HS(node.rightNode) > 0
// @ requires HS(node.rightNode) >= H(node.leftNode) + 1
// @ requires HS(node.rightNode) <= H(node.leftNode) + 2
// @ requires HS(node.rightNode) == H(node.leftNode) + 2 ==> BalS(node.rightNode) <= 0
// @ requires HS(node.rightNode) == H(node.leftNode) + 1 ==> (-1 <= BalS(node.rightNode) && BalS(node.rightNode) <= 1)
// @ requires node.height == HS(node.rightNode) + 1
// @ requires node.height <= HCap() + 1
// @ requires node.size == S(node.leftNode) + SS(node.rightNode)
// @ requires node.size <= MaxSize()
// @ requires S(node.leftNode) + SS(node.rightNode) <= MaxSize()
// @ requires sorted(node.leftNode) && sortedS(node.rightNode)
// @ requires strLt(maxKey(node.leftNode), node.key) && minKeyS(node.rightNode) == node.key
// @ ensures  result != nil && owns(MemS(result)) && HS(result) > 0
// @ ensures  SS(result) == old(S(node.leftNode)) + old(SS(node.rightNode))
// @ ensures  SS(result) <= MaxSize()
// @ ensures  HS(result) >= old(HS(node.rightNode))
// @ ensures  HS(result) <= old(HS(node.rightNode)) + 1
// @ ensures  old(HS(node.rightNode) == H(node.leftNode) + 1) ==> HS(result) == old(HS(node.rightNode)) + 1
// @ ensures  old(HS(node.rightNode) == H(node.leftNode) + 1) ==> BalS(result) >= 0
// @ ensures  old(HS(node.rightNode) == H(node.leftNode) + 2) ==> (HS(result) == old(H(node.leftNode)) + 2 || HS(result) == old(H(node.leftNode)) + 3)
// @ ensures  old(HS(node.rightNode) == H(node.leftNode) + 2) ==> (-1 <= BalS(result) && BalS(result) <= 1)
// @ ensures  old(HS(node.rightNode) == H(node.leftNode) + 1 && BalS(node.rightNode) <= 0) ==> (-1 <= BalS(result) && BalS(result) <= 1)
// @ ensures  sortedS(result)
// @ ensures  forall k string :: {inTreeS(result, k)} inTreeS(result, k) == old(inTree(node.leftNode, k) || inTreeS(node.rightNode, k))
// @ ensures  forall k string :: {valueAtS(result, k)} same(valueAtS(result, k), old(ite(inTree(node.leftNode, k), valueAt(node.leftNode, k), ite(inTreeS(node.rightNode, k), valueAtS(node.rightNode, k), nil))))
// @ ensures  minKeyS(result) == old(minKey(node.leftNode))
// @ ensures  maxKeyS(result) == old(maxKeyS(node.rightNode))
// @ ensures  old(noNil(node.leftNode) && noNilS(node.rightNode)) ==> noNilS(result)
// @ decreases
func (node *Node) rotateLeft() *Node {
	// @ label pre
	node = node._copy()
	r := node.getRightNode()
	// @ assert forall k string :: {inTreeS(r, k)} old(inTreeS(r, k)) == (unfolding acc(MemS(r), wildcard) in (inTree(r.leftNode, k) || inTree(r.rightNode, k)))
	// @ unfold owns(MemS(r))
	// @ assert r.height == H(node.leftNode) + 2 ==> H(r.rightNode) >= H(r.leftNode)
	// @ assert r.height == H(node.leftNode) + 1 ==> (H(r.leftNode) <= H(node.leftNode) && H(r.rightNode) <= H(node.leftNode))
	// @ assert r.height == H(node.leftNode) + 2 ==> (H(r.rightNode) == H(node.leftNode) + 1 && H(r.leftNode) <= H(node.leftNode) + 1)
	// @ assert H(r.leftNode) >= H(r.rightNode) - 2
	// @ assert strLt(maxKey(node.leftNode), node.key)
	_r := r._copy()

	_rlCached := _r.leftNode
	_r.leftNode = node
	node.rightNode = _rlCached

	// @ assert node.rightNode == r.leftNode
	// @ assert strLt(maxKey(node.leftNode), node.key)
	node.calcHeightAndSize()
	// @ assert node.size == S(node.leftNode) + S(r.leftNode)
	// @ assert H(r.leftNode) >= H(r.rightNode) - 2
	// @ assert H(r.rightNode) <= H(node.leftNode) + 1
	// @ assert -1 <= H(node.leftNode) - H(node.rightNode) && H(node.leftNode) - H(node.rightNode) <= 1
	// @ assert (r.height == H(node.leftNode) + 2 || (r.height == H(node.leftNode) + 1 && H(r.rightNode) >= H(r.leftNode))) ==> (-1 <= H(r.rightNode) - node.height && H(r.rightNode) - node.height <= 1)
	// @ fold owns(Mem(node))
	// @ assert S(_r.rightNode) == S(r.rightNode)
	_r.calcHeightAndSize()
	// @ fold owns(MemS(_r))

	return _r
}

// The node's own height and size against its children, which are Mem.
// @ requires reads(node.leftNode) && reads(node.rightNode)
// @ requires node.leftNode != nil && node.rightNode != nil
// @ requires owns(Mem(node.leftNode)) && owns(Mem(node.rightNode))
// @ ensures  reads(node.leftNode) && reads(node.rightNode)
// @ ensures  owns(Mem(node.leftNode)) && owns(Mem(node.rightNode))
// @ ensures  unchanged(node.leftNode, node.rightNode)
// @ ensures  result == H(node.leftNode) - H(node.rightNode)
// @ ensures  unchanged(H(node.leftNode))
// @ ensures  unchanged(H(node.rightNode))
// @ ensures  unchanged(S(node.leftNode))
// @ ensures  unchanged(S(node.rightNode))
// @ ensures  forall k string :: {inTree(node.leftNode, k)} inTree(node.leftNode, k) == old(inTree(node.leftNode, k))
// @ ensures  forall k string :: {inTree(node.rightNode, k)} inTree(node.rightNode, k) == old(inTree(node.rightNode, k))
// @ ensures  forall k string :: {valueAt(node.leftNode, k)} same(valueAt(node.leftNode, k), old(valueAt(node.leftNode, k)))
// @ ensures  forall k string :: {valueAt(node.rightNode, k)} same(valueAt(node.rightNode, k), old(valueAt(node.rightNode, k)))
// @ ensures  sorted(node.leftNode) == old(sorted(node.leftNode)) && sorted(node.rightNode) == old(sorted(node.rightNode))
// @ ensures  minKey(node.leftNode) == old(minKey(node.leftNode)) && minKey(node.rightNode) == old(minKey(node.rightNode))
// @ ensures  maxKey(node.leftNode) == old(maxKey(node.leftNode)) && maxKey(node.rightNode) == old(maxKey(node.rightNode))
// @ ensures  noNil(node.leftNode) == old(noNil(node.leftNode)) && noNil(node.rightNode) == old(noNil(node.rightNode))
// @ decreases
func (node *Node) calcBalance() int {
	// @ unfold owns(Mem(node.leftNode))
	// @ unfold owns(Mem(node.rightNode))
	// @ after fold owns(Mem(node.leftNode))
	// @ after fold owns(Mem(node.rightNode))
	return int(node.getLeftNode().height) - int(node.getRightNode().height)
}

// balance is where the rotations are chosen. It takes the skewed node as
// MemS, opens it, hands each rotation the skewed child OPEN, and turns the
// rotation's MemS result back into Mem.
// @ requires owns(MemS(node))
// @ requires sortedS(node)
// @ requires HS(node) <= HCap() + 1
// @ requires HS(node) > 0
// @ requires SS(node) <= MaxSize()
// @ requires forall k string :: {inTreeS(node, k)} inTreeS(node, k) == (unfolding acc(MemS(node), wildcard) in (inTree(node.leftNode, k) || inTree(node.rightNode, k)))
// @ ensures  newSelf != nil && owns(Mem(newSelf))
// @ ensures  sorted(newSelf)
// @ ensures  S(newSelf) == old(SS(node))
// @ ensures  H(newSelf) <= old(HS(node))
// @ ensures  old(-1 <= BalS(node) && BalS(node) <= 1) ==> H(newSelf) == old(HS(node))
// @ ensures  H(newSelf) >= old(HS(node)) - 1
// @ ensures  forall k string :: {inTree(newSelf, k)} inTree(newSelf, k) == old(inTreeS(node, k))
// @ ensures  forall k string :: {valueAt(newSelf, k)} same(valueAt(newSelf, k), old(valueAtS(node, k)))
// @ ensures  minKey(newSelf) == old(minKeyS(node))
// @ ensures  maxKey(newSelf) == old(maxKeyS(node))
// @ ensures  old(noNilS(node)) ==> noNil(newSelf)
// @ decreases
func (node *Node) balance() (newSelf *Node) {
	// @ assert forall k string :: {inTreeS(node, k)} inTreeS(node, k) == (unfolding acc(MemS(node), wildcard) in (inTree(node.leftNode, k) || inTree(node.rightNode, k)))
	// @ assert forall k string :: {valueAtS(node, k)} same(valueAtS(node, k), (unfolding acc(MemS(node), wildcard) in ite(inTree(node.leftNode, k), valueAt(node.leftNode, k), valueAt(node.rightNode, k))))
	// @ unfold owns(MemS(node))
	// @ label B0
	// @ assert sorted(node.leftNode) && sorted(node.rightNode)
	// @ assert strLt(maxKey(node.leftNode), node.key) && minKey(node.rightNode) == node.key
	// @ assert -2 <= H(node.leftNode) - H(node.rightNode) && H(node.leftNode) - H(node.rightNode) <= 2
	balance := node.calcBalance()
	// @ assert forall k string :: {inTree(node.leftNode, k)} inTree(node.leftNode, k) == old[B0](inTree(node.leftNode, k))
	// @ assert forall k string :: {valueAt(node.leftNode, k)} same(valueAt(node.leftNode, k), old[B0](valueAt(node.leftNode, k)))
	// @ assert forall k string :: {valueAt(node.rightNode, k)} same(valueAt(node.rightNode, k), old[B0](valueAt(node.rightNode, k)))
	if balance > 1 {
		// @ assert forall k string :: {inTree(node.leftNode.leftNode, k)} inTree(node.leftNode, k) == (unfolding acc(Mem(node.leftNode), wildcard) in (inTree(node.leftNode.leftNode, k) || inTree(node.leftNode.rightNode, k)))
		// @ assert forall k string :: {inTree(node.leftNode.leftNode, k)} same(valueAt(node.leftNode, k), (unfolding acc(Mem(node.leftNode), wildcard) in ite(inTree(node.leftNode.leftNode, k), valueAt(node.leftNode.leftNode, k), valueAt(node.leftNode.rightNode, k))))
		// @ unfold owns(Mem(node.leftNode))
		// @ label BL1
		// @ assert forall k string :: {inTree(node.leftNode.leftNode, k)} (inTree(node.leftNode.leftNode, k) || inTree(node.leftNode.rightNode, k)) == old[B0](inTree(node.leftNode, k))
		// @ assert forall k string :: {inTree(node.leftNode.leftNode, k)} inTree(node.leftNode.leftNode, k) == old[BL1](inTree(node.leftNode.leftNode, k))
		// @ assert forall k string :: {inTree(node.leftNode.rightNode, k)} inTree(node.leftNode.rightNode, k) == old[BL1](inTree(node.leftNode.rightNode, k))
		// @ assert forall k string :: {valueAt(node.leftNode.leftNode, k)} same(valueAt(node.leftNode.leftNode, k), old[BL1](valueAt(node.leftNode.leftNode, k)))
		// @ assert forall k string :: {valueAt(node.leftNode.rightNode, k)} same(valueAt(node.leftNode.rightNode, k), old[BL1](valueAt(node.leftNode.rightNode, k)))
		if node.getLeftNode().calcBalance() >= 0 {
			// Left Left Case
			// @ fold owns(Mem(node.leftNode))
			// @ assert forall k string :: {inTree(node.leftNode, k)} inTree(node.leftNode, k) == (unfolding acc(Mem(node.leftNode), wildcard) in (inTree(node.leftNode.leftNode, k) || inTree(node.leftNode.rightNode, k)))
			// @ assert forall k string :: {valueAt(node.leftNode, k)} same(valueAt(node.leftNode, k), (unfolding acc(Mem(node.leftNode), wildcard) in ite(inTree(node.leftNode.leftNode, k), valueAt(node.leftNode.leftNode, k), valueAt(node.leftNode.rightNode, k))))
			// @ assert forall k string :: {inTree(node.leftNode, k)} inTree(node.leftNode, k) == old[B0](inTree(node.leftNode, k))
			// @ assert forall k string :: {valueAt(node.leftNode, k)} same(valueAt(node.leftNode, k), old[B0](valueAt(node.leftNode, k)))
			// @ raw memToSkew(node.Node_leftNode)
			// @ assert forall k string :: {inTreeS(node.leftNode, k)} inTreeS(node.leftNode, k) == old[B0](inTree(node.leftNode, k))
			// @ assert forall k string :: {valueAtS(node.leftNode, k)} same(valueAtS(node.leftNode, k), old[B0](valueAt(node.leftNode, k)))
			// @ after assert forall k string :: {inTreeS(newSelf, k)} inTreeS(newSelf, k) == old(inTreeS(node, k))
			// @ after assert forall k string :: {valueAtS(newSelf, k)} same(valueAtS(newSelf, k), old(valueAtS(node, k)))
			// @ after raw skewToMem(newSelf)
			// @ after assert forall k string :: {inTree(newSelf, k)} inTree(newSelf, k) == old(inTreeS(node, k))
			// @ after assert forall k string :: {valueAt(newSelf, k)} same(valueAt(newSelf, k), old(valueAtS(node, k)))
			return node.rotateRight()
		} else {
			// Left Right Case
			left := node.getLeftNode()
			// @ raw memToSkew(left.Node_rightNode)
			// @ assert forall k string :: {inTreeS(left.rightNode, k)} inTreeS(left.rightNode, k) == old[BL1](inTree(left.rightNode, k))
			// @ assert forall k string :: {valueAtS(left.rightNode, k)} same(valueAtS(left.rightNode, k), old[BL1](valueAt(left.rightNode, k)))
			// @ assert forall k string :: {inTreeS(left.rightNode, k)} (inTree(left.leftNode, k) || inTreeS(left.rightNode, k)) == old[B0](inTree(left, k))
			node.leftNode = left.rotateLeft()
			// @ assert forall k string :: {inTreeS(node.leftNode, k)} inTreeS(node.leftNode, k) == old[B0](inTree(left, k))
			// @ assert forall k string :: {valueAtS(node.leftNode, k)} same(valueAtS(node.leftNode, k), old[B0](valueAt(left, k)))
			// @ assert HS(node.leftNode) <= H(node.rightNode) + 2
			// @ after assert forall k string :: {inTreeS(newSelf, k)} inTreeS(newSelf, k) == old(inTreeS(node, k))
			// @ after assert forall k string :: {valueAtS(newSelf, k)} same(valueAtS(newSelf, k), old(valueAtS(node, k)))
			// @ after raw skewToMem(newSelf)
			// @ after assert forall k string :: {inTree(newSelf, k)} inTree(newSelf, k) == old(inTreeS(node, k))
			// @ after assert forall k string :: {valueAt(newSelf, k)} same(valueAt(newSelf, k), old(valueAtS(node, k)))
			return node.rotateRight()
		}
	}
	if balance < -1 {
		// @ assert forall k string :: {inTree(node.rightNode.leftNode, k)} inTree(node.rightNode, k) == (unfolding acc(Mem(node.rightNode), wildcard) in (inTree(node.rightNode.leftNode, k) || inTree(node.rightNode.rightNode, k)))
		// @ assert forall k string :: {inTree(node.rightNode.leftNode, k)} same(valueAt(node.rightNode, k), (unfolding acc(Mem(node.rightNode), wildcard) in ite(inTree(node.rightNode.leftNode, k), valueAt(node.rightNode.leftNode, k), valueAt(node.rightNode.rightNode, k))))
		// @ unfold owns(Mem(node.rightNode))
		// @ label BR1
		// @ assert forall k string :: {inTree(node.rightNode.leftNode, k)} (inTree(node.rightNode.leftNode, k) || inTree(node.rightNode.rightNode, k)) == old[B0](inTree(node.rightNode, k))
		// @ assert forall k string :: {inTree(node.rightNode.leftNode, k)} inTree(node.rightNode.leftNode, k) == old[BR1](inTree(node.rightNode.leftNode, k))
		// @ assert forall k string :: {inTree(node.rightNode.rightNode, k)} inTree(node.rightNode.rightNode, k) == old[BR1](inTree(node.rightNode.rightNode, k))
		// @ assert forall k string :: {valueAt(node.rightNode.leftNode, k)} same(valueAt(node.rightNode.leftNode, k), old[BR1](valueAt(node.rightNode.leftNode, k)))
		// @ assert forall k string :: {valueAt(node.rightNode.rightNode, k)} same(valueAt(node.rightNode.rightNode, k), old[BR1](valueAt(node.rightNode.rightNode, k)))
		if node.getRightNode().calcBalance() <= 0 {
			// Right Right Case
			// @ fold owns(Mem(node.rightNode))
			// @ assert forall k string :: {inTree(node.rightNode, k)} inTree(node.rightNode, k) == (unfolding acc(Mem(node.rightNode), wildcard) in (inTree(node.rightNode.leftNode, k) || inTree(node.rightNode.rightNode, k)))
			// @ assert forall k string :: {valueAt(node.rightNode, k)} same(valueAt(node.rightNode, k), (unfolding acc(Mem(node.rightNode), wildcard) in ite(inTree(node.rightNode.leftNode, k), valueAt(node.rightNode.leftNode, k), valueAt(node.rightNode.rightNode, k))))
			// @ assert forall k string :: {inTree(node.rightNode, k)} inTree(node.rightNode, k) == old[B0](inTree(node.rightNode, k))
			// @ assert forall k string :: {valueAt(node.rightNode, k)} same(valueAt(node.rightNode, k), old[B0](valueAt(node.rightNode, k)))
			// @ raw memToSkew(node.Node_rightNode)
			// @ assert forall k string :: {inTreeS(node.rightNode, k)} inTreeS(node.rightNode, k) == old[B0](inTree(node.rightNode, k))
			// @ assert forall k string :: {valueAtS(node.rightNode, k)} same(valueAtS(node.rightNode, k), old[B0](valueAt(node.rightNode, k)))
			// @ after assert forall k string :: {inTreeS(newSelf, k)} inTreeS(newSelf, k) == old(inTreeS(node, k))
			// @ after assert forall k string :: {valueAtS(newSelf, k)} same(valueAtS(newSelf, k), old(valueAtS(node, k)))
			// @ after raw skewToMem(newSelf)
			// @ after assert forall k string :: {inTree(newSelf, k)} inTree(newSelf, k) == old(inTreeS(node, k))
			// @ after assert forall k string :: {valueAt(newSelf, k)} same(valueAt(newSelf, k), old(valueAtS(node, k)))
			return node.rotateLeft()
		} else {
			// Right Left Case
			right := node.getRightNode()
			// @ raw memToSkew(right.Node_leftNode)
			// @ assert forall k string :: {inTreeS(right.leftNode, k)} inTreeS(right.leftNode, k) == old[BR1](inTree(right.leftNode, k))
			// @ assert forall k string :: {valueAtS(right.leftNode, k)} same(valueAtS(right.leftNode, k), old[BR1](valueAt(right.leftNode, k)))
			// @ assert forall k string :: {inTreeS(right.leftNode, k)} (inTreeS(right.leftNode, k) || inTree(right.rightNode, k)) == old[B0](inTree(right, k))
			node.rightNode = right.rotateRight()
			// @ assert forall k string :: {inTreeS(node.rightNode, k)} inTreeS(node.rightNode, k) == old[B0](inTree(right, k))
			// @ assert forall k string :: {valueAtS(node.rightNode, k)} same(valueAtS(node.rightNode, k), old[B0](valueAt(right, k)))
			// @ assert HS(node.rightNode) <= H(node.leftNode) + 2
			// @ after assert forall k string :: {inTreeS(newSelf, k)} inTreeS(newSelf, k) == old(inTreeS(node, k))
			// @ after assert forall k string :: {valueAtS(newSelf, k)} same(valueAtS(newSelf, k), old(valueAtS(node, k)))
			// @ after raw skewToMem(newSelf)
			// @ after assert forall k string :: {inTree(newSelf, k)} inTree(newSelf, k) == old(inTreeS(node, k))
			// @ after assert forall k string :: {valueAt(newSelf, k)} same(valueAt(newSelf, k), old(valueAtS(node, k)))
			return node.rotateLeft()
		}
	}
	// Nothing changed
	// @ assert -1 <= H(node.leftNode) - H(node.rightNode) && H(node.leftNode) - H(node.rightNode) <= 1
	// @ assert forall k string :: {inTree(node.leftNode, k)} (inTree(node.leftNode, k) || inTree(node.rightNode, k)) == old[B0](inTree(node.leftNode, k) || inTree(node.rightNode, k))
	// @ assert forall k string :: {inTree(node.leftNode, k)} same(ite(inTree(node.leftNode, k), valueAt(node.leftNode, k), valueAt(node.rightNode, k)), old[B0](ite(inTree(node.leftNode, k), valueAt(node.leftNode, k), valueAt(node.rightNode, k))))
	// @ fold owns(Mem(node))
	// @ assert forall k string :: {valueAt(node, k)} same(valueAt(node, k), (unfolding acc(Mem(node), wildcard) in ite(inTree(node.leftNode, k), valueAt(node.leftNode, k), valueAt(node.rightNode, k))))
	// @ assert forall k string :: {inTree(node, k)} inTree(node, k) == (unfolding acc(Mem(node), wildcard) in (inTree(node.leftNode, k) || inTree(node.rightNode, k)))
	// @ assert forall k string :: {inTree(node, k)} inTree(node, k) == old(inTreeS(node, k))
	// @ assert forall k string :: {valueAt(node, k)} same(valueAt(node, k), old(valueAtS(node, k)))
	return node
}

// A fresh leaf: height 0 and size 1, so Mem's implication about children
// is vacuous and the fold needs nothing from the caller.
// @ ensures result != nil && owns(Mem(result)) && H(result) == 0 && S(result) == 1
// @ ensures forall k string :: {inTree(result, k)} inTree(result, k) == (k == key)
// @ ensures forall k string :: {valueAt(result, k)} same(valueAt(result, k), ite(k == key, value, nil))
// @ ensures sorted(result) && minKey(result) == key && maxKey(result) == key
// @ ensures value != nil ==> noNil(result)
// @ decreases
func NewNode(key string, value any) *Node {
	// @ after fold owns(Mem(res0))
	return &Node{
		key:    key,
		value:  value,
		height: 0,
		size:   1,
	}
}

// A three-leaf open node, one rotation, and the value a key still has.
// @ decreases
func rotateCaller() {
	vb := any("vb")
	a := &Node{key: "a", value: any("va"), height: 0, size: 1}
	b := NewNode("b", vb)
	// @ assert inTree(b, "b")
	// @ assert same(valueAt(b, "b"), vb)
	c := &Node{key: "c", value: any("vc"), height: 0, size: 1}
	// @ fold owns(Mem(a))
	// @ fold owns(Mem(c))
	// @ assert !inTree(a, "b")
	left := &Node{key: "b", height: 1, size: 2, leftNode: a, rightNode: b}
	// @ fold owns(Mem(left))
	// @ assert same(valueAt(left, "b"), vb)
	root := &Node{key: "c", height: 2, size: 3, leftNode: left, rightNode: c}
	// @ assert sorted(left)
	// @ assert maxKey(left) == "b"
	// @ assert sorted(c)
	// @ assert minKey(c) == "c"
	// @ raw memToSkew(left)
	// @ assert sortedS(left)
	// @ assert maxKeyS(left) == "b"
	// @ assert strLt(maxKeyS(left), root.key)
	// @ label preCall
	out := root.rotateRight()
	// @ assert same(valueAtS(out, "b"), vb)
	// @ unfold owns(MemS(out))
	// @ assert sorted(out.leftNode)
	// @ assert sorted(out.rightNode)
	// @ assert strLt(maxKey(out.leftNode), out.key)
	// @ assert minKey(out.rightNode) == out.key
	// @ assert minKey(out.leftNode) == "a"
	// @ assert maxKey(out.rightNode) == "c"
	// @ assert same(ite(inTree(out.leftNode, "b"), valueAt(out.leftNode, "b"), valueAt(out.rightNode, "b")), vb)
	// @ fold owns(MemS(out))
}
