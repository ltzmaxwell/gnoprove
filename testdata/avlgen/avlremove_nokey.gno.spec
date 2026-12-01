# avlremove_nokey.gno: a selection of corpus avl_read.gno plus its twin edit.
package: avlremove
decls: Node use Tree Node.getLeftNode Node.getRightNode Node._copy maxInt8 Node.calcHeightAndSize Node.rotateRight Node.rotateLeft Node.calcBalance Node.balance Node.Remove

=== edit
			if newKey != "" {
				node.key = newKey
			}

=== new
