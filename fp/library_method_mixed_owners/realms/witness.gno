// PKGPATH: gno.land/r/demo/mixedowners
package mixedowners

import (
	"gno.land/p/demo/pair"
	"gno.land/r/demo/boxes"
)

// The pair is this realm's; the box inside it belongs to boxes.
var mixed = &pair.Pair{B: boxes.Get()}

func Set(cur realm) { mixed.Set() }
