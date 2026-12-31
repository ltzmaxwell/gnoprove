// PKGPATH: gno.land/r/demo/nopanicconversionofanotherrealmsmap
package nopanicconversionofanotherrealmsmap

import "gno.land/r/demo/oth"

type M map[string]int

// @ nopanic
// @ ensures result == 1
func Conv() int {
	_ = M(oth.X)
	return 1
}

// @ nopanic
// @ ensures result == 1
func Par(k map[string]int) int {
	_ = M(k)
	return 1
}
