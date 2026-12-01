// PKGPATH: gno.land/r/gnoprove/realms/handoutokv

// handout's shape with what survives: the invariant is over count, which
// nothing hands out; Ledger still hands the tree out (EXPOSED). Bump snapshots
// count before its hook call (a re-entry point) and returns the snapshot.
// @ invariant count >= 0
package handoutokv

import "gno.land/p/nt/avl/v0"

// @ use "avl/ledger"

type Hook interface {
	Fire()
}

var tree *avl.Tree = avl.NewTree()

var count int

var hook Hook

func SetHook(cur realm, h Hook) {
	hook = h
}

// @ ensures res0 == tree
func Ledger() *avl.Tree {
	return tree
}

// @ ensures res0 == old(count)
// @ ensures count >= 0
func Bump(cur realm) int {
	n := count
	if hook != nil {
		hook.Fire()
	}
	return n
}
