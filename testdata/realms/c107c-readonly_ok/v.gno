// PKGPATH: gno.land/r/gnoprove/realms/c107cronly

package c107cronly

import (
	"strings"

	readonly "gno.land/p/gnoprove/fixtures/readonly"
	victim "gno.land/r/gnoprove/realms/c107clvictim"
)

// names is a package-level slice holding another realm's list.
var names = victim.Names()

// Joined passes the package-level list to a stdlib function that only
// reads it: strings.Join is contracted by its stub, so no assertion.
func Joined(cur realm) {
	if len(strings.Join(names, ",")) == 0 {
	}
}

// Peeked passes the list to a contract-less /p/ function whose body the
// scan proves reads only: no assertion.
func Peeked(cur realm) {
	if readonly.First(names) == "" {
	}
}
