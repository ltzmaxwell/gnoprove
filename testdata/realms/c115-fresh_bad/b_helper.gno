// PKGPATH: gno.land/r/gnoprove/realms/c115helper

// Make is a call into another realm, handing back a tree it made.
package c115helper

import "gno.land/p/nt/avl/v0"

func Make(cur realm) *avl.Tree {
	return avl.NewTree()
}
