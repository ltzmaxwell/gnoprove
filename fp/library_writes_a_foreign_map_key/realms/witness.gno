// PKGPATH: gno.land/r/demo/librarywritesaforeignmapkey
package librarywritesaforeignmapkey

import (
	"gno.land/p/demo/num"
	"gno.land/r/demo/oth"
)

// @ ensures result == 5
func F(cur realm) int {
	num.Set(map[*num.Box]int{oth.B: 1})
	return 5
}
