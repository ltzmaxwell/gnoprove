// PKGPATH: gno.land/r/gnoprove/realms/c122prevb
package c122prevb

// Check reads the caller's package path through the frame relation.
func Check(cur realm) {
	cross(cur)
	// @ assert cur.Previous().PkgPath() == "gno.land/r/gnoprove/realms/c122preva"
}
