// PKGPATH: gno.land/r/gnoprove/realms/c104bkeepc1

// C1: keeps the tree it is handed. Not proved.
package c104bkeepc1

import "gno.land/p/nt/avl/v0"

var Kept *avl.Tree

func Keep(cur realm, t *avl.Tree) {
	Kept = t
}
