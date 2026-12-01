// PKGPATH: gno.land/r/gnoprove/realms/c120println2
// println(len(s)) is builtin-only, so it stays dropped: no slice_len read
// appears in the body (T120 round 3).
package c120println2

var s []int

func Main(cur realm) {
	println(len(s))
}
