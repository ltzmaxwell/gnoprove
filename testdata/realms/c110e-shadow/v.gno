// PKGPATH: gno.land/r/gnoprove/realms/c110eshadow
// A local named like an own function holds the holder's hook: the call
// runs the hook, not mk.
package c110eshadow

import "gno.land/p/gnoland/boards/v0"

var own = &boards.Board{Name: "own"}

var hook func() *boards.Board

func SetHook(cur realm, f func() *boards.Board) { hook = f }

func mk() *boards.Board { return own }

func get() *boards.Board {
	mk := hook
	return mk()
}

func Write(cur realm) {
	b := get()
	b.Name = "written"
}
