// PKGPATH: gno.land/r/gnoprove/realms/c104libstorev

// Entry hands &x to a /p/ library call (the tree keeps it) and Ledger hands
// the store out, so code C1 runs may write x through it: res0 == 1 must fail.
package c104libstorev

import (
	"gno.land/p/nt/avl/v0"

	"gno.land/r/gnoprove/realms/c104libstorec1"
)

// @ use "avl/map" store

type store struct {
	m avl.Tree
}

var s = &store{}

func Ledger() *store {
	return s
}

// @ requires reads(s.m) && owns(MapTree(s.m))
// @ ensures  reads(s.m) && owns(MapTree(s.m))
// @ ensures  res0 == 1
func Entry(cur realm) int {
	x := 1
	s.m.Set("k", &x)
	c104libstorec1.Run()
	return x
}
