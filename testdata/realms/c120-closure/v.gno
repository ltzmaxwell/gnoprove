// PKGPATH: gno.land/r/gnoprove/realms/c120closure
// A closure captures main's cur; a crossing function runClosure calls it,
// and the closure's cross(rlm) names a captured, stale cur (T120).
package c120closure

func Main(cur realm) {
	runClosure(cross(cur), func() { cross(cur) })
}

func runClosure(cur realm, run func()) {
	run()
}
