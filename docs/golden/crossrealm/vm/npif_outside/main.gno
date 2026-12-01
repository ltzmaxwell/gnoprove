// PKGPATH: gno.land/r/gnoprove/golden/npif_outside
package npif_outside

import a "gno.land/r/gnoprove/golden/crossrealm"

// Just outside Deposit's nopanic condition with total 7: n == MaxInt64 - total + 1
// panics. vm/npif_inside is the returning edge.
func main(cur realm) {
	a.Deposit(cross(cur), 7)
	a.Deposit(cross(cur), 9223372036854775801)
	println("unreachable count", a.Count())
}

// Error:
// deposit overflows
