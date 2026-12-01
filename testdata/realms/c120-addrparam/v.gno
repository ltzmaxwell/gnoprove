// PKGPATH: gno.land/r/gnoprove/realms/c120addrparam
package c120addrparam

func f(_ int, a address, rlm realm) {
	cross(rlm)
}

func Main(cur realm) {
	f(0, "addr", cur)
}
