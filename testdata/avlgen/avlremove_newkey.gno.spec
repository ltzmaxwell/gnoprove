# avlremove_newkey.gno: a selection of corpus avl_read.gno plus its twin edit.
package: avlremove
decls: Node use Tree Node.getLeftNode Node.getRightNode Node._copy maxInt8 Node.calcHeightAndSize Node.rotateRight Node.rotateLeft Node.calcBalance Node.balance Node.Remove

=== edit
				return node.rightNode, node.key, value, true
=== new
				return node.rightNode, "", value, true

