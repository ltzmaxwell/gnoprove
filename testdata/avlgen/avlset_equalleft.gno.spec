# avlset_equalleft.gno: a selection of corpus avl_read.gno plus its twin edit.
package: avlset
decls: Node use Node.Has Node.Get Tree Node.getLeftNode Node.getRightNode Node._copy maxInt8 Node.calcHeightAndSize Node.rotateRight Node.rotateLeft Node.calcBalance Node.balance NewNode Node.Set

=== edit
		// @raw assert minKey(node_l.Node_rightNode) == node_l.Node_key
		if key < node.key {
=== new
		// @raw assert minKey(node_l.Node_rightNode) == node_l.Node_key
		if key <= node.key {

=== append
// A sorted two-leaf node: Set a new key, then a key already present.
// @ decreases
func setCaller() {
	va := any("va")
	vb := any("vb")
	vc := any("vc")
	vb2 := any("vb2")
	left := NewNode("a", va)
	right := NewNode("b", vb)
	node := &Node{key: "b", height: 1, size: 2, leftNode: left, rightNode: right}
	// @ fold owns(Mem(node))
	// @ unfold owns(Mem(node))
	// @ assert inTree(left, "a")
	// @ assert same(valueAt(left, "a"), va)
	// @ assert inTree(right, "b")
	// @ assert same(valueAt(right, "b"), vb)
	// @ assert !inTree(left, "c")
	// @ assert !inTree(right, "c")
	// @ fold owns(Mem(node))
	// @ assert sorted(node)
	// @ assert inTree(node, "a")
	// @ assert inTree(node, "b")
	// @ assert same(valueAt(node, "a"), va)
	// @ assert !inTree(node, "c")
	// @ label preNew
	first, updated := node.Set("c", vc)
	// @ assert !updated
	// @ assert sorted(first)
	// @ assert inTree(first, "a")
	// @ assert inTree(first, "c")
	// @ assert same(valueAt(first, "a"), va)
	// @ assert same(valueAt(first, "c"), vc)
	// @ assert inTree(first, "b")
	// @ assert same(valueAt(first, "b"), vb)
	second, dupd := first.Set("b", vb2)
	// @ assert dupd
	// @ assert sorted(second)
	// @ assert inTree(second, "a")
	// @ assert same(valueAt(second, "a"), va)
	// @ assert same(valueAt(second, "b"), vb2)
}
