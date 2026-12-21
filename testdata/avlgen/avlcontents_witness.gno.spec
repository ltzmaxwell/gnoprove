# avlcontents_witness.gno: a selection of corpus avl_read.gno plus its twin edit.
package: avlcontents
decls: Node Tree use Node.Has Node.getLeftNode Node.getRightNode Node.Get

=== append
// A concrete three-leaf tree: ordered holds, "b" is in it, and Get returns
// the value stored under "b". Everything above is checked against it.
func witness() (any, bool) {
	a := &Node{key: "a", value: any("va"), height: 0, size: 1}
	b := &Node{key: "b", value: any("vb"), height: 0, size: 1}
	c := &Node{key: "c", value: any("vc"), height: 0, size: 1}
	right := &Node{key: "c", value: any("vr"), height: 1, size: 2, leftNode: b, rightNode: c}
	root := &Node{key: "b", value: any("vroot"), height: 2, size: 3, leftNode: a, rightNode: right}
	// @ fold acc(Mem(a))
	// @ fold acc(Mem(b))
	// @ fold acc(Mem(c))
	// @ fold acc(Mem(right))
	// @ fold acc(Mem(root))
	// @ assert !strLt("", "")
	// @ assert strLt("c", "c") == strLt("", "")
	// @ assert sorted(root)
	// @ assert noNil(root)
	// @ assert sortedOrd(root, "", false, "", false)
	// @ assert ordered(root, "", false, "", false)
	// @ assert inTree(root, "b")
	_, value, exists := root.Get("b")
	// @ assert exists
	// @ assert same(value, any("vb"))
	gotC := root.Has("c")
	// @ assert gotC
	_, value2, exists2 := root.Get("bb")
	// @ assert !exists2
	// @ assert value2 == nil
	return value, exists
}
