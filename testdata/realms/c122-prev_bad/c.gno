// PKGPATH: gno.land/r/gnoprove/realms/c122prevc
package c122prevc

import "gno.land/r/gnoprove/realms/c122prevbadb"

// Call crosses into B from C; B still asserts its caller is A, so it fails.
func Call(cur realm) {
	c122prevbadb.Check(cross(cur))
}
