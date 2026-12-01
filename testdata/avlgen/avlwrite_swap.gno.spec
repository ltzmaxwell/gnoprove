# avlwrite_swap.gno: a selection of corpus avl_read.gno plus its twin edit.
package: avlwrite
decls: Node Tree use Node.getLeftNode Node.getRightNode maxInt8 Node.calcHeightAndSize

=== edit
// @ requires owns(node.height) && owns(node.size)
// @ requires reads(node.leftNode) && reads(node.rightNode)
=== new
// @ requires owns(node.height) && owns(node.size)
// @ requires owns(node.leftNode) && owns(node.rightNode)

=== edit
// @ ensures  owns(node.height) && owns(node.size)
// @ ensures  reads(node.leftNode) && reads(node.rightNode)
=== new
// @ ensures  owns(node.height) && owns(node.size)
// @ ensures  owns(node.leftNode) && owns(node.rightNode)

=== edit
	node.size = node.getLeftNode().size + node.getRightNode().size
=== new
	node.size = node.getLeftNode().size + node.getRightNode().size
	node.leftNode, node.rightNode = node.rightNode, node.leftNode

=== append

