// PKGPATH: gno.land/r/gnoprove/realms/c104cfieldrefokv

// chal104c-fieldref without its invariant: Put writes b.T through &b.T and
// verifies, since a field's cell carries its object's stamp.
package c104cfieldrefokv

import "gno.land/p/nt/avl/v0"

var tree *avl.Tree = avl.NewTree()

type Box struct{ T *avl.Tree }

var b = &Box{}

// @ requires owns(b.T)
// @ ensures  owns(b.T)
func Put(cur realm) {
	p := &b.T
	*p = tree
}

func Ledger() *Box {
	return b
}
