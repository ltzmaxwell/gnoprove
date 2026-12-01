// PKGPATH: gno.land/r/gnoprove/realms/c120thread
// A non-crossing helper crosses with a realm it received as a plain
// parameter: the caller threads its own live cur (T120).
package c120thread

func helper(_ int, rlm realm) {
	cross(rlm)
}

func Main(cur realm) {
	helper(0, cur)
}
