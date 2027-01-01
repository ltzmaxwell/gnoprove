// PKGPATH: gno.land/r/demo/librarynewtreethatisnotempty
package librarynewtreethatisnotempty

import (
	"gno.land/p/demo/num"
)

// @ use "avl/objects" V
type V struct{ n int }

// @ invariant !has(tr, "k")
var tr = num.NewTree()

// @ ensures result
func F(cur realm) bool { return !tr.Has("k") }
