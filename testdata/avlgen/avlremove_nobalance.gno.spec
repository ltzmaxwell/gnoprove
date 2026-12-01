# avlremove_nobalance.gno: a selection of corpus avl_read.gno plus its twin edit.
package: avlremove
decls: Node use Tree Node.getLeftNode Node.getRightNode Node._copy maxInt8 Node.calcHeightAndSize Node.rotateRight Node.rotateLeft Node.calcBalance Node.balance Node.Remove

=== edit
			node = node.balance()
			// @ after raw assert (forall k: Seq[Int] :: {inTree(newNode, k)} inTree(newNode, k) == (k != key && old[pre](inTree(node, k))))
			// @ after raw assert (forall k: Seq[Int] :: {valueAt(newNode, k)} valueAt(newNode, k) == (k == key ? null : old[pre](valueAt(node, k))))
			// @ after raw assert minKey(newNode) == old[pre](minKey(node))
			// @ after raw assert !(strLt(old[pre](maxKey(node)), maxKey(newNode)))
			// @ after raw assert !(strLt(minKey(node_l), old[pre](minKey(node))))
			return node, "", value, true
=== new
			return node, "", value, true

=== edit
			// @raw assert strLt(maxKey(node_l.Node_leftNode), node_l.Node_key)
			// @raw assert minKey(node_l.Node_rightNode) == node_l.Node_key
			// @raw fold acc(MemS(node_l))
=== new
			// @raw assert strLt(maxKey(node_l.Node_leftNode), node_l.Node_key)
			// @raw assert minKey(node_l.Node_rightNode) == node_l.Node_key
			// @raw fold acc(Mem(node_l))

