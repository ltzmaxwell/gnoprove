# avlcontents_wrong_answer.gno: a selection of corpus avl_read.gno plus its twin edit.
package: avlcontents
decls: Node Tree use Node.Has Node.getLeftNode Node.getRightNode Node.Get

=== edit
			return 0, node.value, true
=== new
			return 0, nil, false
