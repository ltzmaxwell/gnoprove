// PKGPATH: gno.land/r/demo/copyofapackagestructwithatree
package copyofapackagestructwithatree

import (
	"gno.land/p/nt/avl/v0"
)

type S struct{ m avl.Tree }

// @ use "avl/map" S

var v S

// @ requires owns(MapTree(v.m))
// @ ensures result == true
func F(cur realm) bool {
	c := v
	c.m.Set("a", 1)
	return v.m.Has("a")
}
