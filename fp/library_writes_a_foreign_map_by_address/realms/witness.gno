// PKGPATH: gno.land/r/demo/librarywritesaforeignmapbyaddress
package librarywritesaforeignmapbyaddress

import (
	"gno.land/p/demo/num"
	"gno.land/r/demo/oth"
)

// @ ensures result == 5
func F(cur realm) int {
	v := oth.M
	num.Set([]*map[int]int{&v})
	return 5
}
