// PKGPATH: gno.land/r/c107b/constructd
package constructd

import "gno.land/r/c107b/constructv"

// A conversion producing an object of another realm's named map type is
// refused (§6 row 6); a conversion to its named basic type is allowed.
func main() {
	c := constructv.Count(3)
	b := constructv.Bag(nil)
	println(int(c), len(b))
}
