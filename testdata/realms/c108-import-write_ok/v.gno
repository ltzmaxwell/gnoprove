// PKGPATH: gno.land/r/c108/okimportv
package okimportv

import (
	"gno.land/p/demo/tests/v0"

	r "gno.land/r/c108/okimportr"
)

// b is this realm's own object (a /p/ type allocated under V).
var b tests.TestRealmObject2

// main hands &b to the imported realm, which only reads it.
func main() {
	println(r.Read(&b))
}
