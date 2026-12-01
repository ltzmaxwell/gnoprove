# avlwrite_newnode.gno: a selection of corpus avl_read.gno plus its twin edit.
package: avlwrite
decls: Node Tree use Node._copy Node.getLeftNode Node.getRightNode maxInt8 Node.calcHeightAndSize Node.calcBalance Node.rotateRight Node.rotateLeft Node.balance NewNode

=== edit
		key:    key,
=== new
		key:    key + "x",

=== append

