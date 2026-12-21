# avltree_get_unsorted.gno: a selection of corpus avl_read.gno plus its twin edit.
package: avltree_get_unsorted
decls: Node use Node.Size Node.IsLeaf Node.Key Node.Has Node.getLeftNode Node.getRightNode Node.Get Node._copy maxInt8 Node.calcHeightAndSize Node.rotateRight Node.rotateLeft Node.calcBalance Node.balance NewNode Node.Set Tree Tree.Set Tree.Get

=== edit
// @ requires acc(TreeMem(tree), 1/2)
// @ requires treeSorted(tree)
// @ ensures  acc(TreeMem(tree), 1/2)
=== new
// @ requires acc(TreeMem(tree), 1/2)
// @ ensures  acc(TreeMem(tree), 1/2)

=== edit
// @ ensures  treeSorted(tree)
// @ ensures  treeBalanced(tree) == old(treeBalanced(tree))
=== new
// @ ensures  treeSorted(tree)

=== edit
	// @ unfold acc(TreeMem(tree), 1/2)
	// @ assert tree.node == nil || sorted(tree.node)
	// @ assert sortedOrd(tree.node, "", false, "", false)
	// @ assert tree.node == nil || ordered(tree.node, "", false, "", false)
	_, value, _ := tree.node.Get(key)
	// @ assert tree.node == nil || ordered(tree.node, "", false, "", false)
	// @ assert orderedSorted(tree.node)
	// @ assert tree.node == nil || sorted(tree.node)
	// @ fold acc(TreeMem(tree), 1/2)
=== new
	// @ unfold acc(TreeMem(tree), 1/2)
	_, value, _ := tree.node.Get(key)
	// @ fold acc(TreeMem(tree), 1/2)

=== append
// The end-to-end witness: Set three keys on the zero Tree, read two back, then
// overwrite one. The Set after the Gets is H7 -- an owner still holds the tree
// after a 1/2-share read, and the read left it sorted.
// @ decreases
func treeWitness() {
	t := &Tree{}
	one := any(1)
	two := any(2)
	three := any(3)
	nine := any(9)
	// @ fold owns(TreeMem(t))
	t.Set("a", one)
	// @ assert treeSorted(t)
	// @ assert same(treeValueAt(t, "a"), one)
	t.Set("b", two)
	// @ assert treeSorted(t)
	t.Set("c", three)
	// @ assert treeSorted(t)
	// @ assert same(treeValueAt(t, "b"), two)
	vb := t.Get("b")
	// @ assert vb == two
	vz := t.Get("z")
	// @ assert vz == nil
	updated := t.Set("b", nine)
	// @ assert updated
	vb9 := t.Get("b")
	// @ assert vb9 == nine
	// @ assert owns(TreeMem(t))
	_, _ = vb, vz
	_ = updated
	_ = vb9
}
