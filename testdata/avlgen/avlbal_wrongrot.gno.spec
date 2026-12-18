# avlbal_wrongrot.gno: a selection of corpus avl_read.gno plus its twin edit.
package: avlwrite
decls: Node use Tree Node.getLeftNode Node.getRightNode Node._copy maxInt8 Node.calcHeightAndSize Node.rotateRight Node.rotateLeft Node.calcBalance Node.balance NewNode

=== edit
			// Left Left Case
			// @ fold owns(Mem(node.leftNode))
			// @ assert forall k string :: {inTree(node.leftNode, k)} inTree(node.leftNode, k) == (unfolding acc(Mem(node.leftNode), wildcard) in (inTree(node.leftNode.leftNode, k) || inTree(node.leftNode.rightNode, k)))
			// @ assert forall k string :: {valueAt(node.leftNode, k)} same(valueAt(node.leftNode, k), (unfolding acc(Mem(node.leftNode), wildcard) in ite(inTree(node.leftNode.leftNode, k), valueAt(node.leftNode.leftNode, k), valueAt(node.leftNode.rightNode, k))))
			// @ assert forall k string :: {inTree(node.leftNode, k)} inTree(node.leftNode, k) == old[B0](inTree(node.leftNode, k))
			// @ assert forall k string :: {valueAt(node.leftNode, k)} same(valueAt(node.leftNode, k), old[B0](valueAt(node.leftNode, k)))
			// @ raw memToSkew(node.Node_leftNode)
			// @ assert forall k string :: {inTreeS(node.leftNode, k)} inTreeS(node.leftNode, k) == old[B0](inTree(node.leftNode, k))
			// @ assert forall k string :: {valueAtS(node.leftNode, k)} same(valueAtS(node.leftNode, k), old[B0](valueAt(node.leftNode, k)))
			// @ after assert forall k string :: {inTreeS(newSelf, k)} inTreeS(newSelf, k) == old(inTreeS(node, k))
			// @ after assert forall k string :: {valueAtS(newSelf, k)} same(valueAtS(newSelf, k), old(valueAtS(node, k)))
			// @ after raw skewToMem(newSelf)
			// @ after assert forall k string :: {inTree(newSelf, k)} inTree(newSelf, k) == old(inTreeS(node, k))
			// @ after assert forall k string :: {valueAt(newSelf, k)} same(valueAt(newSelf, k), old(valueAtS(node, k)))
			return node.rotateRight()
=== new
			// Left Left Case
			// @ fold owns(Mem(node.leftNode))
			// @ assert forall k string :: {inTree(node.leftNode, k)} inTree(node.leftNode, k) == (unfolding acc(Mem(node.leftNode), wildcard) in (inTree(node.leftNode.leftNode, k) || inTree(node.leftNode.rightNode, k)))
			// @ assert forall k string :: {valueAt(node.leftNode, k)} same(valueAt(node.leftNode, k), (unfolding acc(Mem(node.leftNode), wildcard) in ite(inTree(node.leftNode.leftNode, k), valueAt(node.leftNode.leftNode, k), valueAt(node.leftNode.rightNode, k))))
			// @ assert forall k string :: {inTree(node.leftNode, k)} inTree(node.leftNode, k) == old[B0](inTree(node.leftNode, k))
			// @ assert forall k string :: {valueAt(node.leftNode, k)} same(valueAt(node.leftNode, k), old[B0](valueAt(node.leftNode, k)))
			// @ raw memToSkew(node.Node_leftNode)
			// @ assert forall k string :: {inTreeS(node.leftNode, k)} inTreeS(node.leftNode, k) == old[B0](inTree(node.leftNode, k))
			// @ assert forall k string :: {valueAtS(node.leftNode, k)} same(valueAtS(node.leftNode, k), old[B0](valueAt(node.leftNode, k)))
			// @ after assert forall k string :: {inTreeS(newSelf, k)} inTreeS(newSelf, k) == old(inTreeS(node, k))
			// @ after assert forall k string :: {valueAtS(newSelf, k)} same(valueAtS(newSelf, k), old(valueAtS(node, k)))
			// @ after raw skewToMem(newSelf)
			// @ after assert forall k string :: {inTree(newSelf, k)} inTree(newSelf, k) == old(inTreeS(node, k))
			// @ after assert forall k string :: {valueAt(newSelf, k)} same(valueAt(newSelf, k), old(valueAtS(node, k)))
			return node.rotateLeft()

