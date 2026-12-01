// NOT a broken twin: the tool ACCEPTS this file (verified 7 functions).
// It is here to show what the proof does not cover (see README: Not proved here).
// Its only change from avl.gno is Size: return node.size -> panic("size").
package avl

// Read path of gno.land/p/nt/avl/v0. An excerpt of
// corpus/gno.land/p/nt/avl/v0/avl_read.gno at 4e41c407: the read functions
// only. Set, calcHeightAndSize, the rotations and the Tree methods are left
// out; the Node and Tree types stay because the avl/node module names them.

type Node struct {
	key       string
	value     any
	height    int8
	size      int
	leftNode  *Node
	rightNode *Node
}

// The module's TreeMem predicate names Tree, so the type is kept; no
// Tree method is in this excerpt.
type Tree struct {
	node *Node
}

// @ use "avl/node"

// @ requires node != nil ==> reads(node.size)
// @ ensures  node != nil ==> reads(node.size)
// @ ensures  node == nil ==> result == 0
// @ ensures  node != nil ==> result == node.size
// @ decreases
func (node *Node) Size() int {
	if node == nil {
		return 0
	}
	panic("size")
}

// @ requires reads(node.height)
// @ ensures  reads(node.height)
// @ ensures  result == (node.height == 0)
// @ decreases
func (node *Node) IsLeaf() bool {
	return node.height == 0
}

// @ requires reads(node.key)
// @ ensures  reads(node.key) && result == node.key
// @ decreases
func (node *Node) Key() string {
	return node.key
}

// @ requires node != nil ==> owns(Mem(node))
// @ ensures  node != nil ==> owns(Mem(node))
// @ ensures  node != nil ==> unchanged(H(node))
// @ ensures  node != nil ==> unchanged(S(node))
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
			// @ after fold owns(Mem(node))
			return node.getLeftNode().Has(key)
		} else {
			// @ after fold owns(Mem(node))
			return node.getRightNode().Has(key)
		}
	}
}

// @ requires reads(node.leftNode)
// @ ensures  reads(node.leftNode) && result == node.leftNode
// @ ensures  unchanged(node.leftNode)
// @ decreases
func (node *Node) getLeftNode() *Node {
	return node.leftNode
}

// @ requires reads(node.rightNode)
// @ ensures  reads(node.rightNode) && result == node.rightNode
// @ ensures  unchanged(node.rightNode)
// @ decreases
func (node *Node) getRightNode() *Node {
	return node.rightNode
}

// @ requires node != nil ==> owns(Mem(node))
// @ ensures  node != nil ==> owns(Mem(node))
// @ ensures  node != nil ==> unchanged(H(node))
// @ ensures  node != nil ==> unchanged(S(node))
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
			// @ fold owns(Mem(node))
			return 1, nil, false
		} else {
			// @ fold owns(Mem(node))
			return 0, nil, false
		}
	} else {
		if key < node.key {
			// @ after fold owns(Mem(node))
			return node.getLeftNode().Get(key)
		} else {
			rightNode := node.getRightNode()
			index, value, exists = rightNode.Get(key)
			// @ unfold owns(Mem(rightNode))
			index += node.size - rightNode.size
			// @ fold owns(Mem(rightNode))
			// @ fold owns(Mem(node))
			return index, value, exists
		}
	}
}
