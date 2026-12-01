// PKGPATH: gno.land/r/gnoprove/golden/npif_inside
package npif_inside

import a "gno.land/r/gnoprove/golden/crossrealm"

// Just inside Deposit's nopanic condition with total 7: n == MaxInt64 - total
// returns. vm/npif_outside is one past it.
func main(cur realm) {
	a.Deposit(cross(cur), 7)
	a.Deposit(cross(cur), 9223372036854775800)
	println("after count", a.Count())
}

// Output:
// after count 9223372036854775807
