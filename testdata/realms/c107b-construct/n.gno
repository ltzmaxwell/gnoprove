// PKGPATH: gno.land/r/c107b/constructn
package constructn

import "gno.land/r/c107b/constructv"

// new of another realm's type is refused too (§6 row 6).
func main() {
	b := new(constructv.Box)
	println(b.N)
}
