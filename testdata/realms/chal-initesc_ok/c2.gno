// PKGPATH: gno.land/r/gnoprove/realms/chalinitc2

// C2: runs whatever closure sits in C1. Not proved.
package chalinitc2

import "gno.land/r/gnoprove/realms/chalinitc1"

func Run() {
	chalinitc1.ExecuteClosure()
}
