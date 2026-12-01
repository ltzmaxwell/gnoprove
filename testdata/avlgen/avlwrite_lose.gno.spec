# avlwrite_lose.gno: a selection of corpus avl_read.gno plus its twin edit.
package: avlwrite
decls: Node Tree use Node._copy Node.getLeftNode Node.getRightNode maxInt8 Node.calcHeightAndSize Node.calcBalance Node.rotateRight Node.rotateLeft Node.balance NewNode

=== edit
	_lrCached := _l.rightNode
=== new
	_lrCached := NewNode("", nil)

=== edit
	// @ assert node.leftNode == l.rightNode
	// @ assert strLt(maxKey(node.leftNode), node.key)
=== new
=== append

