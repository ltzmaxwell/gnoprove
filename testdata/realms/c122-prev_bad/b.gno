// PKGPATH: gno.land/r/gnoprove/realms/c122prevbadb
package c122prevbadb

// Check expects its caller to be A, but is called from C.
func Check(cur realm) {
	cross(cur)
	// @ assert cur.Previous().PkgPath() == "gno.land/r/gnoprove/realms/c122preva"
}
