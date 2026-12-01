// PKGPATH: gno.land/r/gnoprove/realms/c120threadbad
// The same helper, reached through a crossing hop with a stale cur: the
// call site owes frameOf(outerCur) == top and fails (T120).
package c120threadbad

func helper(_ int, rlm realm) {
	cross(rlm)
}

func A(cur realm, outerCur realm) {
	B(cur, outerCur)
	helper(0, outerCur)
}

func B(cur realm, outerCur realm) {
	A(cur, outerCur)
}

func Main(cur realm) {
	A(cur, cur)
}
