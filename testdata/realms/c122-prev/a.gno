// PKGPATH: gno.land/r/gnoprove/realms/c122preva
package c122preva

import "gno.land/r/gnoprove/realms/c122prevb"

// Call crosses into B; B's Previous() is this realm.
func Call(cur realm) {
	c122prevb.Check(cross(cur))
}
