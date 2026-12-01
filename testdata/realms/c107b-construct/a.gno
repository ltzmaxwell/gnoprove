// PKGPATH: gno.land/r/c107b/constructa
package constructa

import "gno.land/r/c107b/constructv"

// Building another realm's type is refused: only constructv allocates it.
func main() {
	b := constructv.Box{N: 1}
	println(b.N)
}
