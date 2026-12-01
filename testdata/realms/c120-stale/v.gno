// PKGPATH: gno.land/r/gnoprove/realms/c120stale
// main's cur threaded as a plain parameter through A→B→A: the second A
// frame's cross(outerCur) names a stale cur, not its own (T120).
package c120stale

func Main(cur realm) {
	A(cur, cur)
}

func A(cur realm, outerCur realm) {
	B(cur, outerCur)
	cross(outerCur)
}

func B(cur realm, outerCur realm) {
	A(cur, outerCur)
}
