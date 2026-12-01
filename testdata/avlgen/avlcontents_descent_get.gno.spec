# avlcontents_descent_get.gno: a selection of corpus avl_read.gno plus its twin edit.
package: avlcontents
decls: Node Tree use Node.Has Node.getLeftNode Node.getRightNode Node.Get

=== edit
		}
	} else {
		if key < node.key {
			// @ assert inTreeBounds(node.rightNode, key, node.key, true, "", false)
=== new
		}
	} else {
		if node.key < key {
			// @ assert inTreeBounds(node.rightNode, key, node.key, true, "", false)
