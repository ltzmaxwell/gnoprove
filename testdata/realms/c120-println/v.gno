// PKGPATH: gno.land/r/gnoprove/realms/c120println
// println's arguments are still evaluated: the call inside it keeps its
// precondition, so a failing one stays visible in the output (T120 round 2).
package c120println

// @ requires n > 0
func needPos(n int) int { return n }

func Main(cur realm) {
	println(needPos(0))
}
