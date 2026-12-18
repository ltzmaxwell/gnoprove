# avlwrite_balance_drop.gno: a selection of corpus avl_read.gno plus its twin edit.
package: avlwrite
decls: Node use Tree Node.getLeftNode Node.getRightNode Node._copy maxInt8 Node.calcHeightAndSize Node.rotateRight Node.rotateLeft Node.calcBalance Node.balance NewNode

=== edit
			// @ assert HS(node.leftNode) <= H(node.rightNode) + 2
			// @ after assert forall k string :: {inTreeS(newSelf, k)} inTreeS(newSelf, k) == old(inTreeS(node, k))
			// @ after assert forall k string :: {valueAtS(newSelf, k)} same(valueAtS(newSelf, k), old(valueAtS(node, k)))
			// @ after raw skewToMem(newSelf)
			// @ after assert forall k string :: {inTree(newSelf, k)} inTree(newSelf, k) == old(inTreeS(node, k))
			// @ after assert forall k string :: {valueAt(newSelf, k)} same(valueAt(newSelf, k), old(valueAtS(node, k)))
			return node.rotateRight()
=== new
			// @ assert HS(node.leftNode) <= H(node.rightNode) + 2
			// @ after assert forall k string :: {inTreeS(newSelf, k)} inTreeS(newSelf, k) == old(inTreeS(node, k))
			// @ after assert forall k string :: {valueAtS(newSelf, k)} same(valueAtS(newSelf, k), old(valueAtS(node, k)))
			// @ after raw skewToMem(newSelf)
			// @ after assert forall k string :: {inTree(newSelf, k)} inTree(newSelf, k) == old(inTreeS(node, k))
			// @ after assert forall k string :: {valueAt(newSelf, k)} same(valueAt(newSelf, k), old(valueAtS(node, k)))
			return node.leftNode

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
