// PKGPATH: gno.land/r/gnoprove/realms/c122prevt
package c122prevt

// Check reads Previous() twice: the same frame relation each time.
func Check(cur realm) {
	cross(cur)
	// @ assert cur.Previous().Address() == cur.Previous().Address()
}
