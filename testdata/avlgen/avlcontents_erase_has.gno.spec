# avlcontents_erase_has.gno: a selection of corpus avl_read.gno plus its twin edit.
package: avlcontents
decls: Node Tree use Node.Has Node.getLeftNode Node.getRightNode Node.Get

=== edit-all
acc(Mem(node), 1/2)
=== new
owns(Mem(node))

=== edit-all
acc(Mem(rightNode), 1/2)
=== new
owns(Mem(rightNode))

=== edit
		// @ fold owns(Mem(node))
		return true
=== new
		node.value = nil
		// @ fold owns(Mem(node))
		return true
