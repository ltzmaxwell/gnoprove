// PKGPATH: gno.land/r/gnoprove/realms/c120litparam
package c120litparam

func Main(cur realm) {
	f := func(_ int, rlm realm) { cross(rlm) }
	f(0, cur)
}
