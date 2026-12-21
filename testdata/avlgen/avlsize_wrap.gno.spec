# avlsize_wrap.gno: a selection of corpus avl_read.gno plus its twin edit.
package: avlwrite
decls: Node use Tree Node.getLeftNode Node.getRightNode Node._copy maxInt8 Node.calcHeightAndSize Node.rotateRight Node.rotateLeft Node.calcBalance Node.balance NewNode

=== edit
// @ decreases
// @ requires S(node.leftNode) + S(node.rightNode) <= MaxSize()
// @ requires maxH(node.leftNode, node.rightNode) + 1 <= 127
=== new
// @ decreases
// @ requires maxH(node.leftNode, node.rightNode) + 1 <= 127

=== append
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
