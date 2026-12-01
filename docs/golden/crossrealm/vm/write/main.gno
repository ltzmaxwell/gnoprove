// PKGPATH: gno.land/r/gnoprove/golden/write
package write

import (
	a "gno.land/r/gnoprove/golden/crossrealm"
	b "gno.land/r/gnoprove/golden/crossrealmb"
)

// One program for the direct-write twin: it prints A's count and A's box
// around B's call. On the good code the box stays 1; a B that writes the
// box makes it 9.
func main(cur realm) {
	println("before count", a.Count(), "box", a.Box().Note)
	n := b.Pay(cross(cur))
	println("after count", n, "box", a.Box().Note)
}

// Output:
// before count 0 box 1
// after count 5 box 1
