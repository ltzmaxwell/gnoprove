// PKGPATH: gno.land/r/gnoprove/golden/boundary
package boundary

import a "gno.land/r/gnoprove/golden/crossrealm"

// The inside edge of Deposit's own checks: with total 0, the largest int is
// a returning deposit; the next one is the outside edge in vm/abort.
func main(cur realm) {
	println("before count", a.Count())
	a.Deposit(cross(cur), 9223372036854775807)
	println("after count", a.Count())
}

// Output:
// before count 0
// after count 9223372036854775807
