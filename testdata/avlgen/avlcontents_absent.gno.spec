# avlcontents_absent.gno: a selection of corpus avl_read.gno plus its twin edit.
package: avlcontents
decls: Node Tree use

=== append
// A two-leaf tree: root "b" over leaves "a" and "c". The absent key "zz"
// has no value, and the read path now returns nil rather than a leaf's value.
// @ decreases
func absent() {
	a := &Node{key: "a", value: any("va"), height: 0, size: 1}
	c := &Node{key: "c", value: any("vc"), height: 0, size: 1}
	// @ fold owns(Mem(a))
	// @ fold owns(Mem(c))
	root := &Node{key: "b", value: any("vb"), height: 1, size: 2, leftNode: a, rightNode: c}
	// @ fold owns(Mem(root))
	// @ assert valueAt(root, "zz") == nil
}
