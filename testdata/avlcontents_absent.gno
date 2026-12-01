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

// A two-leaf tree: root "b" over leaves "a" and "c". The absent key "zz"
// has no value, and the read path now returns nil rather than a leaf's value.
// @ decreases
func absent() {
	a := &Node{key: "a", value: any("va"), height: 0, size: 1}
	c := &Node{key: "c", value: any("vc"), height: 0, size: 1}
	// @ fold owns(Mem(a))
	// @ fold owns(Mem(c))
	root := &Node{key: "b", value: any("vb"), height: 1, size: 2, leftNode: a, rightNode: c}
	// @ fold owns(Mem(root))
	// @ assert valueAt(root, "zz") == nil
}
