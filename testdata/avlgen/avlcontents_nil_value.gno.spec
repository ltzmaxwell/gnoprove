# avlcontents_nil_value.gno: a selection of corpus avl_read.gno plus its twin edit.
package: avlcontents
decls: Node Tree use Node.Has Node.getLeftNode Node.getRightNode Node.Get

=== edit
		} else if node.key < key {
			// @ fold acc(Mem(node), 1/2)
			return 1, nil, false
=== new
		} else if node.key < key {
			// @ after fold acc(Mem(node), 1/2)
			return 1, node.value, false
