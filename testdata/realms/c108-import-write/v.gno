// PKGPATH: gno.land/r/c108/importv
package importv

import (
	"gno.land/p/demo/tests/v0"

	r "gno.land/r/c108/importr"
)

// b is this realm s own object (a /p/ type allocated under V).
var b tests.TestRealmObject2

// main reads, then hands &b to the imported realm, which writes it.
func main() {
	println(r.Read(&b))
	r.Set(&b, "x")
	println(r.Read(&b))
}
