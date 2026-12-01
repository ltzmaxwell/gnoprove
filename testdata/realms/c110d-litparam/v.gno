// PKGPATH: gno.land/r/gnoprove/realms/c110dlitparam

// Setter hands out a literal; its holder calls it (borrow rule #1: under
// this realm) with its own object, which the literal stores in g.X.
package c110dlitparam

import "gno.land/p/gnoland/boards/v0"

var own = &boards.Board{Name: "own"}

type box struct{ X *boards.Board }

var g = &box{X: own}

func Setter() func(*boards.Board) {
	return func(p *boards.Board) { g.X = p }
}

func get(c bool) *boards.Board {
	if c {
		return g.X
	}
	return own
}

func Write(cur realm) {
	b := get(true)
	b.Name = "written"
}
