// PKGPATH: gno.land/r/gnoprove/realms/c115freshc

// The other realm: it persists its own tree, then hands it to V's entry.
package c115freshc

import (
	"gno.land/p/nt/avl/v0"

	v "gno.land/r/gnoprove/realms/c115freshv"
)

var own *avl.Tree

func Make(cur realm) {
	own = avl.NewTree()
	own.Set("c", int64(7))
}

func Give(cur realm) {
	v.Set(cross(cur), own)
}

func Mint(cur realm) {
	own.Set("x", int64(100))
}
