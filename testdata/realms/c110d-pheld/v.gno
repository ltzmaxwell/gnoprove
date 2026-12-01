// PKGPATH: gno.land/r/gnoprove/realms/c110dpheld

// g.P is a /p/ object handed out; a holder's SetBoard (borrow rule #2)
// puts its own board in g.P.Board, which get returns.
package c110dpheld

import "gno.land/p/gnoland/boards/v0"

var own = &boards.Board{Name: "own"}

type box struct{ P *boards.Post }

var g = &box{P: &boards.Post{Board: own}}

func Post0() *boards.Post { return g.P }

func get(c bool) *boards.Board {
	if c {
		return g.P.Board
	}
	return own
}

func Write(cur realm) {
	b := get(true)
	b.Name = "written"
}
