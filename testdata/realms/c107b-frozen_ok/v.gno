// PKGPATH: gno.land/r/c107b/frozenok
package frozenok

import "gno.land/p/c107b/frozenreader"

// Reading a /p/ package's state stays allowed.
func main() {
	println(frozenreader.Count())
	println(frozenreader.Plus(1))
}
