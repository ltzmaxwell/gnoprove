// PKGPATH: gno.land/r/c107b/constructr
package constructr

import "gno.land/r/c107b/constructv"

// &anotherRealm{...} allocates a foreign type too (§6 row 6).
func main() {
	b := &constructv.Box{N: 2}
	println(b.N)
}
