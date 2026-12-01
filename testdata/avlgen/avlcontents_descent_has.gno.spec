# avlcontents_descent_has.gno: a selection of corpus avl_read.gno plus its twin edit.
package: avlcontents
decls: Node Tree use Node.Has Node.getLeftNode Node.getRightNode Node.Get

=== edit
		// @ fold acc(Mem(node), 1/2)
		return false
	} else {
		if key < node.key {
=== new
		// @ fold acc(Mem(node), 1/2)
		return false
	} else {
		if node.key < key {
