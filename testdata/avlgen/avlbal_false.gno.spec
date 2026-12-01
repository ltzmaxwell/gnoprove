# avlbal_false.gno: a selection of corpus avl_read.gno plus its twin edit.
package: avlwrite
decls: Node use Tree Node.getLeftNode Node.getRightNode Node._copy maxInt8 Node.calcHeightAndSize Node.rotateRight Node.rotateLeft Node.calcBalance Node.balance NewNode

=== edit
	// @ unfold owns(MemS(node))
	// @ label B0
=== new
	// @ unfold owns(MemS(node))
	// @ assert false
	// @ label B0

=== append
