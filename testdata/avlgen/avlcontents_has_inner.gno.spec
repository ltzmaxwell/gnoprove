# avlcontents_has_inner.gno: a selection of corpus avl_read.gno plus its twin edit.
package: avlcontents
decls: Node Tree use Node.Has Node.getLeftNode Node.getRightNode Node.Get

=== edit
	if node.key == key {
		// @ fold acc(Mem(node), 1/2)
		return true
	}
=== new
	if node.key == key {
		leaf := node.height == 0
		// @ fold acc(Mem(node), 1/2)
		return leaf
	}
