# avlcontents_ownerget.gno: a selection of corpus avl_read.gno plus its twin edit.
package: avlcontents
decls: Node Tree use Node.Has Node.getLeftNode Node.getRightNode Node.Get

=== append
// The point of the fixed share: an owner of Mem(n) calls Get and Has and
// still owns it, so it can write a field afterwards.
// @ requires owns(Mem(n))
// @ requires ordered(n, "", false, "", false)
// @ ensures  owns(Mem(n))
// @ ensures  ordered(n, "", false, "", false)
// @ ensures  inTree(n, "zz") == old(inTree(n, "zz"))
// @ ensures  same(valueAt(n, "zz"), old(valueAt(n, "zz")))
// @ decreases
func ownerGet(n *Node) any {
	_, value, _ := n.Get("k")
	_ = n.Has("k")
	// @ unfold owns(Mem(n))
	n.value = n.value
	// @ fold owns(Mem(n))
	return value
}
