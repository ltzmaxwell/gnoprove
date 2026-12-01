# avlbal_norotate.gno: a selection of corpus avl_read.gno plus its twin edit.
package: avlwrite
decls: Node use Tree Node.getLeftNode Node.getRightNode Node._copy maxInt8 Node.calcHeightAndSize Node.rotateRight Node.rotateLeft Node.calcBalance Node.balance NewNode

=== edit
	if balance > 1 {
=== new
	if false {
=== edit
	// Nothing changed
	// @ assert -1 <= H(node.leftNode) - H(node.rightNode) && H(node.leftNode) - H(node.rightNode) <= 1
=== new
	// Nothing changed
=== append
