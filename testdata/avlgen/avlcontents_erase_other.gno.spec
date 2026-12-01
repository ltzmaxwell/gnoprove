# avlcontents_erase_other.gno: a selection of corpus avl_read.gno plus its twin edit.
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
		} else if node.key < key {
			// @ fold owns(Mem(node))
			return 1, nil, false
=== new
		} else if node.key < key {
			node.value = nil
			// @ fold owns(Mem(node))
			return 1, nil, false

=== edit
		} else {
			// @ fold owns(Mem(node))
			return 0, nil, false
=== new
		} else {
			node.value = nil
			// @ fold owns(Mem(node))
			return 0, nil, false
