// PKGPATH: gno.land/r/crossrealm
package crossrealm

import (
	"gno.land/r/tests/vm/crossrealm_b"
)

// @ requires cur.PkgPath() == "gno.land/r/crossrealm"
func main(cur realm) {
	crossrealm_b.IncrGlobal()
	println("should not print")
}

// Output:
// should not print
