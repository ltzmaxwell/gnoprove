// PKGPATH: gno.land/r/t307/rw
package rw

import "gno.land/p/nt/avl/v0"

// t may be another realm's tree: refused conservatively (the VM runs it, A205).
// @ requires t != nil && acc(Tree(t))
// @ ensures acc(Tree(t))
// @ nopanic
func Put(cur realm, t *avl.Tree) {
	t.Set("k", int64(1))
}
