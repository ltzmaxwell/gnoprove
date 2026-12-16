package avlwrite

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
// @ requires owns(node.leftNode) && owns(node.rightNode)
// @ requires node.leftNode != nil && node.rightNode != nil
// @ requires owns(Mem(node.leftNode)) && owns(Mem(node.rightNode))
// @ ensures  owns(node.height) && owns(node.size)
// @ ensures  owns(node.leftNode) && owns(node.rightNode)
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
	node.leftNode, node.rightNode = node.rightNode, node.leftNode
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
