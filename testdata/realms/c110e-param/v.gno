// PKGPATH: gno.land/r/gnoprove/realms/c110eparam
// Put's parameter is named like the package variable own: what the
// holder passes is stored in g.X, which get returns.
package c110eparam

import "gno.land/p/gnoland/boards/v0"

var own = &boards.Board{Name: "own"}

type box struct{ X *boards.Board }

var g = &box{X: own}

func Put(cur realm, own *boards.Board) { g.X = own }

func get() *boards.Board {
	return g.X
}

func Write(cur realm) {
	b := get()
	b.Name = "written"
}
