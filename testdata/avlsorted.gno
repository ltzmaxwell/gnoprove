package avlsorted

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

// A concrete sorted tree: the unbounded order is established from the key
// ranges, and the lemma back to `ordered` turns it into a search tree.
func lemmas() bool {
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
	// @ assert sorted(root)
	// @ assert noNil(root)
	// @ assert minKey(root) == "a"
	// @ assert maxKey(root) == "c"
	// @ assert minLeMax(root)
	// @ assert inTreeMin(root)
	// @ assert sortedOrd(root, "", false, "", false)
	// @ assert ordered(root, "", false, "", false)
	// @ assert inTree(root, "b")
	return true
}
